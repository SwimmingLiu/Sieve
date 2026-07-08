package planner

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/swimmingliu/sieve/internal/model"
)

func TestBuildPlanAddsHashAndFiltersToExecutablePathActions(t *testing.T) {
	candidates := []model.Candidate{
		executableCandidate("safe-path", "/home/alice/.cache/pip/http/pkg.whl"),
		{
			ID:             "safe-command",
			Path:           "/home/alice/.cache/pip/http/cmd",
			Risk:           model.RiskSafeAuto,
			RegenerateCost: model.CostLow,
			ActiveState:    model.ActiveInactive,
			OwnerScope:     model.ScopeCurrentUser,
			ActionType:     model.ActionCommand,
		},
		{
			ID:             "review",
			Path:           "/home/alice/project/build/object.o",
			Risk:           model.RiskReview,
			RegenerateCost: model.CostLow,
			ActiveState:    model.ActiveInactive,
			OwnerScope:     model.ScopeCurrentUser,
			ActionType:     model.ActionPath,
		},
		{
			ID:             "protected",
			Path:           "/home/alice/project/checkpoints/model.pt",
			Risk:           model.RiskProtected,
			RegenerateCost: model.CostLow,
			ActiveState:    model.ActiveInactive,
			OwnerScope:     model.ScopeCurrentUser,
			ActionType:     model.ActionPath,
		},
		{
			ID:             "blocked",
			Path:           "/home/alice/.ssh/config",
			Risk:           model.RiskBlocked,
			RegenerateCost: model.CostLow,
			ActiveState:    model.ActiveInactive,
			OwnerScope:     model.ScopeCurrentUser,
			ActionType:     model.ActionPath,
		},
		{
			ID:             "none",
			Path:           "/home/alice/.cache/pip/http/none",
			Risk:           model.RiskSafeAuto,
			RegenerateCost: model.CostLow,
			ActiveState:    model.ActiveInactive,
			OwnerScope:     model.ScopeCurrentUser,
			ActionType:     model.ActionNone,
		},
	}

	p, err := Build("current-user", candidates, "config-sha")
	if err != nil {
		t.Fatal(err)
	}

	if p.SchemaVersion != SchemaVersion || p.PlanHash == "" || p.ConfigHash != "config-sha" {
		t.Fatalf("missing plan metadata: %#v", p)
	}
	if len(p.Candidates) != 1 {
		t.Fatalf("expected only executable path candidates, got %d: %#v", len(p.Candidates), p.Candidates)
	}
	if p.Candidates[0].ID != "safe-path" {
		t.Fatalf("unexpected candidate in executable plan: %#v", p.Candidates[0])
	}
}

func TestSaveLoadPlanPreservesWhitespaceOnlyChanges(t *testing.T) {
	p := mustBuildPlan(t)
	path := filepath.Join(t.TempDir(), "plan.json")
	if err := Save(path, p); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var pretty bytes.Buffer
	if err := json.Indent(&pretty, data, "", "\t"); err != nil {
		t.Fatal(err)
	}
	pretty.WriteString("\n  \n")
	if err := os.WriteFile(path, pretty.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}

	loaded, err := Load(path, false)
	if err != nil {
		t.Fatalf("format-only whitespace must remain valid: %v", err)
	}
	if loaded.PlanHash != p.PlanHash {
		t.Fatalf("plan hash changed after whitespace-only rewrite: %s != %s", loaded.PlanHash, p.PlanHash)
	}
}

func TestLoadRejectsSemanticTampering(t *testing.T) {
	p := mustBuildPlan(t)
	path := filepath.Join(t.TempDir(), "plan.json")
	if err := Save(path, p); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	data = bytes.Replace(data, []byte(`"size_bytes": 1`), []byte(`"size_bytes": 2`), 1)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}

	if _, err := Load(path, false); err == nil || !strings.Contains(err.Error(), "plan hash mismatch") {
		t.Fatalf("semantic tampering must be rejected, got: %v", err)
	}
}

func TestSaveRecomputesPlanHash(t *testing.T) {
	p := mustBuildPlan(t)
	p.PlanHash = "not-the-real-hash"
	path := filepath.Join(t.TempDir(), "plan.json")

	if err := Save(path, p); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path, false); err != nil {
		t.Fatalf("saved plan should load with recomputed hash: %v", err)
	}
}

func TestRootModeRejectsWritablePlanAndSymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "plan.json")
	if err := Save(target, mustBuildPlan(t)); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(target, 0620); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(target, true); err == nil {
		t.Fatalf("root mode must reject group-writable plan")
	}

	if err := os.Chmod(target, 0602); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(target, true); err == nil {
		t.Fatalf("root mode must reject world-writable plan")
	}

	if err := os.Chmod(target, 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link.json")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if _, err := Load(link, true); err == nil {
		t.Fatalf("root mode must reject symlink plan")
	}
}

func mustBuildPlan(t *testing.T) model.Plan {
	t.Helper()
	p, err := Build("current-user", []model.Candidate{
		executableCandidate("safe-path", "/home/alice/.cache/pip/http/pkg.whl"),
	}, "config-sha")
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func executableCandidate(id, path string) model.Candidate {
	return model.Candidate{
		ID:             id,
		Path:           path,
		Module:         "python",
		Risk:           model.RiskSafeAuto,
		RegenerateCost: model.CostLow,
		OwnerScope:     model.ScopeCurrentUser,
		ActiveState:    model.ActiveInactive,
		SizeBytes:      1,
		ActionType:     model.ActionPath,
		Action:         path,
		Reason:         "safe cache",
		Evidence:       []string{"test"},
	}
}

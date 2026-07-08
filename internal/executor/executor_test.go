//go:build !windows

package executor

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/swimmingliu/sieve/internal/model"
	"github.com/swimmingliu/sieve/internal/safety"
)

func TestPreviewDoesNotDeleteAndReportsWouldDelete(t *testing.T) {
	path := writeFile(t, filepath.Join(t.TempDir(), "cache"))
	plan := model.Plan{Candidates: []model.Candidate{safePathCandidate(t, path)}}

	res := Execute(plan, Options{Preview: true})

	if len(res.Errors) != 0 {
		t.Fatalf("preview errors: %v", res.Errors)
	}
	if got := len(res.WouldDelete); got != 1 || res.WouldDelete[0] != path {
		t.Fatalf("expected preview would-delete for %q, got %#v", path, res.WouldDelete)
	}
	assertExists(t, path)
}

func TestPreviewApplyCombinationDoesNotDelete(t *testing.T) {
	path := writeFile(t, filepath.Join(t.TempDir(), "cache"))
	plan := model.Plan{Candidates: []model.Candidate{safePathCandidate(t, path)}}

	res := Execute(plan, Options{Preview: true, Apply: true})

	if len(res.Errors) != 0 {
		t.Fatalf("preview+apply errors: %v", res.Errors)
	}
	if len(res.Deleted) != 0 {
		t.Fatalf("preview+apply must not delete, got %#v", res.Deleted)
	}
	if got := len(res.WouldDelete); got != 1 || res.WouldDelete[0] != path {
		t.Fatalf("expected preview would-delete for %q, got %#v", path, res.WouldDelete)
	}
	assertExists(t, path)
}

func TestDefaultOptionsDoNotDelete(t *testing.T) {
	path := writeFile(t, filepath.Join(t.TempDir(), "cache"))
	plan := model.Plan{Candidates: []model.Candidate{safePathCandidate(t, path)}}

	res := Execute(plan, Options{})

	if len(res.Errors) != 0 {
		t.Fatalf("default execute errors: %v", res.Errors)
	}
	if len(res.Deleted) != 0 {
		t.Fatalf("default options must not delete, got %#v", res.Deleted)
	}
	if got := len(res.WouldDelete); got != 1 || res.WouldDelete[0] != path {
		t.Fatalf("expected default would-delete for %q, got %#v", path, res.WouldDelete)
	}
	assertExists(t, path)
}

func TestApplyDeletesSafeAutoPath(t *testing.T) {
	path := writeFile(t, filepath.Join(t.TempDir(), "cache"))
	plan := model.Plan{Candidates: []model.Candidate{safePathCandidate(t, path)}}

	res := Execute(plan, Options{Apply: true})

	if len(res.Errors) != 0 {
		t.Fatalf("apply errors: %v", res.Errors)
	}
	if got := len(res.Deleted); got != 1 || res.Deleted[0] != path {
		t.Fatalf("expected deleted %q, got %#v", path, res.Deleted)
	}
	assertMissing(t, path)
}

func TestApplyRejectsIdentityMismatch(t *testing.T) {
	path := writeFile(t, filepath.Join(t.TempDir(), "cache"))
	candidate := safePathCandidate(t, path)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	writeFile(t, path)

	res := Execute(model.Plan{Candidates: []model.Candidate{candidate}}, Options{Apply: true})

	if len(res.Errors) == 0 {
		t.Fatalf("identity mismatch must be an error")
	}
	assertExists(t, path)
}

func TestRemoveViaQuarantineKeepsQuarantineWhenPostRenameIdentityChanges(t *testing.T) {
	parent := t.TempDir()
	path := writeFile(t, filepath.Join(parent, "cache"))
	candidate := safePathCandidate(t, path)

	err := removeViaQuarantineWithHook(candidate, func(original, target string) error {
		if original != path {
			t.Fatalf("unexpected original path %q", original)
		}
		if err := os.Remove(target); err != nil {
			return err
		}
		return os.WriteFile(target, []byte("replacement"), 0600)
	})

	if err == nil {
		t.Fatalf("post-rename identity mismatch must be an error")
	}
	assertMissing(t, path)
	targets, err := filepath.Glob(filepath.Join(parent, ".sieve-delete-*", "target"))
	if err != nil {
		t.Fatal(err)
	}
	if len(targets) != 1 {
		t.Fatalf("expected one retained quarantine target, got %#v", targets)
	}
	assertExists(t, targets[0])
}

func TestApplySkipsNonExecutableRisksAndActions(t *testing.T) {
	dir := t.TempDir()
	tests := []struct {
		name   string
		change func(model.Candidate) model.Candidate
	}{
		{name: "review", change: func(c model.Candidate) model.Candidate { c.Risk = model.RiskReview; return c }},
		{name: "protected", change: func(c model.Candidate) model.Candidate { c.Risk = model.RiskProtected; return c }},
		{name: "blocked", change: func(c model.Candidate) model.Candidate { c.Risk = model.RiskBlocked; return c }},
		{name: "system scope", change: func(c model.Candidate) model.Candidate { c.OwnerScope = model.ScopeSystem; return c }},
		{name: "container scope", change: func(c model.Candidate) model.Candidate { c.OwnerScope = model.ScopeContainer; return c }},
		{name: "action none", change: func(c model.Candidate) model.Candidate { c.ActionType = model.ActionNone; return c }},
		{name: "empty action", change: func(c model.Candidate) model.Candidate { c.Action = ""; return c }},
		{name: "mismatched action", change: func(c model.Candidate) model.Candidate {
			c.Action = filepath.Join(filepath.Dir(c.Path), "other")
			return c
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := writeFile(t, filepath.Join(dir, tt.name))
			candidate := tt.change(safePathCandidate(t, path))

			res := Execute(model.Plan{Candidates: []model.Candidate{candidate}}, Options{Apply: true})

			if len(res.Deleted) != 0 {
				t.Fatalf("must not delete non-executable candidate, got %#v", res.Deleted)
			}
			if len(res.Skipped) != 1 {
				t.Fatalf("expected one skip, got %#v with errors %v", res.Skipped, res.Errors)
			}
			assertExists(t, path)
		})
	}
}

func TestCommandActionDeniedByDefault(t *testing.T) {
	path := writeFile(t, filepath.Join(t.TempDir(), "cache"))
	candidate := safePathCandidate(t, path)
	candidate.ActionType = model.ActionCommand
	candidate.Action = "npm-cache-clean"

	res := Execute(model.Plan{Candidates: []model.Candidate{candidate}}, Options{Preview: true})

	if len(res.Errors) != 1 {
		t.Fatalf("default command action must produce an error, got errors=%v skipped=%v", res.Errors, res.Skipped)
	}
	if len(res.Skipped) != 0 {
		t.Fatalf("denied command action must not be silently skipped, got %#v", res.Skipped)
	}
	if len(res.WouldDelete) != 0 || len(res.Deleted) != 0 {
		t.Fatalf("denied command action must not be executable, would=%#v deleted=%#v", res.WouldDelete, res.Deleted)
	}
	assertExists(t, path)
}

func TestAllowlistedCommandActionUsesInjectedRunner(t *testing.T) {
	path := writeFile(t, filepath.Join(t.TempDir(), "cache"))
	candidate := safePathCandidate(t, path)
	candidate.ActionType = model.ActionCommand
	candidate.Action = "cache-clean"
	runner := &fakeRunner{}
	plan := model.Plan{Candidates: []model.Candidate{candidate}}

	preview := Execute(plan, Options{
		Preview:         true,
		AllowedCommands: map[string]CommandSpec{"cache-clean": {ID: "cache-clean"}},
		Runner:          runner,
	})
	if len(preview.Errors) != 0 {
		t.Fatalf("allowlisted preview should not error: %v", preview.Errors)
	}
	if len(preview.WouldDelete) != 1 || preview.WouldDelete[0] != path {
		t.Fatalf("allowlisted preview should report candidate path, got %#v", preview.WouldDelete)
	}
	if runner.calls != nil {
		t.Fatalf("preview must not call command runner, got %#v", runner.calls)
	}

	applied := Execute(plan, Options{
		Apply:           true,
		AllowedCommands: map[string]CommandSpec{"cache-clean": {ID: "cache-clean"}},
		Runner:          runner,
	})
	if len(applied.Errors) != 0 {
		t.Fatalf("allowlisted apply should not error: %v", applied.Errors)
	}
	if len(applied.Deleted) != 1 || applied.Deleted[0] != path {
		t.Fatalf("allowlisted apply should report action path, got %#v", applied.Deleted)
	}
	if len(runner.calls) != 1 || runner.calls[0] != "cache-clean" {
		t.Fatalf("fake runner should be called once with allowlisted command, got %#v", runner.calls)
	}
	assertExists(t, path)
}

func TestPreviewReportsExecutableAndSkippedCandidatesFromAuditablePlan(t *testing.T) {
	dir := t.TempDir()
	executable := writeFile(t, filepath.Join(dir, "safe"))
	review := writeFile(t, filepath.Join(dir, "review"))
	protected := writeFile(t, filepath.Join(dir, "protected"))
	blocked := writeFile(t, filepath.Join(dir, "blocked"))

	reviewCandidate := safePathCandidate(t, review)
	reviewCandidate.Risk = model.RiskReview
	protectedCandidate := safePathCandidate(t, protected)
	protectedCandidate.Risk = model.RiskProtected
	blockedCandidate := safePathCandidate(t, blocked)
	blockedCandidate.Risk = model.RiskBlocked

	res := Execute(model.Plan{Candidates: []model.Candidate{
		safePathCandidate(t, executable),
		reviewCandidate,
		protectedCandidate,
		blockedCandidate,
	}}, Options{Preview: true})

	if len(res.Errors) != 0 {
		t.Fatalf("preview errors: %v", res.Errors)
	}
	if got := len(res.WouldDelete); got != 1 || res.WouldDelete[0] != executable {
		t.Fatalf("expected only executable candidate in would-delete, got %#v", res.WouldDelete)
	}
	if got := len(res.Skipped); got != 3 {
		t.Fatalf("expected review/protected/blocked to be skipped, got %#v", res.Skipped)
	}
	assertExists(t, executable)
	assertExists(t, review)
	assertExists(t, protected)
	assertExists(t, blocked)
}

func TestApplyRejectsSymlinkAndUnsafePath(t *testing.T) {
	dir := t.TempDir()
	target := writeFile(t, filepath.Join(dir, "target"))
	link := filepath.Join(dir, "link")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}

	res := Execute(model.Plan{Candidates: []model.Candidate{safePathCandidate(t, link)}}, Options{Apply: true})
	if len(res.Errors) == 0 {
		t.Fatalf("symlink candidate must be rejected")
	}
	assertExists(t, link)
	assertExists(t, target)

	unsafe := safePathCandidate(t, target)
	unsafe.Path = "/etc/passwd"
	unsafe.Action = "/etc/passwd"
	res = Execute(model.Plan{Candidates: []model.Candidate{unsafe}}, Options{Apply: true})
	if len(res.Errors) == 0 {
		t.Fatalf("unsafe path must be rejected")
	}
}

func TestApplyDeletesOnlyTargetDirectory(t *testing.T) {
	parent := t.TempDir()
	targetDir := filepath.Join(parent, "cache")
	if err := os.MkdirAll(filepath.Join(targetDir, "nested"), 0700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(targetDir, "nested", "file"))
	sibling := writeFile(t, filepath.Join(parent, "sibling"))
	plan := model.Plan{Candidates: []model.Candidate{safePathCandidate(t, targetDir)}}

	res := Execute(plan, Options{Apply: true})

	if len(res.Errors) != 0 {
		t.Fatalf("apply errors: %v", res.Errors)
	}
	assertMissing(t, targetDir)
	assertExists(t, parent)
	assertExists(t, sibling)
}

func safePathCandidate(t *testing.T, path string) model.Candidate {
	t.Helper()
	id, err := safety.CaptureIdentity(path)
	if err != nil {
		t.Fatal(err)
	}
	return model.Candidate{
		ID:             filepath.Base(path),
		Path:           path,
		Risk:           model.RiskSafeAuto,
		RegenerateCost: model.CostLow,
		ActiveState:    model.ActiveInactive,
		OwnerScope:     model.ScopeCurrentUser,
		ActionType:     model.ActionPath,
		Action:         filepath.Clean(path),
		Identity:       id,
	}
}

func writeFile(t *testing.T, path string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func assertExists(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); err != nil {
		t.Fatalf("expected %s to exist: %v", path, err)
	}
}

func assertMissing(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("expected %s to be missing, stat err=%v", path, err)
	}
}

type fakeRunner struct {
	calls []string
}

func (f *fakeRunner) Run(ctx context.Context, spec CommandSpec) error {
	f.calls = append(f.calls, spec.ID)
	return nil
}

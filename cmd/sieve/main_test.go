package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/swimmingliu/sieve/internal/model"
	"github.com/swimmingliu/sieve/internal/planner"
	"github.com/swimmingliu/sieve/internal/safety"
)

func TestParseCleanFlags(t *testing.T) {
	opts, err := parseCleanFlags([]string{"--preview"})
	if err != nil {
		t.Fatal(err)
	}
	if !opts.Preview || opts.Apply {
		t.Fatalf("unexpected opts: %#v", opts)
	}

	opts, err = parseCleanFlags([]string{"--dry-run"})
	if err != nil {
		t.Fatal(err)
	}
	if !opts.Preview {
		t.Fatalf("--dry-run should be preview alias")
	}
}

func TestUnknownCommandAndPlaceholdersDoNotFallThrough(t *testing.T) {
	var out, errOut bytes.Buffer
	if err := runWithIO([]string{"bogus"}, &out, &errOut); err == nil || !strings.Contains(err.Error(), `unknown command "bogus"`) {
		t.Fatalf("unknown command should fail clearly, got err=%v stdout=%q stderr=%q", err, out.String(), errOut.String())
	}

	for _, command := range []string{"history", "protect", "allow", "rules"} {
		t.Run(command, func(t *testing.T) {
			out.Reset()
			errOut.Reset()
			if err := runWithIO([]string{command}, &out, &errOut); err != nil {
				t.Fatalf("%s placeholder should not be unknown: %v", command, err)
			}
			if !strings.Contains(out.String(), "not implemented") && !strings.Contains(out.String(), "disabled") {
				t.Fatalf("%s placeholder should explain read-only status, got %q", command, out.String())
			}
		})
	}
}

func TestDoctor(t *testing.T) {
	var out, errOut bytes.Buffer
	if err := runWithIO([]string{"doctor"}, &out, &errOut); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(out.String()); got != "sieve doctor: ok" {
		t.Fatalf("doctor output = %q", got)
	}
}

func TestCleanRejectsConflictingFlagsAndMissingPlan(t *testing.T) {
	if _, err := parseCleanFlags([]string{"--preview", "--apply"}); err == nil {
		t.Fatalf("--preview and --apply must conflict")
	}

	if _, err := parseCleanFlags([]string{"--plan", "plan.json"}); err == nil || !strings.Contains(err.Error(), "requires --preview or --apply") {
		t.Fatalf("clean without explicit mode must fail, got %v", err)
	}

	var out, errOut bytes.Buffer
	if err := runWithIO([]string{"clean", "--preview"}, &out, &errOut); err == nil || !strings.Contains(err.Error(), "requires --plan") {
		t.Fatalf("clean without --plan should fail closed, got err=%v stdout=%q stderr=%q", err, out.String(), errOut.String())
	}
}

func TestCleanAndReportUseRootModePlanTrustChecks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("root-mode planner trust checks are platform-specific")
	}

	planPath := writableDirPlan(t)
	restore := setPlanLoadRootModeForTest(true)
	defer restore()

	var out, errOut bytes.Buffer
	if err := runWithIO([]string{"clean", "--plan", planPath, "--preview"}, &out, &errOut); err == nil {
		t.Fatalf("clean must use root-mode plan trust checks")
	}

	out.Reset()
	errOut.Reset()
	if err := runWithIO([]string{"report", "--plan", planPath}, &out, &errOut); err == nil {
		t.Fatalf("report must use root-mode plan trust checks")
	}
}

func TestCleanPreviewReadsPlanAndDoesNotDelete(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("executor is unsupported on windows")
	}
	home := tempHome(t)
	target := filepath.Join(home, ".cache", "pip", "http", "pkg.whl")
	writeFile(t, target, "wheel")
	planPath := filepath.Join(t.TempDir(), "plan.json")
	historyPath := filepath.Join(t.TempDir(), "history.jsonl")

	var out, errOut bytes.Buffer
	withHome(t, home, func() {
		if err := runWithIO([]string{"plan", "--out", planPath}, &out, &errOut); err != nil {
			t.Fatalf("plan --out failed: %v stdout=%q stderr=%q", err, out.String(), errOut.String())
		}
	})

	out.Reset()
	errOut.Reset()
	if err := runWithIO([]string{"clean", "--plan", planPath, "--preview", "--history", historyPath}, &out, &errOut); err != nil {
		t.Fatalf("clean preview failed: %v stdout=%q stderr=%q", err, out.String(), errOut.String())
	}
	if !strings.Contains(out.String(), "would_delete=") || !strings.Contains(out.String(), "deleted=0") || !strings.Contains(out.String(), "skipped=") {
		t.Fatalf("clean preview should print stable counts, got %q", out.String())
	}
	assertFileExists(t, target)
}

func TestCleanWithoutExplicitModeFailsAndDoesNotDelete(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("executor is unsupported on windows")
	}
	home := tempHome(t)
	target := filepath.Join(home, ".cache", "pip", "http", "pkg.whl")
	writeFile(t, target, "wheel")
	planPath := filepath.Join(t.TempDir(), "plan.json")

	var out, errOut bytes.Buffer
	withHome(t, home, func() {
		if err := runWithIO([]string{"plan", "--out", planPath}, &out, &errOut); err != nil {
			t.Fatalf("plan --out failed: %v stdout=%q stderr=%q", err, out.String(), errOut.String())
		}
	})

	out.Reset()
	errOut.Reset()
	if err := runWithIO([]string{"clean", "--plan", planPath}, &out, &errOut); err == nil || !strings.Contains(err.Error(), "requires --preview or --apply") {
		t.Fatalf("clean without explicit mode should fail closed, got err=%v stdout=%q stderr=%q", err, out.String(), errOut.String())
	}
	assertFileExists(t, target)
}

func TestCleanWritesHistoryForPreviewAndApply(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("history append is unsupported on windows")
	}
	home := tempHome(t)
	target := filepath.Join(home, ".cache", "pip", "http", "pkg.whl")
	writeFile(t, target, "wheel")
	planPath := filepath.Join(t.TempDir(), "plan.json")
	historyPath := filepath.Join(t.TempDir(), "history", "history.jsonl")

	var out, errOut bytes.Buffer
	withHome(t, home, func() {
		if err := runWithIO([]string{"plan", "--out", planPath}, &out, &errOut); err != nil {
			t.Fatalf("plan --out failed: %v stdout=%q stderr=%q", err, out.String(), errOut.String())
		}
	})

	out.Reset()
	errOut.Reset()
	if err := runWithIO([]string{"clean", "--plan", planPath, "--preview", "--history", historyPath}, &out, &errOut); err != nil {
		t.Fatalf("clean preview failed: %v stdout=%q stderr=%q", err, out.String(), errOut.String())
	}
	assertHistoryContains(t, historyPath, "clean --preview", "preview", target)
	assertFileExists(t, target)

	out.Reset()
	errOut.Reset()
	if err := runWithIO([]string{"clean", "--plan", planPath, "--apply", "--history", historyPath}, &out, &errOut); err != nil {
		t.Fatalf("clean apply failed: %v stdout=%q stderr=%q", err, out.String(), errOut.String())
	}
	assertHistoryContains(t, historyPath, "clean --apply", "deleted", target)
	assertFileMissing(t, target)
}

func TestCleanWritesHistoryForMixedPreviewAndSkipped(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("history append is unsupported on windows")
	}
	dir := t.TempDir()
	target := filepath.Join(dir, "cache")
	systemPath := filepath.Join(dir, "system-cache")
	writeFile(t, target, "cache")
	writeFile(t, systemPath, "system")
	planPath := filepath.Join(t.TempDir(), "plan.json")
	historyPath := filepath.Join(t.TempDir(), "history", "history.jsonl")
	savePlan(t, planPath, []model.Candidate{
		candidateForPath(t, target, model.ScopeCurrentUser),
		candidateForPath(t, systemPath, model.ScopeSystem),
	})

	var out, errOut bytes.Buffer
	if err := runWithIO([]string{"clean", "--plan", planPath, "--preview", "--history", historyPath}, &out, &errOut); err != nil {
		t.Fatalf("clean preview failed: %v stdout=%q stderr=%q", err, out.String(), errOut.String())
	}

	assertHistoryContains(t, historyPath, "clean --preview", "preview", target)
	assertHistoryContains(t, historyPath, "clean --preview", "skipped", systemPath)
	assertFileExists(t, target)
	assertFileExists(t, systemPath)
}

func TestCleanWritesHistoryForApplyError(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("history append is unsupported on windows")
	}
	dir := t.TempDir()
	target := filepath.Join(dir, "missing-cache")
	planPath := filepath.Join(t.TempDir(), "plan.json")
	historyPath := filepath.Join(t.TempDir(), "history", "history.jsonl")
	writeFile(t, target, "cache")
	candidate := candidateForPath(t, target, model.ScopeCurrentUser)
	if err := os.Remove(target); err != nil {
		t.Fatal(err)
	}
	savePlan(t, planPath, []model.Candidate{candidate})

	var out, errOut bytes.Buffer
	if err := runWithIO([]string{"clean", "--plan", planPath, "--apply", "--history", historyPath}, &out, &errOut); err == nil {
		t.Fatalf("clean apply should return deletion error")
	}
	assertHistoryContains(t, historyPath, "clean --apply", "error", target)
}

func TestCleanReturnsHistoryAppendError(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("history append is unsupported on windows")
	}
	home := tempHome(t)
	target := filepath.Join(home, ".cache", "pip", "http", "pkg.whl")
	writeFile(t, target, "wheel")
	planPath := filepath.Join(t.TempDir(), "plan.json")
	historyPath := filepath.Join(t.TempDir(), "history.jsonl")
	if err := os.Symlink(filepath.Join(t.TempDir(), "target"), historyPath); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}

	var out, errOut bytes.Buffer
	withHome(t, home, func() {
		if err := runWithIO([]string{"plan", "--out", planPath}, &out, &errOut); err != nil {
			t.Fatal(err)
		}
	})

	out.Reset()
	errOut.Reset()
	if err := runWithIO([]string{"clean", "--plan", planPath, "--preview", "--history", historyPath}, &out, &errOut); err == nil || !strings.Contains(err.Error(), "history") {
		t.Fatalf("clean should return history append error, got err=%v stdout=%q stderr=%q", err, out.String(), errOut.String())
	}
}

func TestCleanApplySkipsSystemAndContainerCandidates(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("executor is unsupported on windows")
	}
	dir := t.TempDir()
	systemPath := filepath.Join(dir, "system-cache")
	containerPath := filepath.Join(dir, "container-cache")
	writeFile(t, systemPath, "system")
	writeFile(t, containerPath, "container")
	planPath := filepath.Join(t.TempDir(), "plan.json")
	historyPath := filepath.Join(t.TempDir(), "history.jsonl")
	savePlan(t, planPath, []model.Candidate{
		candidateForPath(t, systemPath, model.ScopeSystem),
		candidateForPath(t, containerPath, model.ScopeContainer),
	})

	var out, errOut bytes.Buffer
	if err := runWithIO([]string{"clean", "--plan", planPath, "--apply", "--history", historyPath}, &out, &errOut); err != nil {
		t.Fatalf("clean apply should skip system/container candidates without error: %v stdout=%q stderr=%q", err, out.String(), errOut.String())
	}
	if !strings.Contains(out.String(), "would_delete=0") || !strings.Contains(out.String(), "deleted=0") || !strings.Contains(out.String(), "skipped=2") {
		t.Fatalf("clean apply should skip both unauthorized candidates, got %q", out.String())
	}
	assertFileExists(t, systemPath)
	assertFileExists(t, containerPath)
}

func TestPlanWritesFileFromTempHome(t *testing.T) {
	home := tempHome(t)
	writeFile(t, filepath.Join(home, ".cache", "pip", "http", "pkg.whl"), "wheel")
	planPath := filepath.Join(t.TempDir(), "plan.json")

	var out, errOut bytes.Buffer
	withHome(t, home, func() {
		if err := runWithIO([]string{"plan", "--out", planPath}, &out, &errOut); err != nil {
			t.Fatalf("plan --out failed: %v stdout=%q stderr=%q", err, out.String(), errOut.String())
		}
	})

	data, err := os.ReadFile(planPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte(`"plan_hash"`)) || !bytes.Contains(data, []byte(`pkg.whl`)) {
		t.Fatalf("plan file missing stable content:\n%s", data)
	}
	if strings.TrimSpace(out.String()) != "" {
		t.Fatalf("plan --out should not print ad hoc output, got %q", out.String())
	}
}

func TestReportReadsPlanAndSupportsJSON(t *testing.T) {
	home := tempHome(t)
	writeFile(t, filepath.Join(home, ".cache", "pip", "http", "pkg.whl"), "wheel")
	planPath := filepath.Join(t.TempDir(), "plan.json")

	var out, errOut bytes.Buffer
	withHome(t, home, func() {
		if err := runWithIO([]string{"plan", "--out", planPath}, &out, &errOut); err != nil {
			t.Fatal(err)
		}
	})

	out.Reset()
	errOut.Reset()
	if err := runWithIO([]string{"report", "--plan", planPath, "--format", "json"}, &out, &errOut); err != nil {
		t.Fatalf("report failed: %v stdout=%q stderr=%q", err, out.String(), errOut.String())
	}

	var doc struct {
		Summary struct {
			Count int `json:"count"`
		} `json:"summary"`
	}
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("report JSON should parse: %v\n%s", err, out.String())
	}
	if doc.Summary.Count == 0 {
		t.Fatalf("report should include candidates from plan: %s", out.String())
	}
}

func TestScanOutputsJSONReportFromTempHome(t *testing.T) {
	home := tempHome(t)
	writeFile(t, filepath.Join(home, ".cache", "pip", "http", "pkg.whl"), "wheel")

	var out, errOut bytes.Buffer
	withHome(t, home, func() {
		if err := runWithIO([]string{"scan"}, &out, &errOut); err != nil {
			t.Fatalf("scan failed: %v stdout=%q stderr=%q", err, out.String(), errOut.String())
		}
	})

	var doc struct {
		Candidates []struct {
			Path string `json:"path"`
		} `json:"candidates"`
	}
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("scan JSON should parse: %v\n%s", err, out.String())
	}
	found := false
	for _, candidate := range doc.Candidates {
		if strings.Contains(candidate.Path, "pkg.whl") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("scan should report temp home candidate: %#v", doc.Candidates)
	}
}

func tempHome(t *testing.T) string {
	t.Helper()
	home := filepath.Join(t.TempDir(), "home")
	if err := os.MkdirAll(home, 0700); err != nil {
		t.Fatal(err)
	}
	return home
}

func writableDirPlan(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "writable")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "plan.json")
	p, err := planner.Build("current-user", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := planner.Save(path, p); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0770); err != nil {
		t.Fatal(err)
	}
	return path
}

func savePlan(t *testing.T, path string, candidates []model.Candidate) {
	t.Helper()
	p, err := planner.Build("current-user", candidates)
	if err != nil {
		t.Fatal(err)
	}
	if err := planner.Save(path, p); err != nil {
		t.Fatal(err)
	}
}

func candidateForPath(t *testing.T, path string, scope model.OwnerScope) model.Candidate {
	t.Helper()
	identity, err := safety.CaptureIdentity(path)
	if err != nil {
		t.Fatal(err)
	}
	return model.Candidate{
		ID:             filepath.Base(path),
		Path:           path,
		Risk:           model.RiskSafeAuto,
		RegenerateCost: model.CostLow,
		OwnerScope:     scope,
		ActiveState:    model.ActiveInactive,
		ActionType:     model.ActionPath,
		Action:         filepath.Clean(path),
		Identity:       identity,
	}
}

func setPlanLoadRootModeForTest(root bool) func() {
	previous := planLoadRootMode
	planLoadRootMode = func() bool {
		return root
	}
	return func() {
		planLoadRootMode = previous
	}
}

func writeFile(t *testing.T, path, contents string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
}

func assertFileExists(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("expected %s to exist: %v", path, err)
	}
}

func assertFileMissing(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("expected %s to be missing, stat err=%v", path, err)
	}
}

func assertHistoryContains(t *testing.T, path, command, result, entryPath string) {
	t.Helper()
	for _, entry := range readHistoryEntries(t, path) {
		if entry.Actor != "" && entry.PlanHash != "" && entry.Command == command && entry.Result == result && entry.Path == entryPath {
			return
		}
	}
	t.Fatalf("history missing command=%q result=%q path=%q", command, result, entryPath)
}

func readHistoryEntries(t *testing.T, path string) []struct {
	Actor    string `json:"actor"`
	Command  string `json:"command"`
	PlanHash string `json:"plan_hash"`
	Result   string `json:"result"`
	Path     string `json:"path"`
} {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := bytes.Split(bytes.TrimSpace(data), []byte("\n"))
	if len(lines) == 0 {
		t.Fatalf("history must contain entries")
	}
	var entries []struct {
		Actor    string `json:"actor"`
		Command  string `json:"command"`
		PlanHash string `json:"plan_hash"`
		Result   string `json:"result"`
		Path     string `json:"path"`
	}
	for _, line := range lines {
		var entry struct {
			Actor    string `json:"actor"`
			Command  string `json:"command"`
			PlanHash string `json:"plan_hash"`
			Result   string `json:"result"`
			Path     string `json:"path"`
		}
		if err := json.Unmarshal(line, &entry); err != nil {
			t.Fatalf("history line must be JSON: %v\n%s", err, line)
		}
		entries = append(entries, entry)
	}
	return entries
}

func withHome(t *testing.T, home string, fn func()) {
	t.Helper()
	oldHome, hadHome := os.LookupEnv("HOME")
	if err := os.Setenv("HOME", home); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if hadHome {
			if err := os.Setenv("HOME", oldHome); err != nil {
				t.Fatal(err)
			}
		} else if err := os.Unsetenv("HOME"); err != nil {
			t.Fatal(err)
		}
	}()
	fn()
}

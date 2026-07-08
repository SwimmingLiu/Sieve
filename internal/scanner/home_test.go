//go:build !windows

package scanner

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/swimmingliu/sieve/internal/model"
)

func TestScanHomeClassifiesHomeCandidates(t *testing.T) {
	root := scanRoot(t)
	pip := mustWrite(t, filepath.Join(root, ".cache", "pip", "http", "pkg.whl"), "wheel")
	uv := mustWrite(t, filepath.Join(root, ".cache", "uv", "wheels-v5", "pkg.whl"), "uv")
	checkpoint := mustWrite(t, filepath.Join(root, "project", "checkpoints", "model.pt"), "checkpoint")
	build := mustWrite(t, filepath.Join(root, "project", "build", "object.o"), "object")
	unknown := mustWrite(t, filepath.Join(root, "project", "notes", "scratch.txt"), "notes")
	blocked := mustWrite(t, filepath.Join(root, ".ssh", "config"), "host example")

	candidates, err := ScanHome(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	byPath := candidatesByPath(candidates)

	assertRisk(t, byPath, pip, model.RiskSafeAuto)
	assertRisk(t, byPath, uv, model.RiskSafeAuto)
	assertRisk(t, byPath, checkpoint, model.RiskProtected)
	assertRisk(t, byPath, build, model.RiskReview)
	assertRisk(t, byPath, unknown, model.RiskReview)
	assertRisk(t, byPath, blocked, model.RiskBlocked)
	assertNoAction(t, byPath, build)
	assertNoAction(t, byPath, unknown)
}

func TestScanHomePopulatesCandidateMetadataAndIdentity(t *testing.T) {
	root := scanRoot(t)
	path := mustWrite(t, filepath.Join(root, ".cache", "pip", "http", "pkg.whl"), "wheel")

	candidates, err := ScanHome(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	candidate, ok := candidatesByPath(candidates)[filepath.Clean(path)]
	if !ok {
		t.Fatalf("candidate for %s not found in %#v", path, candidates)
	}

	if candidate.ID == "" {
		t.Fatalf("candidate ID must be populated: %#v", candidate)
	}
	if candidate.SizeBytes != int64(len("wheel")) {
		t.Fatalf("candidate size = %d, want %d", candidate.SizeBytes, len("wheel"))
	}
	if candidate.Identity == nil {
		t.Fatalf("candidate identity must be populated: %#v", candidate)
	}
	if candidate.Identity.MTime == 0 || candidate.Identity.Mode == 0 {
		t.Fatalf("candidate identity missing basic metadata: %#v", candidate.Identity)
	}
	if candidate.ActionType != model.ActionPath || candidate.Action != filepath.ToSlash(filepath.Clean(path)) {
		t.Fatalf("candidate action = (%s, %q), want path action for %q", candidate.ActionType, candidate.Action, path)
	}
}

func TestScanHomeDoesNotFollowSymlinks(t *testing.T) {
	root := scanRoot(t)
	targetRoot := scanRoot(t)
	target := mustWrite(t, filepath.Join(targetRoot, ".cache", "pip", "http", "pkg.whl"), "wheel")
	link := filepath.Join(root, "linked-cache")
	if err := os.Symlink(targetRoot, link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}

	candidates, err := ScanHome(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := candidatesByPath(candidates)[filepath.Clean(target)]; ok {
		t.Fatalf("scanner followed symlink and found target %s: %#v", target, candidates)
	}
	if _, ok := candidatesByPath(candidates)[filepath.Clean(filepath.Join(link, ".cache", "pip", "http", "pkg.whl"))]; ok {
		t.Fatalf("scanner produced candidate below symlink %s: %#v", link, candidates)
	}
}

func TestScanHomeToleratesPathErrors(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix permission semantics required")
	}
	if os.Geteuid() == 0 {
		t.Skip("root can traverse unreadable directories")
	}

	root := scanRoot(t)
	visible := mustWrite(t, filepath.Join(root, ".cache", "pip", "http", "pkg.whl"), "wheel")
	locked := filepath.Join(root, "locked")
	if err := os.MkdirAll(filepath.Join(locked, ".cache", "pip", "http"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(locked, ".cache", "pip", "http", "hidden.whl"), []byte("hidden"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(locked, 0000); err != nil {
		t.Skipf("chmod unavailable: %v", err)
	}
	defer os.Chmod(locked, 0700)

	candidates, err := ScanHome(root, nil)
	if err != nil {
		t.Fatalf("ScanHome returned global error for unreadable path: %v", err)
	}
	assertRisk(t, candidatesByPath(candidates), visible, model.RiskSafeAuto)
}

func TestScanHomeRejectsInvalidRootButToleratesMissingRoot(t *testing.T) {
	candidates, err := ScanHome("", nil)
	if err == nil {
		t.Fatalf("empty root should return an error")
	}
	if len(candidates) != 0 {
		t.Fatalf("empty root returned candidates: %#v", candidates)
	}

	missing := filepath.Join(scanRoot(t), "missing")
	candidates, err = ScanHome(missing, nil)
	if err != nil {
		t.Fatalf("missing root should be tolerated, got: %v", err)
	}
	if len(candidates) != 0 {
		t.Fatalf("missing root returned candidates: %#v", candidates)
	}
}

func mustWrite(t *testing.T, path, contents string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
	return filepath.Clean(path)
}

func scanRoot(t *testing.T) string {
	t.Helper()
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}

	oldTMP, hadTMP := os.LookupEnv("TMPDIR")
	if err := os.Setenv("TMPDIR", home); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if hadTMP {
		if err := os.Setenv("TMPDIR", oldTMP); err != nil {
			t.Fatal(err)
		}
	} else {
		if err := os.Unsetenv("TMPDIR"); err != nil {
			t.Fatal(err)
		}
	}

	abs, err := filepath.Abs(root)
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Clean(abs)
}

func candidatesByPath(candidates []model.Candidate) map[string]model.Candidate {
	out := make(map[string]model.Candidate, len(candidates))
	for _, candidate := range candidates {
		out[filepath.Clean(candidate.Path)] = candidate
	}
	return out
}

func assertRisk(t *testing.T, byPath map[string]model.Candidate, path string, want model.Risk) {
	t.Helper()
	candidate, ok := byPath[filepath.Clean(path)]
	if !ok {
		t.Fatalf("candidate for %s not found", path)
	}
	if candidate.Risk != want {
		t.Fatalf("%s risk = %s, want %s; candidate: %#v", path, candidate.Risk, want, candidate)
	}
}

func assertNoAction(t *testing.T, byPath map[string]model.Candidate, path string) {
	t.Helper()
	candidate, ok := byPath[filepath.Clean(path)]
	if !ok {
		t.Fatalf("candidate for %s not found", path)
	}
	if candidate.ActionType != model.ActionNone || candidate.Action != "" {
		t.Fatalf("%s action = (%s, %q), want no-op action", path, candidate.ActionType, candidate.Action)
	}
}

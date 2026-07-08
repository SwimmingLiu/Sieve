package rules

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/swimmingliu/sieve/internal/model"
)

func TestClassifyProtectsCheckpointPaths(t *testing.T) {
	candidate := Classify("/home/alice/project/checkpoints/model.pt", nil)

	if candidate.Risk != model.RiskProtected {
		t.Fatalf("checkpoint path risk = %s, want %s", candidate.Risk, model.RiskProtected)
	}
	if candidate.RegenerateCost != model.CostHigh {
		t.Fatalf("checkpoint path regenerate cost = %s, want %s", candidate.RegenerateCost, model.CostHigh)
	}
}

func TestClassifyPipDownloadCacheSafeAutoLowCost(t *testing.T) {
	candidate := Classify("/home/alice/.cache/pip/http/a.whl", nil)

	if candidate.Risk != model.RiskSafeAuto {
		t.Fatalf("pip download cache risk = %s, want %s", candidate.Risk, model.RiskSafeAuto)
	}
	if candidate.RegenerateCost != model.CostLow {
		t.Fatalf("pip download cache regenerate cost = %s, want %s", candidate.RegenerateCost, model.CostLow)
	}
	if candidate.ActionType != model.ActionPath || candidate.Action != candidate.Path {
		t.Fatalf("pip download cache action = (%s, %q), want path action for %q", candidate.ActionType, candidate.Action, candidate.Path)
	}
}

func TestAllowRuleCannotOverrideBuiltInProtectedPath(t *testing.T) {
	extra := []model.Rule{{
		ID:    "allow-checkpoints",
		Kind:  model.RuleAllow,
		Type:  "glob",
		Value: "**/checkpoints/**",
	}}

	candidate := Classify("/home/alice/project/checkpoints/model.pt", extra)

	if candidate.Risk != model.RiskProtected {
		t.Fatalf("allow rule changed checkpoint risk to %s, want %s", candidate.Risk, model.RiskProtected)
	}
}

func TestProtectedExtraRuleOverridesSafeAuto(t *testing.T) {
	enabled := true
	extra := []model.Rule{{
		ID:      "protect-pip-cache",
		Kind:    model.RuleProtected,
		Type:    "glob",
		Value:   "/home/alice/.cache/pip/**",
		Reason:  "local policy",
		Enabled: &enabled,
	}}

	candidate := Classify("/home/alice/.cache/pip/http/a.whl", extra)

	if candidate.Risk != model.RiskProtected {
		t.Fatalf("protected rule risk = %s, want %s", candidate.Risk, model.RiskProtected)
	}
	if candidate.RuleID != "protect-pip-cache" {
		t.Fatalf("protected rule id = %q, want %q", candidate.RuleID, "protect-pip-cache")
	}
}

func TestAllowRuleOnlyLowersReviewItems(t *testing.T) {
	extra := []model.Rule{{
		ID:     "allow-build-cache",
		Kind:   model.RuleAllow,
		Type:   "glob",
		Value:  "/home/alice/project/build/**",
		Reason: "allowed build cache",
	}}

	candidate := Classify("/home/alice/project/build/tmp.o", extra)

	if candidate.Risk != model.RiskSafeAuto {
		t.Fatalf("allow rule risk = %s, want %s", candidate.Risk, model.RiskSafeAuto)
	}
	if candidate.RegenerateCost != model.CostLow {
		t.Fatalf("allow rule regenerate cost = %s, want %s", candidate.RegenerateCost, model.CostLow)
	}
	if candidate.RuleID != "allow-build-cache" {
		t.Fatalf("allow rule id = %q, want %q", candidate.RuleID, "allow-build-cache")
	}
	if candidate.Reason != "allowed build cache" {
		t.Fatalf("allow rule reason = %q, want %q", candidate.Reason, "allowed build cache")
	}
	if candidate.Confidence <= 0 || candidate.Confidence > 1 {
		t.Fatalf("allow rule confidence = %v, want in (0, 1]", candidate.Confidence)
	}
}

func TestDisabledRuleIsIgnored(t *testing.T) {
	disabled := false
	extra := []model.Rule{{
		ID:      "disabled-allow",
		Kind:    model.RuleAllow,
		Type:    "glob",
		Value:   "/home/alice/project/build/**",
		Enabled: &disabled,
	}}

	candidate := Classify("/home/alice/project/build/tmp.o", extra)

	if candidate.RuleID == "disabled-allow" {
		t.Fatalf("disabled rule must not be recorded: %#v", candidate)
	}
	if candidate.Risk != model.RiskReview {
		t.Fatalf("disabled allow risk = %s, want %s", candidate.Risk, model.RiskReview)
	}
}

func TestUnknownDirectoryRemainsReview(t *testing.T) {
	candidate := Classify("/home/alice/project/misc-notes", nil)

	if candidate.Risk != model.RiskReview {
		t.Fatalf("unknown directory risk = %s, want %s", candidate.Risk, model.RiskReview)
	}
	if candidate.ActionType != model.ActionNone {
		t.Fatalf("unknown directory action type = %s, want %s", candidate.ActionType, model.ActionNone)
	}
}

func TestReviewBuildOutputHasNoCleanupActionWithoutAllow(t *testing.T) {
	candidate := Classify("/home/alice/project/build/tmp.o", nil)

	if candidate.Risk != model.RiskReview {
		t.Fatalf("build output risk = %s, want %s", candidate.Risk, model.RiskReview)
	}
	if candidate.ActionType != model.ActionNone || candidate.Action != "" {
		t.Fatalf("review build output action = (%s, %q), want no action", candidate.ActionType, candidate.Action)
	}
}

func TestBlockedSystemPathHasNoCleanupAction(t *testing.T) {
	candidate := Classify("/etc/passwd", nil)

	if candidate.Risk != model.RiskBlocked {
		t.Fatalf("system path risk = %s, want %s", candidate.Risk, model.RiskBlocked)
	}
	if candidate.ActionType != model.ActionNone || candidate.Action != "" {
		t.Fatalf("blocked path action = (%s, %q), want no action", candidate.ActionType, candidate.Action)
	}
}

func TestHomeRootIsBlockedButHomeChildCanBeClassified(t *testing.T) {
	root := Classify("/home", nil)
	if root.Risk != model.RiskBlocked {
		t.Fatalf("/home risk = %s, want %s", root.Risk, model.RiskBlocked)
	}

	child := Classify("/home/alice/.cache/pip/http/a.whl", nil)
	if child.Risk != model.RiskSafeAuto {
		t.Fatalf("home child risk = %s, want %s", child.Risk, model.RiskSafeAuto)
	}
}

func TestSymlinkToBlockedPathIsBlockedBySafetyBoundary(t *testing.T) {
	link := filepath.Join(t.TempDir(), "etc-link")
	if err := os.Symlink("/etc", link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}

	candidate := Classify(link, nil)

	if candidate.Risk != model.RiskBlocked {
		t.Fatalf("symlink to blocked path risk = %s, want %s", candidate.Risk, model.RiskBlocked)
	}
}

func TestSymlinkFromSafeCacheToProtectedPathIsBlocked(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "project", "checkpoints")
	if err := os.MkdirAll(target, 0700); err != nil {
		t.Fatal(err)
	}
	cache := filepath.Join(dir, ".cache", "pip", "http")
	if err := os.MkdirAll(cache, 0700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(cache, "link")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}

	candidate := Classify(link, nil)

	if candidate.Risk != model.RiskBlocked {
		t.Fatalf("safe-cache symlink to protected path risk = %s, want %s", candidate.Risk, model.RiskBlocked)
	}
}

func TestAncestorSymlinkToProtectedPathIsBlocked(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "project", "checkpoints")
	if err := os.MkdirAll(filepath.Join(target, ".cache", "pip", "http"), 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(target, ".cache", "pip", "http", "a.whl")
	if err := os.WriteFile(file, []byte("wheel"), 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}

	candidate := Classify(filepath.Join(link, ".cache", "pip", "http", "a.whl"), nil)

	if candidate.Risk != model.RiskBlocked {
		t.Fatalf("ancestor symlink to protected path risk = %s, want %s", candidate.Risk, model.RiskBlocked)
	}
}

func TestAncestorSymlinkToBlockedPathIsBlocked(t *testing.T) {
	dir := t.TempDir()
	link := filepath.Join(dir, "link")
	if err := os.Symlink("/etc", link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}

	candidate := Classify(filepath.Join(link, "hosts"), nil)

	if candidate.Risk != model.RiskBlocked {
		t.Fatalf("ancestor symlink to blocked path risk = %s, want %s", candidate.Risk, model.RiskBlocked)
	}
}

func TestBrokenSymlinkInSafeCacheIsBlocked(t *testing.T) {
	cache := filepath.Join(t.TempDir(), ".cache", "pip", "http")
	if err := os.MkdirAll(cache, 0700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(cache, "broken")
	if err := os.Symlink(filepath.Join(cache, "missing-target"), link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}

	candidate := Classify(link, nil)

	if candidate.Risk != model.RiskBlocked {
		t.Fatalf("broken symlink in safe cache risk = %s, want %s", candidate.Risk, model.RiskBlocked)
	}
}

func TestProtectedCacheAndEnvRootsAreProtected(t *testing.T) {
	for _, path := range []string{
		"/home/alice/.cache/huggingface",
		"/home/alice/miniconda3/envs",
		"/home/alice/anaconda3/envs",
	} {
		candidate := Classify(path, nil)
		if candidate.Risk != model.RiskProtected {
			t.Fatalf("%s risk = %s, want %s", path, candidate.Risk, model.RiskProtected)
		}
	}
}

func TestSensitiveHomePathsAreBlocked(t *testing.T) {
	for _, path := range []string{
		"/home/alice/.ssh",
		"/home/alice/.gnupg/private-keys-v1.d",
		"/home/alice/.kube/config",
		"/home/alice/.local/share/keyrings/login.keyring",
		"/home/alice/.config/gh/hosts.yml",
		"/home/alice/project/credentials.json",
		"/home/alice/project/secret-store/token",
	} {
		candidate := Classify(path, nil)
		if candidate.Risk != model.RiskBlocked {
			t.Fatalf("%s risk = %s, want %s", path, candidate.Risk, model.RiskBlocked)
		}
	}
}

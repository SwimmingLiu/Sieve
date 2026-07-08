//go:build !windows

// Sieve supports Unix-style server paths for Linux deployment and macOS development/testing; Windows is unsupported.
package safety

import (
	"os"
	"path/filepath"
	"testing"
)

func TestValidateDeletionPathRejectsDangerousPaths(t *testing.T) {
	for _, path := range []string{
		"",
		"relative/path",
		"/tmp/../etc/passwd",
		"/home/alice/../bob/.cache",
		"/home",
		"/",
		"/etc/passwd",
		"/proc/cpuinfo",
		"/root/.cache",
		"/tmp/a\nb",
	} {
		if err := ValidateDeletionPath(path); err == nil {
			t.Fatalf("expected %q to be rejected", path)
		}
	}
}

func TestValidateDeletionPathAllowsHomeChildren(t *testing.T) {
	if err := ValidateDeletionPath("/home/alice/.cache/pip"); err != nil {
		t.Fatalf("expected home child to be allowed for later policy checks: %v", err)
	}
}

func TestValidateProjectPatternRejectsEscapes(t *testing.T) {
	for _, pattern := range []string{"/abs/path", "../outside", "safe/../outside", "data/../../outside", "safe/\nname"} {
		if err := ValidateProjectPattern(pattern); err == nil {
			t.Fatalf("expected project pattern %q to be rejected", pattern)
		}
	}
	if err := ValidateProjectPattern("build/**"); err != nil {
		t.Fatalf("expected relative in-project pattern: %v", err)
	}
}

func TestValidateDeletionPathRejectsSymlinkToBlocked(t *testing.T) {
	dir := t.TempDir()
	link := filepath.Join(dir, "etc-link")
	if err := os.Symlink("/etc", link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if err := ValidateDeletionPath(link); err == nil {
		t.Fatalf("symlink to blocked target must be rejected")
	}
}

func TestValidateDeletionPathRejectsSymlinkToProtected(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "project", "checkpoints")
	if err := os.MkdirAll(target, 0700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "checkpoint-link")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if err := ValidateDeletionPath(link); err == nil {
		t.Fatalf("symlink to protected target must be rejected")
	}
}

func TestValidateDeletionPathRejectsAncestorSymlinkToProtected(t *testing.T) {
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

	if err := ValidateDeletionPath(filepath.Join(link, ".cache", "pip", "http", "a.whl")); err == nil {
		t.Fatalf("path through ancestor symlink to protected target must be rejected")
	}
}

func TestValidateDeletionPathRejectsAncestorSymlinkToBlocked(t *testing.T) {
	dir := t.TempDir()
	link := filepath.Join(dir, "link")
	if err := os.Symlink("/etc", link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}

	if err := ValidateDeletionPath(filepath.Join(link, "hosts")); err == nil {
		t.Fatalf("path through ancestor symlink to blocked target must be rejected")
	}
}

func TestValidateDeletionPathRejectsBrokenSymlink(t *testing.T) {
	dir := t.TempDir()
	link := filepath.Join(dir, "broken-link")
	if err := os.Symlink(filepath.Join(dir, "missing"), link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if err := ValidateDeletionPath(link); err == nil {
		t.Fatalf("broken symlink must be rejected")
	}
}

func TestValidateDeletionPathRejectsProtectedRoots(t *testing.T) {
	for _, path := range []string{
		"/home/alice/.cache/huggingface",
		"/home/alice/miniconda3/envs",
		"/home/alice/anaconda3/envs",
		"/home/alice/project/checkpoints",
		"/home/alice/project/model.safetensors",
		"/home/alice/project/export.onnx",
	} {
		if err := ValidateDeletionPath(path); err == nil {
			t.Fatalf("protected root %q must be rejected", path)
		}
	}
}

func TestValidateDeletionPathRejectsSensitiveHomePaths(t *testing.T) {
	for _, path := range []string{
		"/home/alice/.ssh",
		"/home/alice/.gnupg/private-keys-v1.d",
		"/home/alice/.kube/config",
		"/home/alice/.local/share/keyrings/login.keyring",
		"/home/alice/.config/gh/hosts.yml",
		"/home/alice/project/credentials.json",
		"/home/alice/project/secret-store/token",
	} {
		if err := ValidateDeletionPath(path); err == nil {
			t.Fatalf("sensitive path %q must be rejected", path)
		}
	}
}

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

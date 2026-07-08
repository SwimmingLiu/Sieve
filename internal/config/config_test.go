//go:build !windows

package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/swimmingliu/sieve/internal/model"
)

func TestLoadFileParsesProtectedUserGlobRule(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	data := []byte(`[[rules]]
kind = "protected"
scope = "user"
type = "glob"
value = "**/checkpoints/**"
reason = "model checkpoints"
`)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadFile(path, false)
	if err != nil {
		t.Fatal(err)
	}

	if len(cfg.Rules) != 1 {
		t.Fatalf("expected 1 rule, got %d: %#v", len(cfg.Rules), cfg.Rules)
	}
	rule := cfg.Rules[0]
	if rule.Kind != model.RuleProtected ||
		rule.Scope != model.RuleScopeUser ||
		rule.Type != "glob" ||
		rule.Value != "**/checkpoints/**" ||
		rule.Reason != "model checkpoints" ||
		rule.Source != path {
		t.Fatalf("unexpected rule: %#v", rule)
	}
}

func TestRootModeRejectsGroupWritableConfig(t *testing.T) {
	path := writeModeConfig(t, 0620)

	if _, err := LoadFile(path, true); err == nil {
		t.Fatalf("root mode must reject group-writable config")
	}
}

func TestRootModeRejectsWorldWritableConfig(t *testing.T) {
	path := writeModeConfig(t, 0602)

	if _, err := LoadFile(path, true); err == nil {
		t.Fatalf("root mode must reject world-writable config")
	}
}

func TestRootModeRejectsSymlinkConfig(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(target, []byte(""), 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link.toml")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}

	if _, err := LoadFile(link, true); err == nil {
		t.Fatalf("root mode must reject symlink config")
	}
}

func TestRootModeRejectsWritableContainingDirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "writable")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0770); err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(path, []byte(""), 0600); err != nil {
		t.Fatal(err)
	}

	if _, err := LoadFile(path, true); err == nil {
		t.Fatalf("root mode must reject config in group/world-writable directory without sticky bit")
	}
}

func TestRootModeRejectsStickyWorldWritableContainingDirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "sticky")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, os.ModeSticky|0777); err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(path, []byte(""), 0600); err != nil {
		t.Fatal(err)
	}

	if _, err := LoadFile(path, true); err == nil {
		t.Fatalf("root mode must reject config in sticky world-writable directory")
	}
}

func TestValidateConfigFileRejectsOwnerMismatch(t *testing.T) {
	path := writeModeConfig(t, 0600)
	expectedUID := os.Geteuid() + 1

	if err := validateConfigFile(path, expectedUID); err == nil {
		t.Fatalf("root mode must reject config owner mismatch")
	}
}

func TestValidateConfigDirRejectsOwnerMismatch(t *testing.T) {
	dir := t.TempDir()
	expectedUID := os.Geteuid() + 1

	if err := validateConfigDir(dir, expectedUID); err == nil {
		t.Fatalf("root mode must reject config directory owner mismatch")
	}
}

func writeModeConfig(t *testing.T, mode os.FileMode) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte(""), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
	return path
}

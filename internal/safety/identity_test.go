//go:build !windows

package safety

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCaptureAndValidateIdentity(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache")
	if err := os.WriteFile(path, []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}

	id, err := CaptureIdentity(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateIdentity(path, id); err != nil {
		t.Fatalf("identity should validate: %v", err)
	}

	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("y"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := ValidateIdentity(path, id); err == nil {
		t.Fatalf("replaced file must not validate")
	}
}

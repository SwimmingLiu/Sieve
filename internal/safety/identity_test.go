//go:build linux || darwin || freebsd || openbsd || netbsd

package safety

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/swimmingliu/sieve/internal/model"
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

func TestValidateIdentityRejectsMissingExpectedIdentity(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache")
	if err := os.WriteFile(path, []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}

	if err := ValidateIdentity(path, nil); err == nil {
		t.Fatalf("missing expected identity must not validate")
	}
}

func TestValidateIdentityRejectsMissingPath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing")

	id := &model.FileIdentity{}
	if err := ValidateIdentity(path, id); err == nil {
		t.Fatalf("missing path must not validate")
	}
}

func TestValidateIdentityRejectsMetadataChangeOnSameInode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache")
	if err := os.WriteFile(path, []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}

	id, err := CaptureIdentity(path)
	if err != nil {
		t.Fatal(err)
	}

	time.Sleep(2 * time.Millisecond)
	if err := os.WriteFile(path, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}

	if err := ValidateIdentity(path, id); err == nil {
		t.Fatalf("metadata change on same inode must not validate")
	}
}

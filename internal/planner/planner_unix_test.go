//go:build !windows

package planner

import (
	"os"
	"path/filepath"
	"testing"
)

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

func TestRootModeRejectsNonRootOwnedPlanWhenNotRoot(t *testing.T) {
	if os.Geteuid() == rootOwnedPlanUID {
		t.Skip("non-root-owned plan rejection requires non-root test process")
	}

	path := filepath.Join(t.TempDir(), "plan.json")
	if err := Save(path, mustBuildPlan(t)); err != nil {
		t.Fatal(err)
	}

	if _, err := Load(path, true); err == nil {
		t.Fatalf("root mode must reject plan file not owned by root")
	}
}

func TestValidatePlanFileRejectsWritablePlan(t *testing.T) {
	path := filepath.Join(t.TempDir(), "plan.json")
	if err := Save(path, mustBuildPlan(t)); err != nil {
		t.Fatal(err)
	}

	if err := os.Chmod(path, 0620); err != nil {
		t.Fatal(err)
	}
	if err := validatePlanFile(path, os.Geteuid()); err == nil {
		t.Fatalf("root mode must reject group-writable plan")
	}

	if err := os.Chmod(path, 0602); err != nil {
		t.Fatal(err)
	}
	if err := validatePlanFile(path, os.Geteuid()); err == nil {
		t.Fatalf("root mode must reject world-writable plan")
	}
}

func TestValidatePlanFileRejectsWritableContainingDirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "writable")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0770); err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(dir, "plan.json")
	if err := Save(path, mustBuildPlan(t)); err != nil {
		t.Fatal(err)
	}

	if err := validatePlanFile(path, os.Geteuid()); err == nil {
		t.Fatalf("root mode must reject plan in group/world-writable directory")
	}
}

func TestValidatePlanFileRejectsStickyWorldWritableContainingDirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "sticky")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, os.ModeSticky|0777); err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(dir, "plan.json")
	if err := Save(path, mustBuildPlan(t)); err != nil {
		t.Fatal(err)
	}

	if err := validatePlanFile(path, os.Geteuid()); err == nil {
		t.Fatalf("root mode must reject plan in sticky world-writable directory")
	}
}

func TestValidatePlanFileRejectsFileOwnerMismatch(t *testing.T) {
	path := filepath.Join(t.TempDir(), "plan.json")
	if err := Save(path, mustBuildPlan(t)); err != nil {
		t.Fatal(err)
	}

	if err := validatePlanFile(path, os.Geteuid()+1); err == nil {
		t.Fatalf("root mode must reject plan file owner mismatch")
	}
}

func TestValidatePlanDirRejectsOwnerMismatch(t *testing.T) {
	dir := t.TempDir()

	if err := validatePlanDir(dir, os.Geteuid()+1); err == nil {
		t.Fatalf("root mode must reject plan directory owner mismatch")
	}
}

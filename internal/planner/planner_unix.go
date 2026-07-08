//go:build !windows

package planner

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

const rootOwnedPlanUID = 0

func validateRootOwnedPlanFile(path string) error {
	return validatePlanFile(path, rootOwnedPlanUID)
}

func validatePlanFile(path string, expectedUID int) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("plan must not be symlink: %s", path)
	}
	uid, err := fileOwnerUID(info)
	if err != nil {
		return err
	}
	if uid != expectedUID {
		return fmt.Errorf("plan owner UID %d does not match required UID %d: %s", uid, expectedUID, path)
	}
	if info.Mode().Perm()&0022 != 0 {
		return fmt.Errorf("plan is group/world writable: %s", path)
	}
	if err := validatePlanDir(filepath.Dir(path), expectedUID); err != nil {
		return err
	}
	return nil
}

func validatePlanDir(path string, expectedUID int) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	uid, err := fileOwnerUID(info)
	if err != nil {
		return err
	}
	if uid != expectedUID {
		return fmt.Errorf("plan directory owner UID %d does not match required UID %d: %s", uid, expectedUID, path)
	}
	if info.Mode().Perm()&0022 != 0 {
		return fmt.Errorf("plan directory is group/world writable: %s", path)
	}
	return nil
}

func fileOwnerUID(info os.FileInfo) (int, error) {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, fmt.Errorf("unsupported stat type for %s", info.Name())
	}
	return int(stat.Uid), nil
}

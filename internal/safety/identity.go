//go:build linux || darwin || freebsd || openbsd || netbsd

package safety

import (
	"fmt"
	"os"
	"syscall"

	"github.com/swimmingliu/sieve/internal/model"
)

func CaptureIdentity(path string) (*model.FileIdentity, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return nil, fmt.Errorf("unsupported stat type for %s", path)
	}
	return &model.FileIdentity{
		Dev:   uint64(stat.Dev),
		Inode: uint64(stat.Ino),
		UID:   stat.Uid,
		GID:   stat.Gid,
		Mode:  uint32(info.Mode()),
		MTime: info.ModTime().UnixNano(),
	}, nil
}

func ValidateIdentity(path string, expected *model.FileIdentity) error {
	if expected == nil {
		return fmt.Errorf("missing identity for %s", path)
	}
	actual, err := CaptureIdentity(path)
	if err != nil {
		return err
	}
	if *actual != *expected {
		return fmt.Errorf("identity changed for %s", path)
	}
	return nil
}

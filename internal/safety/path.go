//go:build !windows

// Package safety validates Unix-style server paths for Linux deployment and macOS development.
package safety

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

func ValidateDeletionPath(path string) error {
	if path == "" {
		return errors.New("empty path")
	}
	if !filepath.IsAbs(path) {
		return fmt.Errorf("path must be absolute: %s", path)
	}
	if hasControl(path) {
		return errors.New("path contains control character")
	}
	if hasDotDotComponent(path) {
		return fmt.Errorf("path traversal is not allowed: %s", path)
	}

	cleaned := filepath.Clean(path)
	if isBlockedPath(cleaned) {
		return fmt.Errorf("blocked path: %s", cleaned)
	}

	if info, err := os.Lstat(cleaned); err == nil && info.Mode()&os.ModeSymlink != 0 {
		target, err := os.Readlink(cleaned)
		if err != nil {
			return fmt.Errorf("read symlink target: %w", err)
		}
		if !filepath.IsAbs(target) {
			target = filepath.Join(filepath.Dir(cleaned), target)
		}
		target = filepath.Clean(target)
		if isBlockedPath(target) {
			return fmt.Errorf("symlink target is blocked: %s -> %s", cleaned, target)
		}
	}

	if target, err := filepath.EvalSymlinks(cleaned); err == nil {
		target = filepath.Clean(target)
		if target != cleaned && isBlockedPath(target) {
			return fmt.Errorf("symlink target is blocked: %s -> %s", cleaned, target)
		}
	}

	return nil
}

func ValidateProjectPattern(pattern string) error {
	if pattern == "" {
		return errors.New("empty pattern")
	}
	if filepath.IsAbs(pattern) {
		return fmt.Errorf("project pattern must be relative: %s", pattern)
	}
	if hasControl(pattern) {
		return errors.New("pattern contains control character")
	}
	if hasDotDotComponent(pattern) {
		return fmt.Errorf("project pattern escapes root: %s", pattern)
	}
	return nil
}

func hasControl(s string) bool {
	for _, r := range s {
		if unicode.IsControl(r) {
			return true
		}
	}
	return false
}

func hasDotDotComponent(path string) bool {
	for _, part := range strings.Split(path, string(os.PathSeparator)) {
		if part == ".." {
			return true
		}
	}
	return false
}

func isBlockedPath(path string) bool {
	switch path {
	case "/", "/bin", "/boot", "/dev", "/etc", "/home", "/lib", "/lib64", "/proc", "/root", "/run", "/sbin", "/sys", "/usr", "/var/lib":
		return true
	}

	for _, prefix := range []string{
		"/bin/",
		"/boot/",
		"/dev/",
		"/etc/",
		"/lib/",
		"/lib64/",
		"/proc/",
		"/root/",
		"/run/",
		"/sbin/",
		"/sys/",
		"/usr/",
		"/var/lib/",
	} {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}

	return false
}

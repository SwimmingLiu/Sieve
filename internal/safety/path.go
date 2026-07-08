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
	if isProtectedPath(cleaned) {
		return fmt.Errorf("protected path: %s", cleaned)
	}
	if isSensitivePath(cleaned) {
		return fmt.Errorf("sensitive path: %s", cleaned)
	}

	info, lstatErr := os.Lstat(cleaned)
	if lstatErr != nil {
		return nil
	}
	if info.Mode()&os.ModeSymlink != 0 {
		target, err := os.Readlink(cleaned)
		if err != nil {
			return fmt.Errorf("read symlink target: %w", err)
		}
		if !filepath.IsAbs(target) {
			target = filepath.Join(filepath.Dir(cleaned), target)
		}
		target = filepath.Clean(target)
		if isUnsafeTarget(target) {
			return fmt.Errorf("symlink target is unsafe: %s -> %s", cleaned, target)
		}

		resolved, err := filepath.EvalSymlinks(cleaned)
		if err != nil {
			return fmt.Errorf("resolve symlinks: %w", err)
		}
		resolved = filepath.Clean(resolved)
		if isUnsafeTarget(resolved) {
			return fmt.Errorf("symlink target is unsafe: %s -> %s", cleaned, resolved)
		}
		return nil
	}

	resolved, err := filepath.EvalSymlinks(cleaned)
	if err != nil {
		return fmt.Errorf("resolve symlinks: %w", err)
	}
	resolved = filepath.Clean(resolved)
	if resolved != cleaned && isUnsafeTarget(resolved) {
		return fmt.Errorf("resolved path is unsafe: %s -> %s", cleaned, resolved)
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
	case "/", "/bin", "/boot", "/dev", "/etc", "/home", "/lib", "/lib64", "/private/etc", "/proc", "/root", "/run", "/sbin", "/sys", "/usr", "/var/lib":
		return true
	}

	for _, prefix := range []string{
		"/bin/",
		"/boot/",
		"/dev/",
		"/etc/",
		"/lib/",
		"/lib64/",
		"/private/etc/",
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

func isUnsafeTarget(path string) bool {
	return isBlockedPath(path) || isProtectedPath(path) || isSensitivePath(path)
}

func isProtectedPath(path string) bool {
	slashed := filepath.ToSlash(filepath.Clean(path))
	components := pathComponents(slashed)
	if hasAdjacentComponents(components, "wandb", "artifacts") {
		return true
	}

	protectedDirs := map[string]bool{
		"data": true, "datasets": true, "raw": true, "processed": true,
		"annotations": true, "labels": true, "weights": true, "checkpoints": true,
		"results": true, "outputs": true, "runs": true, "experiments": true,
		"benchmark": true, "baseline": true, "pretrained": true, "finetuned": true,
		"tensorboard": true, "lightning_logs": true, "slurm": true, "sbatch": true,
		"jobout": true,
	}
	for _, component := range components {
		if protectedDirs[strings.ToLower(component)] {
			return true
		}
	}

	return containsPathTree(slashed, "/.cache/huggingface") ||
		containsPathTree(slashed, "/huggingface/hub") ||
		containsPathTree(slashed, "/huggingface/datasets") ||
		containsPathTree(slashed, "/.conda/envs") ||
		containsPathTree(slashed, "/conda/envs") ||
		containsPathTree(slashed, "/miniconda3/envs") ||
		containsPathTree(slashed, "/anaconda3/envs") ||
		hasAnyComponent(components, ".venv", "venv", "virtualenv", "env") ||
		hasModelArtifactExtension(slashed)
}

func isSensitivePath(path string) bool {
	components := pathComponents(filepath.ToSlash(filepath.Clean(path)))
	if hasAnyComponent(components, ".ssh", ".gnupg", ".kube", ".aws", ".azure", ".docker", "keyrings", "keychain", "secret-store", "secrets") {
		return true
	}
	if hasAdjacentComponents(components, ".config", "gh") {
		return true
	}
	for _, component := range components {
		name := strings.ToLower(component)
		if strings.Contains(name, "credential") ||
			strings.Contains(name, "keyring") ||
			strings.Contains(name, "secret") ||
			name == "id_rsa" ||
			name == "id_ed25519" ||
			name == "known_hosts" {
			return true
		}
	}
	return false
}

func containsPathTree(path, tree string) bool {
	path = strings.TrimRight(path, "/")
	tree = strings.TrimRight(tree, "/")
	return strings.Contains(path+"/", tree+"/")
}

func hasModelArtifactExtension(path string) bool {
	lower := strings.ToLower(path)
	for _, ext := range []string{".pt", ".pth", ".ckpt", ".safetensors", ".h5", ".pb", ".onnx"} {
		if strings.HasSuffix(lower, ext) {
			return true
		}
	}
	return false
}

func pathComponents(path string) []string {
	trimmed := strings.Trim(path, "/")
	if trimmed == "" {
		return nil
	}
	return strings.Split(trimmed, "/")
}

func hasAnyComponent(components []string, names ...string) bool {
	wanted := make(map[string]bool, len(names))
	for _, name := range names {
		wanted[name] = true
	}
	for _, component := range components {
		if wanted[strings.ToLower(component)] {
			return true
		}
	}
	return false
}

func hasAdjacentComponents(components []string, first, second string) bool {
	for i := 0; i < len(components)-1; i++ {
		if strings.EqualFold(components[i], first) && strings.EqualFold(components[i+1], second) {
			return true
		}
	}
	return false
}

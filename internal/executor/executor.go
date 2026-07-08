//go:build !windows

package executor

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/swimmingliu/sieve/internal/model"
	"github.com/swimmingliu/sieve/internal/safety"
)

type Options struct {
	Preview bool
	Apply   bool
}

type Result struct {
	WouldDelete []string
	Deleted     []string
	Skipped     []string
	Errors      []error
}

func Execute(plan model.Plan, opts Options) Result {
	var res Result
	for _, candidate := range plan.Candidates {
		if !strictlyExecutable(candidate) {
			res.Skipped = append(res.Skipped, candidate.Path)
			continue
		}
		if opts.Preview || !opts.Apply {
			res.WouldDelete = append(res.WouldDelete, candidate.Path)
			continue
		}
		if err := validateFinalDeletion(candidate); err != nil {
			res.Errors = append(res.Errors, err)
			continue
		}
		if err := removeViaQuarantine(candidate); err != nil {
			res.Errors = append(res.Errors, err)
			continue
		}
		res.Deleted = append(res.Deleted, candidate.Path)
	}
	return res
}

func strictlyExecutable(candidate model.Candidate) bool {
	return candidate.DefaultExecutable() &&
		candidate.ActionType == model.ActionPath &&
		candidate.Action != "" &&
		filepath.Clean(candidate.Action) == filepath.Clean(candidate.Path)
}

func validateFinalDeletion(candidate model.Candidate) error {
	if err := safety.ValidateDeletionPath(candidate.Path); err != nil {
		return err
	}
	info, err := os.Lstat(candidate.Path)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("refusing to delete symlink: %s", candidate.Path)
	}
	if err := safety.ValidateIdentity(candidate.Path, candidate.Identity); err != nil {
		return err
	}
	return nil
}

func removeViaQuarantine(candidate model.Candidate) error {
	return removeViaQuarantineWithHook(candidate, nil)
}

func removeViaQuarantineWithHook(candidate model.Candidate, afterRename func(original, target string) error) error {
	cleaned := filepath.Clean(candidate.Path)
	parent := filepath.Dir(cleaned)
	qdir, err := os.MkdirTemp(parent, ".sieve-delete-*")
	if err != nil {
		return err
	}
	target := filepath.Join(qdir, "target")
	if err := os.Rename(cleaned, target); err != nil {
		_ = os.Remove(qdir)
		return err
	}
	if afterRename != nil {
		if err := afterRename(cleaned, target); err != nil {
			return err
		}
	}
	if err := validateQuarantineTarget(qdir, target, candidate.Identity); err != nil {
		return err
	}
	return os.RemoveAll(qdir)
}

func validateQuarantineTarget(qdir, target string, expected *model.FileIdentity) error {
	if !isWithinDir(qdir, target) {
		return fmt.Errorf("quarantine target escaped quarantine directory: %s", target)
	}
	info, err := os.Lstat(target)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("refusing to delete quarantined symlink: %s", target)
	}
	if err := safety.ValidateIdentity(target, expected); err != nil {
		return err
	}
	return nil
}

func isWithinDir(dir, path string) bool {
	dirAbs, err := filepath.Abs(dir)
	if err != nil {
		return false
	}
	pathAbs, err := filepath.Abs(path)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(dirAbs, pathAbs)
	if err != nil {
		return false
	}
	return rel != "." && rel != ".." && !filepath.IsAbs(rel) && !strings.HasPrefix(rel, ".."+string(os.PathSeparator))
}

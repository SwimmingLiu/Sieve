//go:build !windows

package executor

import (
	"fmt"
	"os"
	"path/filepath"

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
		if err := removeViaQuarantine(candidate.Path); err != nil {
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

func removeViaQuarantine(path string) error {
	cleaned := filepath.Clean(path)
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
	return os.RemoveAll(qdir)
}

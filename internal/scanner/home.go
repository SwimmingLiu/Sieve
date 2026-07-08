//go:build !windows

// Package scanner discovers cleanup candidates on Unix-like systems.
package scanner

import (
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"

	"github.com/swimmingliu/sieve/internal/model"
	"github.com/swimmingliu/sieve/internal/rules"
	"github.com/swimmingliu/sieve/internal/safety"
)

func ScanHome(root string, extra []model.Rule) ([]model.Candidate, error) {
	if root == "" {
		return nil, errors.New("empty root")
	}

	cleanRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("resolve root: %w", err)
	}
	cleanRoot = filepath.Clean(cleanRoot)

	var candidates []model.Candidate
	err = filepath.WalkDir(cleanRoot, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if filepath.Clean(path) == cleanRoot {
			return nil
		}
		if entry.Type()&fs.ModeSymlink != 0 {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		info, err := entry.Info()
		if err != nil {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		candidate := rules.Classify(path, extra)
		fillCandidate(&candidate, info)
		candidates = append(candidates, candidate)
		return nil
	})
	if err != nil && os.IsNotExist(err) {
		return candidates, nil
	}
	return candidates, err
}

func fillCandidate(candidate *model.Candidate, info fs.FileInfo) {
	candidate.Path = filepath.ToSlash(filepath.Clean(candidate.Path))
	candidate.ID = stableID(candidate.Path)
	candidate.SizeBytes = info.Size()

	if candidate.ActiveState == "" {
		candidate.ActiveState = model.ActiveInactive
	}
	if candidate.OwnerScope == "" {
		candidate.OwnerScope = model.ScopeCurrentUser
	}
	if candidate.ActionType == "" {
		candidate.ActionType = model.ActionPath
		candidate.Action = candidate.Path
	}
	if candidate.Identity == nil {
		if identity, err := safety.CaptureIdentity(candidate.Path); err == nil {
			candidate.Identity = identity
			if candidate.Owner == "" {
				candidate.Owner = strconv.FormatUint(uint64(identity.UID), 10)
			}
		}
	}
}

func stableID(path string) string {
	sum := sha1.Sum([]byte(path))
	return hex.EncodeToString(sum[:8])
}

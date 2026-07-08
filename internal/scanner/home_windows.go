//go:build windows

// Package scanner is unsupported on Windows.
package scanner

import (
	"errors"

	"github.com/swimmingliu/sieve/internal/model"
)

var ErrUnsupportedPlatform = errors.New("scanner: unsupported platform windows")

func ScanHome(root string, extra []model.Rule) ([]model.Candidate, error) {
	return nil, ErrUnsupportedPlatform
}

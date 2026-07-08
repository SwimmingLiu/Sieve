//go:build windows

package executor

import (
	"errors"

	"github.com/swimmingliu/sieve/internal/model"
)

var ErrUnsupportedPlatform = errors.New("executor: unsupported platform")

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
	return Result{Errors: []error{ErrUnsupportedPlatform}}
}

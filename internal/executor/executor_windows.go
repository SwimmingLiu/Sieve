//go:build windows

package executor

import (
	"context"
	"errors"

	"github.com/swimmingliu/sieve/internal/model"
)

var ErrUnsupportedPlatform = errors.New("executor: unsupported platform")

type Options struct {
	Preview         bool
	Apply           bool
	AllowedCommands map[string]CommandSpec
	Runner          Runner
}

type Result struct {
	WouldDelete []string
	Deleted     []string
	Skipped     []string
	Errors      []error
	ErrorPaths  []string
}

type CommandSpec struct {
	ID string
}

type Runner interface {
	Run(context.Context, CommandSpec) error
}

func Execute(plan model.Plan, opts Options) Result {
	return Result{Errors: []error{ErrUnsupportedPlatform}}
}

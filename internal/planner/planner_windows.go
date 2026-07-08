//go:build windows

package planner

import "errors"

var errRootModeUnsupported = errors.New("planner root mode file trust checks are unsupported on windows")

func validateRootOwnedPlanFile(path string) error {
	return errRootModeUnsupported
}

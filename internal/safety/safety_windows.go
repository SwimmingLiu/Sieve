//go:build windows

package safety

import (
	"errors"

	"github.com/swimmingliu/sieve/internal/model"
)

var ErrUnsupportedPlatform = errors.New("safety: unsupported platform")

func ValidateDeletionPath(path string) error {
	return ErrUnsupportedPlatform
}

func ValidateProjectPattern(pattern string) error {
	return ErrUnsupportedPlatform
}

func CaptureIdentity(path string) (*model.FileIdentity, error) {
	return nil, ErrUnsupportedPlatform
}

func ValidateIdentity(path string, expected *model.FileIdentity) error {
	return ErrUnsupportedPlatform
}

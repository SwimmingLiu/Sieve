//go:build windows

package config

import (
	"errors"
	"testing"
)

func TestLoadFileReturnsUnsupportedPlatform(t *testing.T) {
	if _, err := LoadFile("config.toml", false); !errors.Is(err, ErrUnsupportedPlatform) {
		t.Fatalf("expected unsupported platform error, got %v", err)
	}
}

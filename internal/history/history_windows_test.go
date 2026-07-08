//go:build windows

package history

import (
	"errors"
	"testing"
)

func TestAppendReturnsUnsupportedPlatformOnWindows(t *testing.T) {
	err := Append(`C:\Users\alice\AppData\Local\sieve\history.jsonl`, Entry{Actor: "alice"})
	if !errors.Is(err, ErrUnsupportedPlatform) {
		t.Fatalf("expected unsupported platform error, got %v", err)
	}
}

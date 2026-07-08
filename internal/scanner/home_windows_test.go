//go:build windows

package scanner

import (
	"errors"
	"testing"
)

func TestScanHomeReturnsUnsupportedPlatform(t *testing.T) {
	if candidates, err := ScanHome("C:\\Users\\alice", nil); !errors.Is(err, ErrUnsupportedPlatform) {
		t.Fatalf("expected unsupported platform error and no candidates, got candidates=%#v err=%v", candidates, err)
	}
}

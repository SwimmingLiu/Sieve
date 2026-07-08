//go:build !windows

package history

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAppendWritesJSONL(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sieve", "history.jsonl")
	entry := Entry{
		Time:     time.Date(2026, 7, 8, 1, 2, 3, 0, time.UTC),
		Actor:    "alice",
		Command:  "clean --apply",
		PlanHash: "abc123",
		Result:   "success",
		Path:     "/home/alice/.cache/pip",
	}

	if err := Append(path, entry); err != nil {
		t.Fatal(err)
	}
	if err := Append(path, entry); err != nil {
		t.Fatal(err)
	}

	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	var count int
	for scanner.Scan() {
		count++
		var got Entry
		if err := json.Unmarshal(scanner.Bytes(), &got); err != nil {
			t.Fatalf("history line must be JSON: %v", err)
		}
		if got.Actor != entry.Actor || got.Command != entry.Command || got.PlanHash != entry.PlanHash || got.Result != entry.Result || got.Path != entry.Path {
			t.Fatalf("unexpected entry: %#v", got)
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Fatalf("expected 2 JSONL entries, got %d", count)
	}
}

func TestAppendRejectsSymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	link := filepath.Join(dir, "history.jsonl")
	if err := os.WriteFile(target, []byte(""), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Skip(err)
	}
	if err := Append(link, Entry{Actor: "alice"}); err == nil {
		t.Fatalf("history append must reject symlink")
	}
}

func TestOpenHistoryFileUsesNoFollow(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	link := filepath.Join(dir, "history.jsonl")
	if err := os.WriteFile(target, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Skip(err)
	}

	file, err := openHistoryFile(link)
	if err == nil {
		file.Close()
		t.Fatalf("openHistoryFile must reject symlink targets")
	}
	data, readErr := os.ReadFile(target)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if string(data) != "original" {
		t.Fatalf("nofollow open changed symlink target: %q", data)
	}
}

func TestAppendRejectsGroupOrWorldWritableFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.jsonl")
	if err := os.WriteFile(path, []byte(""), 0666); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0666); err != nil {
		t.Skipf("chmod unavailable: %v", err)
	}

	err := Append(path, Entry{Actor: "alice"})
	if err == nil || !strings.Contains(err.Error(), "group/world writable") {
		t.Fatalf("Append must reject wide-permission files, got: %v", err)
	}
}

func TestAppendFillsTimestamp(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.jsonl")
	before := time.Now().UTC()
	if err := Append(path, Entry{Actor: "alice"}); err != nil {
		t.Fatal(err)
	}
	after := time.Now().UTC()

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var got Entry
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if got.Time.IsZero() || got.Time.Before(before) || got.Time.After(after) {
		t.Fatalf("timestamp was not auto-filled in range [%s, %s]: %s", before, after, got.Time)
	}

	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	if _, ok := raw["path"]; !ok {
		t.Fatalf("history entry must include path field even when empty: %s", data)
	}
}

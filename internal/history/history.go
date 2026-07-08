package history

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

type Entry struct {
	Time     time.Time `json:"time"`
	Actor    string    `json:"actor"`
	Command  string    `json:"command"`
	PlanHash string    `json:"plan_hash"`
	Result   string    `json:"result"`
	Path     string    `json:"path"`
}

func Append(path string, entry Entry) error {
	if path == "" {
		return fmt.Errorf("history path is empty")
	}
	cleanPath := filepath.Clean(path)
	if err := rejectSymlink(cleanPath); err != nil {
		return err
	}
	if err := ensureHistoryDir(filepath.Dir(cleanPath)); err != nil {
		return err
	}
	if err := validateExistingFile(cleanPath); err != nil {
		return err
	}

	file, err := os.OpenFile(cleanPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		return err
	}
	defer file.Close()

	if err := validateOpenFile(cleanPath, file); err != nil {
		return err
	}
	if err := file.Chmod(0600); err != nil {
		return err
	}

	if entry.Time.IsZero() {
		entry.Time = time.Now().UTC()
	}
	data, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	data = append(data, '\n')
	_, err = file.Write(data)
	return err
}

func ensureHistoryDir(dir string) error {
	cleanDir := filepath.Clean(dir)
	if err := os.MkdirAll(cleanDir, 0700); err != nil {
		return err
	}
	info, err := os.Lstat(cleanDir)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("history directory is symlink: %s", cleanDir)
	}
	if !info.IsDir() {
		return fmt.Errorf("history directory is not a directory: %s", cleanDir)
	}
	if groupOrWorldWritable(info.Mode()) {
		return fmt.Errorf("history directory is group/world writable: %s", cleanDir)
	}
	return os.Chmod(cleanDir, 0700)
}

func validateExistingFile(path string) error {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("history path is symlink: %s", path)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("history path is not a regular file: %s", path)
	}
	if groupOrWorldWritable(info.Mode()) {
		return fmt.Errorf("history file is group/world writable: %s", path)
	}
	return nil
}

func validateOpenFile(path string, file *os.File) error {
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("history path is not a regular file: %s", path)
	}
	if groupOrWorldWritable(info.Mode()) {
		return fmt.Errorf("history file is group/world writable: %s", path)
	}
	return nil
}

func rejectSymlink(path string) error {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("history path is symlink: %s", path)
	}
	return nil
}

func groupOrWorldWritable(mode os.FileMode) bool {
	return mode.Perm()&0022 != 0
}

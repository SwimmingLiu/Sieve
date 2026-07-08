//go:build !windows

package history

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

func Append(path string, entry Entry) error {
	if path == "" {
		return fmt.Errorf("history path is empty")
	}
	cleanPath := filepath.Clean(path)
	if err := ensureHistoryDir(filepath.Dir(cleanPath)); err != nil {
		return err
	}

	file, err := openHistoryFile(cleanPath)
	if err != nil {
		return err
	}
	defer file.Close()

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

func openHistoryFile(path string) (*os.File, error) {
	fd, err := syscall.Open(path, syscall.O_NOFOLLOW|syscall.O_CREAT|syscall.O_APPEND|syscall.O_WRONLY|syscall.O_CLOEXEC, 0600)
	if err != nil {
		return nil, fmt.Errorf("open history file without following symlinks: %w", err)
	}
	file := os.NewFile(uintptr(fd), path)
	if file == nil {
		syscall.Close(fd)
		return nil, fmt.Errorf("create history file handle: %s", path)
	}
	if err := validateOpenFile(path, file); err != nil {
		file.Close()
		return nil, err
	}
	return file, nil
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

func groupOrWorldWritable(mode os.FileMode) bool {
	return mode.Perm()&0022 != 0
}

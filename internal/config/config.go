//go:build !windows

// Package config loads Sieve configuration on Unix-like systems.
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"

	"github.com/pelletier/go-toml/v2"
	"github.com/swimmingliu/sieve/internal/model"
)

type Config struct {
	Policy  Policy       `toml:"policy"`
	Scan    Scan         `toml:"scan"`
	Modules Modules      `toml:"modules"`
	Rules   []model.Rule `toml:"rules"`
}

type Policy struct {
	DefaultAction   string   `toml:"default_action"`
	AutoClean       []string `toml:"auto_clean"`
	CrossUserClean  bool     `toml:"cross_user_clean"`
	PrivacyMode     string   `toml:"privacy_mode"`
	RootPrivacyMode string   `toml:"root_privacy_mode"`
	HistoryPrivacy  string   `toml:"history_privacy"`
}

type Scan struct {
	MaxDepth       int  `toml:"max_depth"`
	FollowSymlinks bool `toml:"follow_symlinks"`
	IncludeHidden  bool `toml:"include_hidden"`
}

type Modules struct {
	Python   bool `toml:"python"`
	Conda    bool `toml:"conda"`
	Research bool `toml:"research"`
	Docker   bool `toml:"docker"`
	System   bool `toml:"system"`
	Projects bool `toml:"projects"`
}

func Default() Config {
	return Config{
		Policy: Policy{
			DefaultAction:   "report",
			AutoClean:       []string{"safe-auto"},
			PrivacyMode:     "path",
			RootPrivacyMode: "owner-summary",
			HistoryPrivacy:  "redacted",
		},
		Scan: Scan{
			MaxDepth:      8,
			IncludeHidden: true,
		},
		Modules: Modules{
			Python:   true,
			Conda:    true,
			Research: true,
			Projects: true,
		},
	}
}

func LoadFile(path string, rootMode bool) (Config, error) {
	cfg := Default()
	if rootMode {
		if err := validateConfigFile(path, os.Geteuid()); err != nil {
			return Config{}, err
		}
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, err
	}
	if err := toml.Unmarshal(data, &cfg); err != nil {
		return Config{}, err
	}

	for i := range cfg.Rules {
		cfg.Rules[i].Source = path
	}
	return cfg, nil
}

func validateConfigFile(path string, expectedUID int) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("config must not be symlink: %s", path)
	}
	uid, err := fileOwnerUID(info)
	if err != nil {
		return err
	}
	if uid != expectedUID {
		return fmt.Errorf("config owner UID %d does not match expected UID %d: %s", uid, expectedUID, path)
	}
	if info.Mode().Perm()&0022 != 0 {
		return fmt.Errorf("config is group/world writable: %s", path)
	}
	if err := validateConfigDir(filepath.Dir(path), expectedUID); err != nil {
		return err
	}
	return nil
}

func validateConfigDir(path string, expectedUID int) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	uid, err := fileOwnerUID(info)
	if err != nil {
		return err
	}
	if uid != expectedUID {
		return fmt.Errorf("config directory owner UID %d does not match expected UID %d: %s", uid, expectedUID, path)
	}
	if unsafeWritableDir(info.Mode()) {
		return fmt.Errorf("config directory is group/world writable without sticky bit: %s", path)
	}
	return nil
}

func unsafeWritableDir(mode os.FileMode) bool {
	if mode.Perm()&0022 == 0 {
		return false
	}
	return mode.Perm()&0002 == 0 || mode&os.ModeSticky == 0
}

func fileOwnerUID(info os.FileInfo) (int, error) {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, fmt.Errorf("unsupported stat type for %s", info.Name())
	}
	return int(stat.Uid), nil
}

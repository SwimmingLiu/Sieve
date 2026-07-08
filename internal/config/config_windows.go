//go:build windows

// Package config is unsupported on Windows.
package config

import (
	"errors"

	"github.com/swimmingliu/sieve/internal/model"
)

var ErrUnsupportedPlatform = errors.New("config: unsupported platform windows")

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
	return Config{}, ErrUnsupportedPlatform
}

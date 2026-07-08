package config

import (
	"fmt"
	"os"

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
		if err := validateConfigFile(path); err != nil {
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

func validateConfigFile(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("config must not be symlink: %s", path)
	}
	if info.Mode().Perm()&0022 != 0 {
		return fmt.Errorf("config is group/world writable: %s", path)
	}
	return nil
}

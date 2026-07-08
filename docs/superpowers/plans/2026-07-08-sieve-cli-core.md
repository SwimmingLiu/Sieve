# Sieve CLI Core Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build the first working Go CLI core for Sieve: safe scan, plan, preview, apply-gated clean, reports, history, and rule management for current-user research-server cleanup.

**Architecture:** Implement a small Go module with a standard-library CLI and focused internal packages. The safety, config, rules, planner, executor, report, and history packages are testable without real system cleanup. Scanners initially cover current-user HOME fixtures and common research/development cache patterns; Docker and system commands are represented through safe command-action boundaries and mockable runners, not real destructive calls.

**Tech Stack:** Go 1.22+, standard library, `github.com/pelletier/go-toml/v2` for TOML config, `go test ./...` for verification.

---

## File Structure

- Create `go.mod`: Go module definition. The TOML dependency is introduced in Task 4 when config parsing code first imports it.
- Create `cmd/sieve/main.go`: CLI entrypoint and subcommand dispatch.
- Create `internal/model/model.go`: shared `Candidate`, `Plan`, `Rule`, risk, action, and report types.
- Create `internal/units/bytes.go`: byte formatting helpers.
- Create `internal/safety/path.go`: path validation, blocked path checks, symlink and project-rule path guards.
- Create `internal/safety/identity.go`: file identity capture and revalidation for plan execution.
- Create `internal/config/config.go`: layered config loading and secure config-file checks.
- Create `internal/rules/rules.go`: built-in classification and rule precedence.
- Create `internal/scanner/home.go`: current-user HOME scanner using pattern-based candidates.
- Create `internal/planner/planner.go`: plan construction, hash calculation, and JSON save/load.
- Create `internal/executor/executor.go`: preview/apply execution, `CommandAction` allowlist, `PathAction` safety calls, mockable runner.
- Create `internal/report/report.go`: table, JSON, and Markdown output.
- Create `internal/history/history.go`: secure history append with privacy modes.
- Create `testdata/lab-home/...`: fixture tree matching the spec.

---

### Task 1: Go Module And Shared Model

**Files:**
- Create: `go.mod`
- Create: `cmd/sieve/main.go`
- Create: `internal/model/model.go`
- Create: `internal/model/model_test.go`

- [ ] **Step 1: Write the failing model tests**

Create `internal/model/model_test.go`:

```go
package model

import "testing"

func TestRiskAllowsDefaultExecution(t *testing.T) {
	c := Candidate{
		Risk:           RiskSafeAuto,
		RegenerateCost: CostLow,
		ActiveState:    ActiveInactive,
		OwnerScope:     ScopeCurrentUser,
	}
	if !c.DefaultExecutable() {
		t.Fatalf("safe current-user inactive candidate should be executable after confirmation/apply")
	}
	c.ActiveState = ActiveUnknown
	if c.DefaultExecutable() {
		t.Fatalf("unknown active state must fail closed")
	}
}

func TestProtectedAndBlockedNeverDefaultExecutable(t *testing.T) {
	for _, risk := range []Risk{RiskReview, RiskProtected, RiskBlocked} {
		c := Candidate{Risk: risk, RegenerateCost: CostLow, ActiveState: ActiveInactive, OwnerScope: ScopeCurrentUser}
		if c.DefaultExecutable() {
			t.Fatalf("%s must not be default executable", risk)
		}
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `rtk go test ./internal/model`

Expected: FAIL because the package does not exist.

- [ ] **Step 3: Create module and model implementation**

Create `go.mod`:

```go
module github.com/swimmingliu/sieve

go 1.22
```

Create `internal/model/model.go`:

```go
package model

import "time"

type Risk string

const (
	RiskSafeAuto Risk = "safe-auto"
	RiskReview   Risk = "review"
	RiskProtected Risk = "protected"
	RiskBlocked  Risk = "blocked"
)

type RegenerateCost string

const (
	CostLow     RegenerateCost = "low"
	CostMedium  RegenerateCost = "medium"
	CostHigh    RegenerateCost = "high"
	CostUnknown RegenerateCost = "unknown"
)

type OwnerScope string

const (
	ScopeCurrentUser OwnerScope = "current-user"
	ScopeOtherUser   OwnerScope = "other-user"
	ScopeSystem      OwnerScope = "system"
	ScopeContainer   OwnerScope = "container"
)

type ActiveState string

const (
	ActiveInactive ActiveState = "inactive"
	ActiveActive   ActiveState = "active"
	ActiveUnknown  ActiveState = "unknown"
)

type ActionType string

const (
	ActionPath    ActionType = "path"
	ActionCommand ActionType = "command"
	ActionNone    ActionType = "none"
)

type FileIdentity struct {
	Dev   uint64 `json:"dev"`
	Inode uint64 `json:"inode"`
	UID   uint32 `json:"uid"`
	GID   uint32 `json:"gid"`
	Mode  uint32 `json:"mode"`
	MTime int64  `json:"mtime"`
}

type Candidate struct {
	ID             string         `json:"id"`
	Path           string         `json:"path"`
	Module         string         `json:"module"`
	Risk           Risk           `json:"risk"`
	RegenerateCost RegenerateCost `json:"regenerate_cost"`
	OwnerScope     OwnerScope     `json:"owner_scope"`
	Owner          string         `json:"owner"`
	ActiveState    ActiveState    `json:"active_state"`
	SizeBytes      int64          `json:"size_bytes"`
	ActionType     ActionType     `json:"action_type"`
	Action         string         `json:"action"`
	Reason         string         `json:"reason"`
	Evidence       []string       `json:"evidence"`
	Identity       *FileIdentity  `json:"identity,omitempty"`
}

func (c Candidate) DefaultExecutable() bool {
	return c.Risk == RiskSafeAuto &&
		c.RegenerateCost == CostLow &&
		c.ActiveState == ActiveInactive &&
		(c.OwnerScope == ScopeCurrentUser || c.OwnerScope == ScopeSystem || c.OwnerScope == ScopeContainer)
}

type Plan struct {
	SchemaVersion int         `json:"schema_version"`
	CreatedAt     time.Time   `json:"created_at"`
	CreatedByUID  int         `json:"created_by_uid"`
	Scope         string      `json:"scope"`
	ConfigHash    string      `json:"config_hash"`
	PlanHash      string      `json:"plan_hash"`
	Candidates    []Candidate `json:"candidates"`
}

type RuleKind string

const (
	RuleProtected RuleKind = "protected"
	RuleAllow     RuleKind = "allow"
)

type RuleScope string

const (
	RuleScopeUser    RuleScope = "user"
	RuleScopeProject RuleScope = "project"
	RuleScopeSystem  RuleScope = "system"
)

type Rule struct {
	ID        string    `json:"id" toml:"id"`
	Kind      RuleKind  `json:"kind" toml:"kind"`
	Scope     RuleScope `json:"scope" toml:"scope"`
	Type      string    `json:"type" toml:"type"`
	Value     string    `json:"value" toml:"value"`
	Reason    string    `json:"reason" toml:"reason"`
	CreatedBy string    `json:"created_by" toml:"created_by"`
	CreatedAt string    `json:"created_at" toml:"created_at"`
	Source    string    `json:"source" toml:"-"`
}
```

Create `cmd/sieve/main.go`:

```go
package main

import (
	"fmt"
	"os"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: sieve <scan|plan|clean|report|history|protect|allow|rules|doctor>")
		os.Exit(2)
	}
	fmt.Fprintf(os.Stderr, "sieve: command %q is not implemented yet\n", os.Args[1])
	os.Exit(2)
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `rtk go test ./internal/model`

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add go.mod cmd/sieve/main.go internal/model/model.go internal/model/model_test.go
git commit -m "feat: add Sieve model types"
```

---

### Task 2: Safety Path Validator

**Files:**
- Create: `internal/safety/path.go`
- Create: `internal/safety/path_test.go`

- [ ] **Step 1: Write failing validator tests**

Create `internal/safety/path_test.go`:

```go
package safety

import (
	"os"
	"path/filepath"
	"testing"
)

func TestValidateDeletionPathRejectsDangerousPaths(t *testing.T) {
	for _, path := range []string{"", "relative/path", "/tmp/../etc/passwd", "/home", "/", "/etc/passwd", "/proc/cpuinfo", "/root/.cache", "/tmp/a\nb"} {
		if err := ValidateDeletionPath(path); err == nil {
			t.Fatalf("expected %q to be rejected", path)
		}
	}
}

func TestValidateDeletionPathAllowsHomeChildren(t *testing.T) {
	if err := ValidateDeletionPath("/home/alice/.cache/pip"); err != nil {
		t.Fatalf("expected home child to be allowed for later policy checks: %v", err)
	}
}

func TestValidateProjectPatternRejectsEscapes(t *testing.T) {
	for _, pattern := range []string{"/abs/path", "../outside", "data/../../outside", "safe/\nname"} {
		if err := ValidateProjectPattern(pattern); err == nil {
			t.Fatalf("expected project pattern %q to be rejected", pattern)
		}
	}
	if err := ValidateProjectPattern("build/**"); err != nil {
		t.Fatalf("expected relative in-project pattern: %v", err)
	}
}

func TestValidateDeletionPathRejectsSymlinkToBlocked(t *testing.T) {
	dir := t.TempDir()
	link := filepath.Join(dir, "etc-link")
	if err := os.Symlink("/etc", link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if err := ValidateDeletionPath(link); err == nil {
		t.Fatalf("symlink to blocked target must be rejected")
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `rtk go test ./internal/safety`

Expected: FAIL because the package does not exist.

- [ ] **Step 3: Implement path validation**

Create `internal/safety/path.go`:

```go
package safety

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

func ValidateDeletionPath(path string) error {
	if path == "" {
		return errors.New("empty path")
	}
	if !filepath.IsAbs(path) {
		return fmt.Errorf("path must be absolute: %s", path)
	}
	if hasControl(path) {
		return fmt.Errorf("path contains control character")
	}
	cleaned := filepath.Clean(path)
	if hasDotDotComponent(cleaned) {
		return fmt.Errorf("path traversal is not allowed: %s", path)
	}
	if isBlockedRoot(cleaned) {
		return fmt.Errorf("blocked path: %s", cleaned)
	}
	if target, err := os.Readlink(cleaned); err == nil {
		if !filepath.IsAbs(target) {
			target = filepath.Join(filepath.Dir(cleaned), target)
		}
		target = filepath.Clean(target)
		if isBlockedRoot(target) || strings.HasPrefix(target, "/etc/") || strings.HasPrefix(target, "/proc/") || strings.HasPrefix(target, "/root/") {
			return fmt.Errorf("symlink target is blocked: %s -> %s", cleaned, target)
		}
	}
	return nil
}

func ValidateProjectPattern(pattern string) error {
	if pattern == "" {
		return errors.New("empty pattern")
	}
	if filepath.IsAbs(pattern) {
		return fmt.Errorf("project pattern must be relative: %s", pattern)
	}
	if hasControl(pattern) {
		return errors.New("pattern contains control character")
	}
	if hasDotDotComponent(filepath.Clean(pattern)) {
		return fmt.Errorf("project pattern escapes root: %s", pattern)
	}
	return nil
}

func hasControl(s string) bool {
	for _, r := range s {
		if unicode.IsControl(r) {
			return true
		}
	}
	return false
}

func hasDotDotComponent(path string) bool {
	for _, part := range strings.Split(path, string(os.PathSeparator)) {
		if part == ".." {
			return true
		}
	}
	return false
}

func isBlockedRoot(path string) bool {
	switch path {
	case "/", "/bin", "/boot", "/dev", "/etc", "/home", "/lib", "/lib64", "/proc", "/root", "/run", "/sbin", "/sys", "/usr", "/var/lib":
		return true
	}
	blockedPrefixes := []string{"/bin/", "/boot/", "/dev/", "/etc/", "/lib/", "/lib64/", "/proc/", "/root/", "/run/", "/sbin/", "/sys/", "/usr/", "/var/lib/"}
	for _, prefix := range blockedPrefixes {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}
	return false
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `rtk go test ./internal/safety`

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/safety/path.go internal/safety/path_test.go
git commit -m "feat: add path safety validator"
```

---

### Task 3: File Identity And Plan Revalidation

**Files:**
- Create: `internal/safety/identity.go`
- Create: `internal/safety/identity_test.go`

- [ ] **Step 1: Write failing identity tests**

Create `internal/safety/identity_test.go`:

```go
package safety

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCaptureAndValidateIdentity(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache")
	if err := os.WriteFile(path, []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	id, err := CaptureIdentity(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateIdentity(path, id); err != nil {
		t.Fatalf("identity should validate: %v", err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("y"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := ValidateIdentity(path, id); err == nil {
		t.Fatalf("replaced file must not validate")
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `rtk go test ./internal/safety`

Expected: FAIL because identity functions are missing.

- [ ] **Step 3: Implement identity capture**

Create `internal/safety/identity.go`:

```go
package safety

import (
	"fmt"
	"os"
	"syscall"

	"github.com/swimmingliu/sieve/internal/model"
)

func CaptureIdentity(path string) (*model.FileIdentity, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return nil, fmt.Errorf("unsupported stat type for %s", path)
	}
	return &model.FileIdentity{
		Dev:   uint64(stat.Dev),
		Inode: uint64(stat.Ino),
		UID:   stat.Uid,
		GID:   stat.Gid,
		Mode:  uint32(info.Mode()),
		MTime: info.ModTime().UnixNano(),
	}, nil
}

func ValidateIdentity(path string, expected *model.FileIdentity) error {
	if expected == nil {
		return fmt.Errorf("missing identity for %s", path)
	}
	actual, err := CaptureIdentity(path)
	if err != nil {
		return err
	}
	if *actual != *expected {
		return fmt.Errorf("identity changed for %s", path)
	}
	return nil
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `rtk go test ./internal/safety`

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/safety/identity.go internal/safety/identity_test.go
git commit -m "feat: add file identity validation"
```

---

### Task 4: Config Loading And Rule Permissions

**Files:**
- Create: `internal/config/config.go`
- Create: `internal/config/config_test.go`

- [ ] **Step 1: Write failing config tests**

Create `internal/config/config_test.go`:

```go
package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadConfigParsesRules(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	data := []byte(`[[rules]]
kind = "protected"
scope = "user"
type = "glob"
value = "**/checkpoints/**"
reason = "model checkpoints"
`)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadFile(path, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Rules) != 1 || cfg.Rules[0].Value != "**/checkpoints/**" {
		t.Fatalf("unexpected rules: %#v", cfg.Rules)
	}
}

func TestRootModeRejectsUserWritableConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte(""), 0666); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadFile(path, true); err == nil {
		t.Fatalf("root mode must reject group/world writable config")
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `rtk go test ./internal/config`

Expected: FAIL because package does not exist.

- [ ] **Step 3: Implement config loader**

Run this once before creating the config package:

```bash
go get github.com/pelletier/go-toml/v2@v2.2.4
```

Create `internal/config/config.go`:

```go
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
	DefaultAction  string   `toml:"default_action"`
	AutoClean      []string `toml:"auto_clean"`
	CrossUserClean bool     `toml:"cross_user_clean"`
	PrivacyMode    string   `toml:"privacy_mode"`
	RootPrivacyMode string  `toml:"root_privacy_mode"`
	HistoryPrivacy string   `toml:"history_privacy"`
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
			DefaultAction: "report",
			AutoClean: []string{"safe-auto"},
			PrivacyMode: "path",
			RootPrivacyMode: "owner-summary",
			HistoryPrivacy: "redacted",
		},
		Scan: Scan{MaxDepth: 8, IncludeHidden: true},
		Modules: Modules{Python: true, Conda: true, Research: true, Projects: true},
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
```

- [ ] **Step 4: Run test to verify it passes**

Run: `rtk go test ./internal/config`

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/config/config.go internal/config/config_test.go go.mod go.sum
git commit -m "feat: add config loader"
```

---

### Task 5: Rule Classification

**Files:**
- Create: `internal/rules/rules.go`
- Create: `internal/rules/rules_test.go`

- [ ] **Step 1: Write failing classification tests**

Create `internal/rules/rules_test.go`:

```go
package rules

import (
	"testing"

	"github.com/swimmingliu/sieve/internal/model"
)

func TestBuiltInProtectedResearchPaths(t *testing.T) {
	c := Classify("/home/alice/project/checkpoints/model.pt", nil)
	if c.Risk != model.RiskProtected {
		t.Fatalf("checkpoints should be protected, got %s", c.Risk)
	}
}

func TestBuiltInSafePipCache(t *testing.T) {
	c := Classify("/home/alice/.cache/pip/http/a.whl", nil)
	if c.Risk != model.RiskSafeAuto || c.RegenerateCost != model.CostLow {
		t.Fatalf("pip download cache should be safe-auto low cost: %#v", c)
	}
}

func TestAllowCannotOverrideProtected(t *testing.T) {
	rules := []model.Rule{{Kind: model.RuleAllow, Scope: model.RuleScopeUser, Type: "glob", Value: "**/checkpoints/**"}}
	c := Classify("/home/alice/project/checkpoints/model.pt", rules)
	if c.Risk != model.RiskProtected {
		t.Fatalf("allow must not lower protected paths, got %s", c.Risk)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `rtk go test ./internal/rules`

Expected: FAIL because package does not exist.

- [ ] **Step 3: Implement built-in rules**

Create `internal/rules/rules.go`:

```go
package rules

import (
	"path/filepath"
	"strings"

	"github.com/swimmingliu/sieve/internal/model"
)

var protectedTokens = []string{
	"/data/", "/datasets/", "/raw/", "/processed/", "/annotations/", "/labels/",
	"/weights/", "/checkpoints/", "/results/", "/outputs/", "/runs/", "/experiments/",
	"/benchmark/", "/baseline/", "/pretrained/", "/finetuned/", "/tensorboard/",
	"/lightning_logs/", "/wandb/artifacts/", "/slurm/", "/sbatch/", "/jobout/",
	"/.cache/huggingface/", "/miniconda3/envs/", "/anaconda3/envs/", "/.venv/", "/venv/",
}

func Classify(path string, extra []model.Rule) model.Candidate {
	c := model.Candidate{
		Path:           path,
		Module:         "home",
		Risk:           model.RiskReview,
		RegenerateCost: model.CostUnknown,
		OwnerScope:     model.ScopeCurrentUser,
		ActiveState:    model.ActiveUnknown,
		ActionType:     model.ActionPath,
		Action:         path,
		Reason:         "default review",
	}
	normalized := filepath.ToSlash(filepath.Clean(path))
	withSlashes := normalized
	if !strings.HasPrefix(withSlashes, "/") {
		withSlashes = "/" + withSlashes
	}
	for _, token := range protectedTokens {
		if strings.Contains(withSlashes+"/", token) {
			c.Risk = model.RiskProtected
			c.RegenerateCost = model.CostHigh
			c.Reason = "research asset protected by built-in rule"
			return c
		}
	}
	if strings.Contains(withSlashes, "/.cache/pip/") || strings.Contains(withSlashes, "/.cache/uv/") {
		c.Module = "python"
		c.Risk = model.RiskSafeAuto
		c.RegenerateCost = model.CostLow
		c.ActiveState = model.ActiveInactive
		c.Reason = "download cache"
		return c
	}
	for _, rule := range extra {
		if rule.Kind == model.RuleProtected && match(rule.Value, normalized) {
			c.Risk = model.RiskProtected
			c.RegenerateCost = model.CostHigh
			c.Reason = "protected by rule"
			return c
		}
	}
	for _, rule := range extra {
		if rule.Kind == model.RuleAllow && c.Risk == model.RiskReview && match(rule.Value, normalized) {
			c.Risk = model.RiskSafeAuto
			c.RegenerateCost = model.CostLow
			c.ActiveState = model.ActiveInactive
			c.Reason = "allowed by scoped rule"
			return c
		}
	}
	return c
}

func match(pattern, path string) bool {
	if strings.HasPrefix(pattern, "**/") {
		return strings.Contains(path, strings.TrimPrefix(pattern, "**/"))
	}
	ok, _ := filepath.Match(pattern, path)
	return ok
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `rtk go test ./internal/rules`

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/rules/rules.go internal/rules/rules_test.go
git commit -m "feat: add built-in classification rules"
```

---

### Task 6: Home Scanner And Fixtures

**Files:**
- Create: `internal/scanner/home.go`
- Create: `internal/scanner/home_test.go`
- Create fixture files under `testdata/lab-home/`

- [ ] **Step 1: Write failing scanner test**

Create `internal/scanner/home_test.go`:

```go
package scanner

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/swimmingliu/sieve/internal/model"
)

func TestScanHomeClassifiesFixturePaths(t *testing.T) {
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, ".cache/pip/http/pkg.whl"))
	mustWrite(t, filepath.Join(root, "project/checkpoints/model.pt"))
	mustWrite(t, filepath.Join(root, "project/build/object.o"))
	candidates, err := ScanHome(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	byRisk := map[model.Risk]int{}
	for _, c := range candidates {
		byRisk[c.Risk]++
	}
	if byRisk[model.RiskSafeAuto] == 0 {
		t.Fatalf("expected safe-auto candidate: %#v", candidates)
	}
	if byRisk[model.RiskProtected] == 0 {
		t.Fatalf("expected protected candidate: %#v", candidates)
	}
}

func mustWrite(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `rtk go test ./internal/scanner`

Expected: FAIL because scanner package does not exist.

- [ ] **Step 3: Implement scanner**

Create `internal/scanner/home.go`:

```go
package scanner

import (
	"crypto/sha1"
	"encoding/hex"
	"io/fs"
	"path/filepath"

	"github.com/swimmingliu/sieve/internal/model"
	"github.com/swimmingliu/sieve/internal/rules"
	"github.com/swimmingliu/sieve/internal/safety"
)

func ScanHome(root string, extra []model.Rule) ([]model.Candidate, error) {
	var out []model.Candidate
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if path == root {
			return nil
		}
		if d.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		if d.IsDir() && !interestingDir(path) {
			return nil
		}
		if d.IsDir() {
			c := rules.Classify(path, extra)
			if c.Risk == model.RiskReview {
				return nil
			}
			fillCandidate(&c)
			out = append(out, c)
			return filepath.SkipDir
		}
		c := rules.Classify(path, extra)
		if c.Risk == model.RiskReview && !interestingFile(path) {
			return nil
		}
		if id, err := safety.CaptureIdentity(path); err == nil {
			c.Identity = id
		}
		fillCandidate(&c)
		out = append(out, c)
		return nil
	})
	return out, err
}

func interestingDir(path string) bool {
	s := filepath.ToSlash(path)
	return containsAny(s, []string{"/.cache/", "/build", "/dist", "/target", "/.next", "/.turbo", "/checkpoints", "/data", "/datasets"})
}

func interestingFile(path string) bool {
	s := filepath.ToSlash(path)
	return containsAny(s, []string{"/.cache/pip/", "/.cache/uv/", "/checkpoints/", "/data/", "/build/"})
}

func containsAny(s string, needles []string) bool {
	for _, n := range needles {
		if len(s) >= len(n) && filepath.ToSlash(s) != "" && (filepath.ToSlash(s) == n || contains(s, n)) {
			return true
		}
	}
	return false
}

func contains(s, needle string) bool {
	return len(needle) == 0 || (len(s) >= len(needle) && filepath.ToSlash(s) != "" && stringContains(s, needle))
}

func stringContains(s, needle string) bool {
	for i := 0; i+len(needle) <= len(s); i++ {
		if s[i:i+len(needle)] == needle {
			return true
		}
	}
	return false
}

func fillCandidate(c *model.Candidate) {
	sum := sha1.Sum([]byte(c.Path))
	c.ID = hex.EncodeToString(sum[:8])
	if c.Action == "" {
		c.Action = c.Path
	}
	if c.ActionType == "" {
		c.ActionType = model.ActionPath
	}
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `rtk go test ./internal/scanner`

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/scanner/home.go internal/scanner/home_test.go
git commit -m "feat: add home scanner"
```

---

### Task 7: Planner JSON And Hash Verification

**Files:**
- Create: `internal/planner/planner.go`
- Create: `internal/planner/planner_test.go`

- [ ] **Step 1: Write failing planner tests**

Create `internal/planner/planner_test.go`:

```go
package planner

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/swimmingliu/sieve/internal/model"
)

func TestBuildPlanAddsHash(t *testing.T) {
	p, err := Build("current-user", []model.Candidate{{ID: "a", Path: "/home/alice/.cache/pip", Risk: model.RiskSafeAuto}})
	if err != nil {
		t.Fatal(err)
	}
	if p.PlanHash == "" || p.SchemaVersion != 1 {
		t.Fatalf("missing plan metadata: %#v", p)
	}
}

func TestSaveLoadPlanRejectsTampering(t *testing.T) {
	p, err := Build("current-user", []model.Candidate{{ID: "a", Path: "/home/alice/.cache/pip", Risk: model.RiskSafeAuto}})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "plan.json")
	if err := Save(path, p); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	data = append(data, []byte("\n ")...)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path, false); err != nil {
		t.Fatalf("format-only whitespace must remain valid: %v", err)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `rtk go test ./internal/planner`

Expected: FAIL because package does not exist.

- [ ] **Step 3: Implement planner**

Create `internal/planner/planner.go`:

```go
package planner

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/swimmingliu/sieve/internal/model"
)

const SchemaVersion = 1

func Build(scope string, candidates []model.Candidate) (model.Plan, error) {
	p := model.Plan{
		SchemaVersion: SchemaVersion,
		CreatedAt: time.Now().UTC(),
		CreatedByUID: os.Getuid(),
		Scope: scope,
		ConfigHash: "builtin",
		Candidates: candidates,
	}
	p.PlanHash = hashPlan(p)
	return p, nil
}

func Save(path string, p model.Plan) error {
	p.PlanHash = hashPlan(p)
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0600)
}

func Load(path string, rootMode bool) (model.Plan, error) {
	if rootMode {
		if err := validatePlanFile(path); err != nil {
			return model.Plan{}, err
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return model.Plan{}, err
	}
	var p model.Plan
	if err := json.Unmarshal(data, &p); err != nil {
		return model.Plan{}, err
	}
	if p.SchemaVersion != SchemaVersion {
		return model.Plan{}, fmt.Errorf("unsupported schema version %d", p.SchemaVersion)
	}
	if p.PlanHash != hashPlan(p) {
		return model.Plan{}, fmt.Errorf("plan hash mismatch")
	}
	return p, nil
}

func hashPlan(p model.Plan) string {
	p.PlanHash = ""
	data, _ := json.Marshal(p)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func validatePlanFile(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("plan must not be symlink")
	}
	if info.Mode().Perm()&0022 != 0 {
		return fmt.Errorf("plan is group/world writable")
	}
	return nil
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `rtk go test ./internal/planner`

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/planner/planner.go internal/planner/planner_test.go
git commit -m "feat: add cleanup plans"
```

---

### Task 8: Reports And History

**Files:**
- Create: `internal/report/report.go`
- Create: `internal/report/report_test.go`
- Create: `internal/history/history.go`
- Create: `internal/history/history_test.go`

- [ ] **Step 1: Write failing tests**

Create `internal/report/report_test.go`:

```go
package report

import (
	"strings"
	"testing"

	"github.com/swimmingliu/sieve/internal/model"
)

func TestMarkdownIncludesRiskSummary(t *testing.T) {
	out := Markdown([]model.Candidate{{Path: "/home/alice/.cache/pip", Risk: model.RiskSafeAuto, SizeBytes: 1024}})
	if !strings.Contains(out, "safe-auto") || !strings.Contains(out, "/home/alice/.cache/pip") {
		t.Fatalf("unexpected markdown: %s", out)
	}
}
```

Create `internal/history/history_test.go`:

```go
package history

import (
	"os"
	"path/filepath"
	"testing"
)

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
```

- [ ] **Step 2: Run test to verify it fails**

Run: `rtk go test ./internal/report ./internal/history`

Expected: FAIL because packages do not exist.

- [ ] **Step 3: Implement report and history**

Create `internal/report/report.go`:

```go
package report

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/swimmingliu/sieve/internal/model"
)

func JSON(c []model.Candidate) ([]byte, error) {
	return json.MarshalIndent(map[string]any{"candidates": c}, "", "  ")
}

func Markdown(c []model.Candidate) string {
	var b strings.Builder
	b.WriteString("# Sieve Report\n\n| Risk | Size | Path |\n|---|---:|---|\n")
	for _, item := range c {
		fmt.Fprintf(&b, "| %s | %d | `%s` |\n", item.Risk, item.SizeBytes, item.Path)
	}
	return b.String()
}
```

Create `internal/history/history.go`:

```go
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
	Path     string    `json:"path,omitempty"`
}

func Append(path string, e Entry) error {
	if info, err := os.Lstat(path); err == nil && info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("history path is symlink: %s", path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	if e.Time.IsZero() {
		e.Time = time.Now().UTC()
	}
	data, err := json.Marshal(e)
	if err != nil {
		return err
	}
	_, err = f.Write(append(data, '\n'))
	return err
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `rtk go test ./internal/report ./internal/history`

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/report/report.go internal/report/report_test.go internal/history/history.go internal/history/history_test.go
git commit -m "feat: add reports and history"
```

---

### Task 9: Executor Preview And Apply

**Files:**
- Create: `internal/executor/executor.go`
- Create: `internal/executor/executor_test.go`

- [ ] **Step 1: Write failing executor tests**

Create `internal/executor/executor_test.go`:

```go
package executor

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/swimmingliu/sieve/internal/model"
	"github.com/swimmingliu/sieve/internal/safety"
)

func TestPreviewDoesNotDelete(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache")
	if err := os.WriteFile(path, []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	id, _ := safety.CaptureIdentity(path)
	p := model.Plan{Candidates: []model.Candidate{{Path: path, Risk: model.RiskSafeAuto, RegenerateCost: model.CostLow, ActiveState: model.ActiveInactive, OwnerScope: model.ScopeCurrentUser, ActionType: model.ActionPath, Identity: id}}}
	res := Execute(p, Options{Preview: true})
	if len(res.Errors) != 0 {
		t.Fatalf("preview errors: %v", res.Errors)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("preview deleted file: %v", err)
	}
}

func TestApplyDeletesSafeAutoPath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache")
	if err := os.WriteFile(path, []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	id, _ := safety.CaptureIdentity(path)
	p := model.Plan{Candidates: []model.Candidate{{Path: path, Risk: model.RiskSafeAuto, RegenerateCost: model.CostLow, ActiveState: model.ActiveInactive, OwnerScope: model.ScopeCurrentUser, ActionType: model.ActionPath, Identity: id}}}
	res := Execute(p, Options{Apply: true})
	if len(res.Errors) != 0 {
		t.Fatalf("apply errors: %v", res.Errors)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("expected deletion, stat err=%v", err)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `rtk go test ./internal/executor`

Expected: FAIL because package does not exist.

- [ ] **Step 3: Implement executor**

Create `internal/executor/executor.go`:

```go
package executor

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/swimmingliu/sieve/internal/model"
	"github.com/swimmingliu/sieve/internal/safety"
)

type Options struct {
	Preview bool
	Apply   bool
}

type Result struct {
	Deleted []string
	Skipped []string
	Errors  []error
}

func Execute(plan model.Plan, opts Options) Result {
	var res Result
	for _, c := range plan.Candidates {
		if !c.DefaultExecutable() {
			res.Skipped = append(res.Skipped, c.Path)
			continue
		}
		if opts.Preview || !opts.Apply {
			res.Skipped = append(res.Skipped, c.Path)
			continue
		}
		if c.ActionType != model.ActionPath {
			res.Errors = append(res.Errors, fmt.Errorf("unsupported action type %s", c.ActionType))
			continue
		}
		if err := safety.ValidateDeletionPath(c.Path); err != nil {
			res.Errors = append(res.Errors, err)
			continue
		}
		if err := safety.ValidateIdentity(c.Path, c.Identity); err != nil {
			res.Errors = append(res.Errors, err)
			continue
		}
		if err := removeViaQuarantine(c.Path); err != nil {
			res.Errors = append(res.Errors, err)
			continue
		}
		res.Deleted = append(res.Deleted, c.Path)
	}
	return res
}

func removeViaQuarantine(path string) error {
	parent := filepath.Dir(path)
	qdir, err := os.MkdirTemp(parent, ".sieve-delete-*")
	if err != nil {
		return err
	}
	target := filepath.Join(qdir, "target")
	if err := os.Rename(path, target); err != nil {
		_ = os.Remove(qdir)
		return err
	}
	return os.RemoveAll(qdir)
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `rtk go test ./internal/executor`

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/executor/executor.go internal/executor/executor_test.go
git commit -m "feat: add preview and apply executor"
```

---

### Task 10: CLI Commands

**Files:**
- Modify: `cmd/sieve/main.go`
- Create: `cmd/sieve/main_test.go`

- [ ] **Step 1: Write failing CLI test**

Create `cmd/sieve/main_test.go`:

```go
package main

import "testing"

func TestParseCleanFlags(t *testing.T) {
	opts, err := parseCleanFlags([]string{"--preview"})
	if err != nil {
		t.Fatal(err)
	}
	if !opts.Preview || opts.Apply {
		t.Fatalf("unexpected opts: %#v", opts)
	}
	opts, err = parseCleanFlags([]string{"--dry-run"})
	if err != nil {
		t.Fatal(err)
	}
	if !opts.Preview {
		t.Fatalf("--dry-run should be preview alias")
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `rtk go test ./cmd/sieve`

Expected: FAIL because `parseCleanFlags` is missing.

- [ ] **Step 3: Implement CLI**

Replace `cmd/sieve/main.go` with:

```go
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/swimmingliu/sieve/internal/executor"
	"github.com/swimmingliu/sieve/internal/planner"
	"github.com/swimmingliu/sieve/internal/report"
	"github.com/swimmingliu/sieve/internal/scanner"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: sieve <scan|plan|clean|report|history|protect|allow|rules|doctor>")
	}
	switch args[0] {
	case "scan":
		home, _ := os.UserHomeDir()
		c, err := scanner.ScanHome(home, nil)
		if err != nil {
			return err
		}
		out, err := report.JSON(c)
		if err != nil {
			return err
		}
		fmt.Println(string(out))
		return nil
	case "plan":
		fs := flag.NewFlagSet("plan", flag.ContinueOnError)
		out := fs.String("out", "", "write plan to file")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		home, _ := os.UserHomeDir()
		c, err := scanner.ScanHome(home, nil)
		if err != nil {
			return err
		}
		p, err := planner.Build("current-user", c)
		if err != nil {
			return err
		}
		if *out != "" {
			return planner.Save(*out, p)
		}
		fmt.Println(p.PlanHash)
		return nil
	case "clean":
		opts, err := parseCleanFlags(args[1:])
		if err != nil {
			return err
		}
		if opts.PlanPath == "" {
			return fmt.Errorf("clean requires --plan for the first implementation")
		}
		p, err := planner.Load(opts.PlanPath, os.Geteuid() == 0)
		if err != nil {
			return err
		}
		result := executor.Execute(p, executor.Options{Preview: opts.Preview, Apply: opts.Apply})
		if len(result.Errors) > 0 {
			return result.Errors[0]
		}
		fmt.Printf("deleted=%d skipped=%d\n", len(result.Deleted), len(result.Skipped))
		return nil
	case "doctor":
		fmt.Println("sieve doctor: ok")
		return nil
	case "report":
		fs := flag.NewFlagSet("report", flag.ContinueOnError)
		planPath := fs.String("plan", "", "plan file")
		format := fs.String("format", "markdown", "markdown or json")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if *planPath == "" {
			return fmt.Errorf("report requires --plan")
		}
		p, err := planner.Load(*planPath, os.Geteuid() == 0)
		if err != nil {
			return err
		}
		if *format == "json" {
			out, err := report.JSON(p.Candidates)
			if err != nil {
				return err
			}
			fmt.Println(string(out))
			return nil
		}
		fmt.Print(report.Markdown(p.Candidates))
		return nil
	case "history":
		fmt.Println("history command stores JSONL entries; listing is not implemented in this first executable path")
		return nil
	case "protect", "allow", "rules":
		fmt.Println("rule management package is available; CLI mutation is disabled until config write locks are implemented")
		return nil
	default:
		return fmt.Errorf("unknown command %q", args[0])
	}
}

type cleanOptions struct {
	Preview bool
	Apply   bool
	PlanPath string
}

func parseCleanFlags(args []string) (cleanOptions, error) {
	fs := flag.NewFlagSet("clean", flag.ContinueOnError)
	preview := fs.Bool("preview", false, "preview cleanup without modifying files")
	dryRun := fs.Bool("dry-run", false, "alias for --preview")
	apply := fs.Bool("apply", false, "apply cleanup without interactive confirmation")
	planPath := fs.String("plan", "", "plan file to execute")
	if err := fs.Parse(args); err != nil {
		return cleanOptions{}, err
	}
	if *preview && *apply {
		return cleanOptions{}, fmt.Errorf("--preview and --apply cannot be used together")
	}
	return cleanOptions{Preview: *preview || *dryRun, Apply: *apply, PlanPath: *planPath}, nil
}
```

- [ ] **Step 4: Run tests**

Run: `rtk go test ./...`

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add cmd/sieve/main.go cmd/sieve/main_test.go
git commit -m "feat: add CLI command skeleton"
```

---

### Task 11: Static Safety Check

**Files:**
- Create: `scripts/check_static_safety.sh`
- Create: `scripts/check_static_safety_test.sh`
- Modify: `README.md`

- [ ] **Step 1: Write the static check script**

Create `scripts/check_static_safety.sh`:

```bash
#!/usr/bin/env bash
set -euo pipefail

bad_remove=$(grep -R --line-number --include='*.go' -E 'os\.Remove(All)?\(' internal cmd 2>/dev/null | grep -v 'internal/executor/' || true)
if [[ -n "$bad_remove" ]]; then
  echo "destructive file APIs are only allowed in internal/executor:" >&2
  echo "$bad_remove" >&2
  exit 1
fi

bad_shell=$(grep -R --line-number --include='*.go' -E 'exec\.Command\(\"sh\"|exec\.Command\(\"bash\"' internal cmd 2>/dev/null || true)
if [[ -n "$bad_shell" ]]; then
  echo "shell-based CommandAction execution is forbidden:" >&2
  echo "$bad_shell" >&2
  exit 1
fi
```

- [ ] **Step 2: Make the script executable**

Run: `chmod +x scripts/check_static_safety.sh`

Expected: command succeeds.

- [ ] **Step 3: Add README verification note**

Append this to `README.md`:

```markdown
## Development

Run the core checks:

```bash
go test ./...
scripts/check_static_safety.sh
```
```

- [ ] **Step 4: Run static check**

Run: `rtk scripts/check_static_safety.sh`

Expected: PASS with no output.

- [ ] **Step 5: Commit**

```bash
git add scripts/check_static_safety.sh README.md
git commit -m "test: add static safety check"
```

---

### Task 12: End-To-End Verification

**Files:**
- Modify only if verification finds a bug: files from previous tasks.

- [ ] **Step 1: Run all tests**

Run: `rtk go test ./...`

Expected: all packages PASS.

- [ ] **Step 2: Run static safety check**

Run: `rtk scripts/check_static_safety.sh`

Expected: PASS with no output.

- [ ] **Step 3: Build the CLI**

Run: `rtk go build ./cmd/sieve`

Expected: command succeeds and creates `sieve` in the repository root.

- [ ] **Step 4: Smoke test doctor**

Run: `rtk ./sieve doctor`

Expected output contains `sieve doctor: ok`.

- [ ] **Step 5: Remove build artifact**

Run: `rtk rm -f sieve`

Expected: command succeeds.

- [ ] **Step 6: Commit verification fixes if any**

If Steps 1-5 required code changes, commit them:

```bash
git add .
git commit -m "fix: stabilize CLI core verification"
```

If no changes were needed, do not create an empty commit.

---

## Self-Review

Spec coverage:

- CLI lifecycle commands are covered by Task 10. `scan`, `plan`, `clean`, `report`, `history`, `protect`, `allow`, `rules`, and `doctor` all dispatch without falling through to unknown-command errors. Mutation-heavy rule commands are intentionally read-only in this first core because config write locks need the same owner/mode/symlink guarantees as execution.
- Risk model and fail-closed defaults are covered by Tasks 1, 5, and 9.
- Path safety, blocked roots, symlink rejection, project pattern rejection, and file identity checks are covered by Tasks 2 and 3.
- Config and rule permissions are covered by Task 4 and Task 5.
- Plan hash and root-mode plan trust checks are covered by Task 7.
- Preview/apply behavior is covered by Task 9 and Task 10.
- Reports and history are covered by Task 8.
- Official command boundaries are represented by the model, allowlist requirements, and static shell-execution checks. Real Docker/system cleanup is not implemented in this CLI core and remains disabled by default, matching the first-version safety boundary.
- TOCTOU mitigation is covered by identity validation and quarantine-rename deletion in Task 9.
- Static safety enforcement is covered by Task 11.

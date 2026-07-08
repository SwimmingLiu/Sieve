# Sieve Research Server Cleaner Design

Date: 2026-07-08

## Goal

Sieve is a conservative Linux disk governance tool for research and operations servers. It learns from Mole's safety-first maintenance model, but targets multi-user Linux systems where scientific data, model weights, experiment outputs, environments, and container assets can be expensive or impossible to recreate.

The first version focuses on a Go CLI. The CLI becomes the stable core for later TUI and Web interfaces.

## Product Principles

Sieve does not optimize for deleting the most data. It optimizes for finding reclaimable space, explaining risk, and executing only actions that are low risk and auditable.

Core principles:

- Default to observe and plan.
- Deletion requires explicit apply.
- Cross-user deletion requires a second explicit authorization.
- Docker deletion must be explicitly enabled.
- Research assets are protected by default.
- All destructive actions are logged.
- Direct deletion is a fallback; official cleanup commands are preferred.

## Scope

The first version supports:

- Current-user scans by default.
- Root/admin scans for selected users or all users.
- Research and development caches under user homes.
- Ubuntu/Debian system cache support.
- Optional Docker inspection.
- JSON, Markdown, and terminal report output.
- Rule management for protected and allowed paths.
- Dry-run planning and auditable execution.

The first version does not include:

- TUI implementation.
- Web dashboard.
- Automatic deletion of other users' home cache by default.
- Automatic cleanup of models, datasets, environments, experiment outputs, or Docker named volumes.
- Broad cross-distribution system cleanup beyond Ubuntu/Debian.

## Command Model

Sieve commands are organized around the lifecycle of a cleanup decision.

```bash
sieve scan
sieve plan
sieve clean
sieve report
sieve history
sieve protect
sieve allow
sieve rules
sieve doctor
```

Default user mode:

```bash
sieve scan
sieve plan
sieve clean --dry-run
sieve clean --apply
```

Admin mode is explicit:

```bash
sudo sieve scan --user alice
sudo sieve scan --all-users
sudo sieve plan --all-users
sudo sieve clean --all-users --dry-run
```

Cross-user deletion needs an additional flag:

```bash
sudo sieve clean --all-users --apply-user-cache --apply
```

Docker is opt-in:

```bash
sieve scan --module docker
sieve plan --module docker
sieve clean --module docker --apply
```

## Architecture

Sieve is a single Go binary with modular internal packages.

```text
cmd/sieve
  CLI entrypoint and presentation glue.

internal/scanner
  Discovers files, directories, caches, container objects, and system cleanup candidates.

internal/rules
  Classifies scan candidates using built-in, user, admin, and project rules.

internal/planner
  Builds cleanup plans, deduplicates candidates, estimates reclaimable space, and records evidence.

internal/executor
  Executes command actions and path actions through the safety layer.

internal/safety
  Validates paths, permissions, symlinks, blocked directories, active usage, and cross-user policy.

internal/report
  Renders terminal tables, JSON, and Markdown reports.

internal/history
  Stores local audit logs.

internal/config
  Loads and merges built-in, admin, user, and project rules.
```

Data flow:

```text
Scanner -> Candidate -> Rules -> Plan -> Executor -> History
                         |
                      Report
```

## Scanner Modules

The first version has four scanner families.

```text
home-scanner
  Scans the current user's home, or selected home directories in admin mode.

research-scanner
  Detects conda, pip, uv, Jupyter, HuggingFace, PyTorch, TensorFlow, wandb, R, Julia, and MATLAB cache patterns.

container-scanner
  Detects Docker dangling images, build cache, stopped containers, unused images, and volumes.

system-scanner
  Detects Ubuntu/Debian apt cache, systemd journal cleanup opportunities, /tmp, /var/tmp, and suspicious log growth.
```

## Risk Model

Each candidate has a primary risk class:

```text
safe-auto
  Low-risk, reproducible, non-user-result data that may be cleaned when apply is explicit.

review
  Possibly cleanable, but needs user confirmation or configuration.

protected
  Report only. Never cleaned unless a user/admin explicitly changes the rule.

blocked
  Hard refusal. The executor must not delete it even if a scanner or rule is wrong.
```

Each candidate also carries secondary dimensions:

```text
regenerate_cost = low | medium | high | unknown
owner_scope = current-user | other-user | system | container
active_state = inactive | active | unknown
evidence = matched rules, command availability, process references, config source
```

Default automatic execution is allowed only when all conditions are true:

```text
risk = safe-auto
regenerate_cost = low
active_state = inactive
owner_scope = current-user or explicitly authorized system/container
the cleanup command was run with --apply
```

## Default Classification

Default `safe-auto` candidates:

- pip and uv download caches, excluding virtual environments.
- npm, pnpm, and yarn download caches, excluding `node_modules`.
- Go build cache.
- apt package cache on Ubuntu/Debian.
- systemd journal vacuum through `journalctl`.
- Docker dangling build cache and dangling images when the Docker module is explicitly enabled and objects are not referenced.

Default `review` candidates:

- Conda package cache, tarballs, and index cache.
- Docker stopped containers.
- Docker unused images.
- Docker unused volumes.
- Jupyter checkpoints.
- wandb local run cache.
- pytest, mypy, ruff, and pre-commit caches.
- Project build artifacts such as `build`, `dist`, `target`, `.next/cache`, and `.turbo`.
- `node_modules`.
- Old temporary directories identified by admin policy.

Default `protected` candidates:

- HuggingFace models and datasets.
- PyTorch and TensorFlow model weights.
- Conda environments and Python virtual environments.
- Docker named volumes.
- User project roots.
- Research semantic directories: `data`, `datasets`, `raw`, `processed`, `annotations`, `labels`, `weights`, `checkpoints`, `results`, `outputs`, `runs`, `experiments`, `benchmark`, `baseline`, `pretrained`, `finetuned`, `tensorboard`, `lightning_logs`, `wandb/artifacts`, `slurm`, `sbatch`, and `jobout`.
- Paths protected by config or project rules.

Default `blocked` paths:

- `/`, `/bin`, `/boot`, `/dev`, `/etc`, `/home`, `/lib`, `/lib64`, `/proc`, `/root`, `/run`, `/sbin`, `/sys`, `/usr`, and `/var/lib`.
- `~/.ssh`, `~/.gnupg`, `~/.kube`, keyring directories, secret stores, and credential files.
- Default PostgreSQL, MySQL, Redis, and other database data directories.
- Paths currently used by active critical processes.
- Symlinks resolving to blocked or protected targets.

## Configuration

Configuration is layered from lowest to highest priority:

```text
built-in defaults
admin config: /etc/sieve/config.toml
user config: ~/.config/sieve/config.toml
project config: .sieverc or .sieve.toml
runtime CLI flags
```

Rule precedence:

```text
blocked > protected > project config > user/admin config > built-in default > CLI include flag
```

Example config:

```toml
[policy]
default_action = "report"
auto_clean = ["safe-auto"]
cross_user_clean = false
privacy_mode = "path"
root_privacy_mode = "owner-summary"

[scan]
max_depth = 8
follow_symlinks = false
include_hidden = true

[modules]
python = true
conda = true
research = true
docker = false
system = false
projects = true

[[rules]]
kind = "protected"
scope = "user"
type = "glob"
value = "**/checkpoints/**"
reason = "model checkpoints"
```

## Rule Management

Protected and allow rules are first-class product features. CLI, TUI, and Web must all use the same rule model.

CLI commands:

```bash
sieve protect add ~/datasets
sieve protect add --pattern "**/checkpoints/**"
sieve protect add --scope project "data/**"
sieve protect add --scope system "/home/*/datasets/**"
sieve protect list
sieve protect remove <rule-id>
sieve protect test ~/project/checkpoints/model.pt

sieve allow add ~/scratch
sieve allow add --pattern "**/build/**"
sieve rules list
sieve rules test ~/project/build
```

Internal rule representation:

```json
{
  "id": "rule_01H...",
  "kind": "protected",
  "scope": "user",
  "matcher": {
    "type": "glob",
    "value": "**/checkpoints/**"
  },
  "source": "~/.config/sieve/config.toml",
  "created_by": "alice",
  "created_at": "2026-07-08T10:00:00+08:00",
  "reason": "model checkpoints"
}
```

TUI and Web later expose the same actions as "Protect path", "Protect pattern", "Allow path", and "Allow pattern".

## Execution Safety

Sieve executes plans, not raw scanner output. A cleanup plan can be written and later applied:

```bash
sieve plan --out plan.json
sieve clean --plan plan.json --apply
```

Before execution, Sieve verifies:

- Plan hash and schema version.
- Sieve version compatibility.
- Candidate paths still exist.
- Risk classification still allows the action.
- Active usage is still inactive.
- Cross-user and Docker policies are explicitly authorized.

Execution actions are split into:

```text
CommandAction
  Uses official cleanup tools such as pip, uv, apt, journalctl, docker, or conda.

PathAction
  Deletes exact paths only after passing the safety validator.
```

All deletion paths must go through `internal/safety` and `internal/executor`. Scanner and rules packages must not call deletion APIs.

Safety validator requirements:

- Reject empty and relative paths.
- Reject `..` path components.
- Reject control characters.
- Normalize and validate absolute paths.
- Refuse blocked roots and protected paths.
- Do not follow symlinks by default.
- Reject symlink targets resolving into blocked or protected locations.
- Check active process usage before deletion.
- Prefer official cleanup commands over direct deletion.

Audit logs are required:

```text
user mode: ~/.local/state/sieve/history.jsonl
root mode: /var/log/sieve/history.jsonl
```

Each log entry records actor, time, command, scope, plan hash, action, rule evidence, result, error, and estimated reclaimed bytes.

## Privacy

Root scans can expose private user paths. Reports should support privacy modes:

```text
path
  Full paths. Default for current-user mode.

owner-summary
  Aggregate by owner and module. Useful for admin dashboards.

redacted
  Redact path components after the user home or configured project root.
```

Cross-user reports should avoid file contents and should not inspect data payloads. They should use metadata such as path, size, owner, mtime, atime where reliable, and rule evidence.

## Output Formats

Terminal output is for human SSH usage.

JSON output is for scripts, TUI, and Web:

```json
{
  "summary": {
    "total_reclaimable": 1234567890,
    "safe_auto": 345678901,
    "review": 567890123,
    "protected": 320000000
  },
  "candidates": [
    {
      "path": "/home/alice/.cache/pip",
      "module": "python",
      "risk": "safe-auto",
      "regenerate_cost": "low",
      "active_state": "inactive",
      "owner_scope": "current-user",
      "owner": "alice",
      "action": "pip cache purge",
      "reason": "pip download cache; not a virtualenv; no active process"
    }
  ]
}
```

Markdown output is for admin reports, tickets, email, and chat systems.

## Testing Strategy

Tests focus on preventing destructive mistakes.

Unit tests:

- Path validation.
- Glob matching.
- Rule precedence.
- Risk classification.
- Config merge.
- Plan generation.
- History serialization.

Property and fuzz tests:

- Dangerous paths never pass validation.
- Accepted paths are absolute and do not contain control characters or `..` components.
- Symlink fixtures cannot bypass blocked/protected rules.

Integration tests:

- Fake home directories for users such as alice and bob.
- Fake pip, conda, HuggingFace, wandb, project, and Docker-like fixtures.
- Dry-run never modifies files.
- Clean with `--apply` removes only eligible `safe-auto` candidates.
- Protected and blocked fixtures are never deleted.
- Admin `--all-users` does not delete other-user paths unless explicitly authorized.

Command tests:

- Stable JSON schema.
- Markdown report generation.
- Exit code behavior.
- History entries for successful and failed actions.

Static checks:

- Scanner and rules packages must not call `os.Remove` or `os.RemoveAll`.
- Only safety and executor packages may use destructive APIs.
- Any direct removal helper must have tests covering blocked and protected paths.

Regression corpus:

```text
testdata/lab-home/
  alice/.cache/pip/
  alice/miniconda3/envs/project-a/
  alice/project/data/
  alice/project/checkpoints/
  alice/project/.pytest_cache/
  alice/project/build/
  bob/.cache/huggingface/
  bob/scratch/tmp-run/
```

Expected classifications:

```text
.cache/pip            safe-auto
project/.pytest_cache review or safe-auto depending on policy
project/build         review unless .sieverc allows it
project/data          protected
project/checkpoints   protected
miniconda3/envs       protected
.cache/huggingface    protected
.ssh                  blocked
```

## Phased Delivery

Phase 1: CLI core

- Scan, plan, clean, report, history, protect, allow, rules, doctor.
- Current-user mode.
- Explicit admin scan mode.
- Ubuntu/Debian system support.
- Optional Docker module.
- JSON and Markdown reports.

Phase 2: TUI

- Browse candidates by risk, user, module, and size.
- Protect or allow paths from the candidate list.
- Preview plans and apply safe actions.

Phase 3: Web

- Admin dashboard for disk usage and reclaimable space.
- User self-service view for personal cleanup candidates.
- Rule management UI.
- Report export and optional approval workflow.

## Explicit First-Version Decisions

- Podman is not part of the first implementation. Docker support comes first because it is the most common container runtime on research servers; Podman can be added after the container interfaces stabilize.
- Conda cache cleanup starts as `review`. The first implementation may allow an admin config to mark selected conda cache subtypes as `safe-auto`, but the built-in default remains conservative.
- Root reports default to `owner-summary`. Full paths are still available with `--privacy path` or an admin config, but cross-user scans should avoid exposing detailed user paths by default.

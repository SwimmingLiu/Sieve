#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "$script_dir/.." && pwd)"
checker="$repo_root/scripts/check_static_safety.sh"

tmpdir="$(mktemp -d)"
trap 'rm -rf "$tmpdir"' EXIT

new_case() {
  local name="$1"
  local dir="$tmpdir/$name"
  mkdir -p "$dir/internal/executor" "$dir/internal/scanner" "$dir/internal/safety" "$dir/internal/cmd" "$dir/cmd/sieve"
  printf '%s\n' "$dir"
}

expect_pass() {
  local dir="$1"
  if ! (cd "$dir" && "$checker") >"$dir/out.txt" 2>"$dir/err.txt"; then
    echo "expected static safety check to pass in $dir" >&2
    cat "$dir/out.txt" >&2
    cat "$dir/err.txt" >&2
    exit 1
  fi
}

expect_fail() {
  local dir="$1"
  local expected="$2"
  if (cd "$dir" && "$checker") >"$dir/out.txt" 2>"$dir/err.txt"; then
    echo "expected static safety check to fail in $dir" >&2
    exit 1
  fi
  if ! grep -q "$expected" "$dir/err.txt"; then
    echo "expected failure output to contain: $expected" >&2
    cat "$dir/out.txt" >&2
    cat "$dir/err.txt" >&2
    exit 1
  fi
}

pass_case="$(new_case allows_executor_removeall)"
cat >"$pass_case/internal/executor/executor.go" <<'GO'
package executor

import "os"

func remove(path string) error {
	return os.RemoveAll(path)
}
GO
cat >"$pass_case/internal/safety/identity_test.go" <<'GO'
package safety

import "os"

func removeTemp(path string) error {
	return os.Remove(path)
}
GO
expect_pass "$pass_case"

bad_remove_case="$(new_case rejects_destructive_api_outside_executor)"
cat >"$bad_remove_case/internal/scanner/home.go" <<'GO'
package scanner

import "os"

func scan(path string) error {
	return os.RemoveAll(path)
}
GO
expect_fail "$bad_remove_case" "destructive file APIs are only allowed"

bad_shell_case="$(new_case rejects_shell_command_execution)"
cat >"$bad_shell_case/internal/executor/shell.go" <<'GO'
package executor

import "os/exec"

func run(script string) error {
	return exec.Command("sh", "-c", script).Run()
}
GO
expect_fail "$bad_shell_case" "shell-based command execution is forbidden"

bad_cmd_exec_case="$(new_case rejects_cmd_exec_import)"
cat >"$bad_cmd_exec_case/internal/cmd/run.go" <<'GO'
package cmd

import "os/exec"

func run(name string) error {
	return exec.Command(name).Run()
}
GO
expect_fail "$bad_cmd_exec_case" "command execution is not allowed in CLI packages"

bad_syscall_case="$(new_case rejects_syscall_exec)"
cat >"$bad_syscall_case/internal/executor/syscall.go" <<'GO'
package executor

import "syscall"

func replaceProcess(path string, argv []string, env []string) error {
	return syscall.Exec(path, argv, env)
}
GO
expect_fail "$bad_syscall_case" "syscall.Exec is forbidden"

echo "static safety script tests passed"

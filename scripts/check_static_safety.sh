#!/usr/bin/env bash
set -euo pipefail

if ! command -v rg >/dev/null 2>&1; then
  echo "static safety check requires ripgrep (rg)" >&2
  exit 127
fi

search_roots=()
for root in internal cmd; do
  if [[ -d "$root" ]]; then
    search_roots+=("$root")
  fi
done

if [[ ${#search_roots[@]} -eq 0 ]]; then
  echo "static safety check found no Go source roots: internal cmd" >&2
  exit 1
fi

bad_remove=$(
  rg --line-number --glob '*.go' --glob '!**/*_test.go' 'os\.Remove(All)?\s*\(' "${search_roots[@]}" 2>/dev/null \
    | rg --invert-match '^internal/executor/' || true
)
if [[ -n "$bad_remove" ]]; then
  echo "destructive file APIs are only allowed in internal/executor non-test code:" >&2
  echo "$bad_remove" >&2
  exit 1
fi

bad_shell=$(
  rg --multiline --line-number --glob '*.go' 'exec\.Command\s*\(\s*"((/usr)?/bin/)?(sh|bash|zsh|dash|fish|ksh)"|exec\.CommandContext\s*\(\s*[^,]+,\s*"((/usr)?/bin/)?(sh|bash|zsh|dash|fish|ksh)"' "${search_roots[@]}" 2>/dev/null || true
)
if [[ -n "$bad_shell" ]]; then
  echo "shell-based command execution is forbidden:" >&2
  echo "$bad_shell" >&2
  exit 1
fi

bad_process=$(
  rg --line-number --glob '*.go' '(syscall\.(Fork)?Exec|os\.StartProcess)\s*\(' "${search_roots[@]}" 2>/dev/null || true
)
if [[ -n "$bad_process" ]]; then
  echo "process spawn/replace APIs are forbidden:" >&2
  echo "$bad_process" >&2
  exit 1
fi

cmd_roots=()
for root in cmd internal/cmd; do
  if [[ -d "$root" ]]; then
    cmd_roots+=("$root")
  fi
done

if [[ ${#cmd_roots[@]} -gt 0 ]]; then
  bad_cmd_exec=$(
    rg --line-number --glob '*.go' '("os/exec"|exec\.Command(Context)?\s*\()' "${cmd_roots[@]}" 2>/dev/null || true
  )
  if [[ -n "$bad_cmd_exec" ]]; then
    echo "command execution is not allowed in CLI packages; route CommandAction through internal/executor:" >&2
    echo "$bad_cmd_exec" >&2
    exit 1
  fi
fi

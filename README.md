# Sieve
Sieve (Linux Mole): filtering caches, logs, and unnecessary files from a Linux system while preserving what truly matters.

Sieve is a conservative Linux cleanup CLI for operation and research servers. It is built around preview-first execution, auditable plans, protected paths, identity checks, and explicit apply mode.

## Install

Download the latest Linux archive from GitHub Releases:

- `sieve_<version>_Linux_x86_64.tar.gz` for common Intel/AMD servers
- `sieve_<version>_Linux_arm64.tar.gz` for ARM servers
- `sieve_<version>_checksums.txt` for checksum verification

Example:

```bash
VERSION=v0.1.0
ARCH=x86_64

curl -LO "https://github.com/swimmingliu/sieve/releases/download/${VERSION}/sieve_${VERSION#v}_Linux_${ARCH}.tar.gz"
curl -LO "https://github.com/swimmingliu/sieve/releases/download/${VERSION}/sieve_${VERSION#v}_checksums.txt"
sha256sum -c "sieve_${VERSION#v}_checksums.txt" --ignore-missing

tar -xzf "sieve_${VERSION#v}_Linux_${ARCH}.tar.gz"
sudo install -m 0755 sieve /usr/local/bin/sieve
sieve doctor
```

Expected smoke-test output:

```text
sieve doctor: ok
```

## Usage

Scan the current user home and print a JSON report:

```bash
sieve scan
```

Create an auditable cleanup plan:

```bash
sieve plan --out /tmp/sieve-plan.json
```

Render a report from the plan:

```bash
sieve report --plan /tmp/sieve-plan.json
sieve report --plan /tmp/sieve-plan.json --format json
```

Preview cleanup. This does not modify files:

```bash
sieve clean --plan /tmp/sieve-plan.json --preview --history /tmp/sieve-history.jsonl
```

Apply cleanup. This only acts on strictly safe current-user path actions:

```bash
sieve clean --plan /tmp/sieve-plan.json --apply --history /tmp/sieve-history.jsonl
```

`clean` is intentionally fail-closed: non-interactive runs must pass either `--preview` or `--apply`. The compatibility flag `--dry-run` is accepted as an alias for `--preview`.

## Safety Model

Sieve defaults to preserving research data and user work:

- `review`, `protected`, and `blocked` candidates are not deleted by default.
- `system` and `container` candidates require future explicit authorization and are skipped by this CLI core.
- `clean --apply` validates path safety and file identity before deletion.
- Deletion uses a quarantine rename and re-validates the target before removal.
- Command actions are allowlist-gated and have no real command runner enabled by default.
- Clean execution is written to JSONL history, including preview, deleted, skipped, and error outcomes.

## Release

Linux release artifacts are produced by GitHub Actions and GoReleaser when a version tag is pushed:

```bash
git tag v0.1.0
git push origin v0.1.0
```

The release workflow builds Linux `amd64` and `arm64` archives and uploads checksums to the GitHub Release.

Before tagging locally, run the same core checks:

```bash
rtk go test ./...
rtk go vet ./...
rtk scripts/check_static_safety.sh
rtk scripts/check_static_safety_test.sh
rtk go build ./cmd/sieve
```

## Development

Run the core checks before committing:

```bash
rtk scripts/check_static_safety.sh
rtk scripts/check_static_safety_test.sh
rtk go test ./...
rtk go vet ./...
rtk env GOOS=windows GOARCH=amd64 go test -exec=true ./...
```

# Sieve
Sieve (Linux Mole): filtering caches, logs, and unnecessary files from a Linux system while preserving what truly matters.

## Development

Run the core checks before committing:

```bash
scripts/check_static_safety.sh
scripts/check_static_safety_test.sh
go test ./...
go vet ./...
GOOS=windows GOARCH=amd64 go test -exec=true ./...
```

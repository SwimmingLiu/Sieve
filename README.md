# Sieve
Sieve (Linux Mole): filtering caches, logs, and unnecessary files from a Linux system while preserving what truly matters.

## Development

Run the core checks before committing:

```bash
rtk scripts/check_static_safety.sh
rtk scripts/check_static_safety_test.sh
rtk go test ./...
rtk go vet ./...
rtk env GOOS=windows GOARCH=amd64 go test -exec=true ./...
```

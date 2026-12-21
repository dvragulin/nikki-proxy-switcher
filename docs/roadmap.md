# Testing and releases

## Open verification tasks

- On a test router with console access, apply a proxy and restore a backup.
  Compare the restored file with the original and check Nikki's status.
- Interrupt SSH during restart. Verify that the watchdog restores the profile
  after the timeout and that Nikki starts with the restored file.
- Run the release binaries on Intel macOS, Linux x86-64, and Linux ARM64.

Local tests use synthetic profiles and stand-ins for Nikki, Mihomo, and
`setsid`. Checks on OpenWrt 25.12.5 with Nikki 2026.04.08 and Mihomo 1.19.29
were read-only.

## Build and publish

- `make check` formats Go files, runs vet, tests, and the race detector, then builds the local binary.
- `make release` cross-compiles the four binaries into `dist/`.
- `make package VERSION=v1.0.1` builds the archives and `SHA256SUMS` in `dist/packages/v1.0.1/`.

The [CI workflow](../.github/workflows/ci.yml) runs `go vet` and `go test` on
pull requests, pushes to `main` or `master`, and version tags. To publish,
push a new `vX.Y.Z` tag from the release commit. After tests pass, the release
job builds the archives, verifies their checksums, and creates a GitHub Release.
It uses the built-in `GITHUB_TOKEN` with `contents: write`.

## Version history

| Version | Changes |
| --- | --- |
| 1.0.1 | Restore subscription order on startup and refresh. Validate profiles in Nikki's working directory and distinguish path, geodata, rule provider, and syntax errors. |
| 1.0.0 | Integration tests and local builds for macOS and Linux |
| 0.5.0 | Interactive proxy list, search, sorting, and confirmation prompts |
| 0.4.0 | SSH status checks, profile updates, backups, and rollback |
| 0.3.0 | Local latency tests, progress, and cancellation |
| 0.2.0 | Cached proxy list and fingerprint comparison |
| 0.1.0 | Configuration, device ID, subscription download, validation, and export |

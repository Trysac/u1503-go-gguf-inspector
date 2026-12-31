# Security notes

## Threat model

`github.com/Trysac/u1503-go-gguf-inspector` reads a file or stream supplied by the caller through `io.Reader` and returns parsed header facts. The main risks are:

**Defended**

- **Untrusted input**: hostile headers with huge counts, overflowing dimensions or element counts, truncated data or unknown types. The parser checks counts against named limits before allocating, validates tensor infos, and returns typed `*Error` values. Malformed input is not expected to panic; `FuzzParseHeader` exercises this.
- **Memory exhaustion from headers**: bounded by the limits (metadata entries 65536, tensors 1048576, strings 1 MiB, 8 dimensions, array depth 4, 1 GiB of header bytes read). Arrays are skipped without allocation.
- **Supply chain**: standard library only, `go.sum` verification, `govulncheck` in the local gates, Dependabot weekly updates, actions pinned by commit SHA, minimal workflow permissions.
- **Leaked secrets**: `gitleaks` runs in the local gates and in CI; `.env` files are git-ignored.
- **Insecure code**: a `security` gate runs gosec (high severity fails; `#nosec` is ignored). The code does not use `unsafe` or `os/exec`.

**Not defended**

- The header is not authenticated or checksummed; a crafted file can report arbitrary but well-formed facts.
- Reading is bounded at 1 GiB of header bytes, so a hostile file can still cost up to that much I/O and CPU time per call.
- The RAM fit estimate is a heuristic (weights plus 10 %); it does not model the KV cache or runtime overhead and must not be treated as a guarantee.
- Files are read as supplied; the library does not sandbox the caller's process or check file paths.

## Publishing

Releases are git tags served through the Go module proxy and checksum database. No registry token is stored in the repository.

To report a vulnerability, see [SECURITY.md](../SECURITY.md).

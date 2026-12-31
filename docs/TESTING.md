# Testing

## Running

```sh
go test -cover .          # tests with coverage summary
go run ./scripts/check    # every gate, as CI and the factory run it
```

The 60-second fuzz run is not executed by the gate. `FuzzParseHeader` runs its seed corpus under `go test`; a longer run is `go test -fuzz=FuzzParseHeader -fuzztime=60s .`.

## Policy

- Statement coverage of the library (every package except `scripts/`) must stay at or above 80 %; the gate fails below it.
- Tests live in package `goggufinspector_test` and exercise the public API only. They assert observable effects: return values, returned errors (`errors.Is`) and their messages.
- Prefer table-driven tests with `t.Run` subtests; document usage with runnable `Example` functions, which `go test` verifies through their `// Output:` comments.
- The race detector runs whenever cgo and a C compiler are available; the gate prints why when it has to run without it.
- Each bug fix starts with a failing test that reproduces it.
- Tests are deterministic: no network, no wall clock, no dependence on test order. Synthetic GGUF files are built in the test code; no model downloads.

## Tests

- `TestSyntheticHeaderRoundTrip`: round-trip of a synthetic header.
- `TestCountsParametersAndWeightBytes`: a synthetic file with 1000000 parameters of type F16 reports exactly 1000000 parameters and 2000000 weight bytes.
- `TestTruncatedFileExitsOne`: a file truncated to 16 bytes exits with code 1 and prints an error to stderr.
- `TestHugeMetadataCountIsRejected`: a header declaring 4294967295 metadata entries is rejected with an error before any allocation.
- `FuzzParseHeader`: fuzzing of the parser; it must not panic.

## Tiers

- Local tier (every gate run, coverage measured here): unit and property tests, plus conformance on small fixtures kept in the repository.
- CI tier: conformance that needs an external tool or a download. Such files start with `//go:build conformance`; `scripts/check` adds `-tags=conformance` only in CI (unless `FABRICA_CI=1`). Tagged tests skip cleanly when their tool is missing.

## Layout

`<file>_test.go` sits next to the file it tests. Fixtures and golden files go in `testdata/`.

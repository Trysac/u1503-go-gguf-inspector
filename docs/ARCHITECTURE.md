# Architecture

`goggufinspector` is a single package plus `cmd/gguf-inspector`, a thin `main` that calls `Run`.

- `ParseHeader(io.Reader)` streams the GGUF header through a size-limited `bufio.Reader`. Metadata scalars and strings are kept; arrays are skipped without allocation. Tensor infos are validated (dimension count, element and byte overflow, known ggml type, block alignment).
- `Summarize` totals parameters and weight bytes with overflow checks, picks the quantization holding most parameters and estimates RAM fit (weights plus 10 %).
- All failures are `*Error` values with stable codes (`bad_magic`, `unsupported_version`, `truncated`, `limit_exceeded`, `malformed`, `io_error`); `errors.Is` matches by code.
- Counts from the header are checked against limits before any loop or allocation, so a count of 4294967295 entries is rejected immediately.

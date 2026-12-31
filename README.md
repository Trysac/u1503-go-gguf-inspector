# go-gguf-inspector

Go CLI and library that read the header of a GGUF file and report architecture, parameter count, quantization, bits per weight and context length, with an estimate of whether the weights fit in RAM. Only the header, metadata and tensor infos are read; tensor data is never loaded. Truncated or malicious headers return an error (exit code 1), never a panic.

## Problem

Choosing a local model and quantization requires the header facts of a GGUF file: architecture, parameter count, bits per weight and context length. Reading them by hand is slow, and a malformed file must not crash a tool.

## Install

```
go install github.com/Trysac/u1503-go-gguf-inspector/cmd/gguf-inspector@latest
```

Or clone the repository and run `go build ./cmd/gguf-inspector`.

## Usage

```
gguf-inspector --ram-gb 8 model.gguf
```

Output is one `Label: value` line per fact. With `--ram-gb` the estimate is weight bytes plus 10 % overhead compared against N GiB; the KV cache is not modelled.

Exit codes: 0 success, 1 invalid file or I/O error, 2 usage error.

## Public API

Package `goggufinspector` (module `github.com/Trysac/u1503-go-gguf-inspector`):

- `ParseHeader(io.Reader)` streams the GGUF header through a size-limited reader. Metadata scalars and strings are kept; arrays are skipped. Tensor infos are validated for dimension count, element and byte overflow, known ggml type and block alignment.
- `Summarize` totals parameters and weight bytes with overflow checks, selects the quantization holding most parameters and estimates RAM fit (weights plus 10 %).
- `Run` is the CLI entry point used by `cmd/gguf-inspector`.

Errors are `*Error` values with stable codes: `bad_magic`, `unsupported_version`, `truncated`, `limit_exceeded`, `malformed`, `io_error`. `errors.Is` matches by code. Limit violations return `ErrLimit`.

## Limits

Metadata entries 65536, tensors 1048576, strings 1 MiB, 8 dimensions, array depth 4, 1 GiB of header bytes read. Counts in the header are checked against these limits before any loop or allocation.

See [docs/SECURITY.md](docs/SECURITY.md) for the threat model.

## Conformance

No external GGUF suite was run; tests use synthetic files built in the test code.

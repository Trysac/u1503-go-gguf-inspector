# Project record

## Objective

Provide a Go CLI and library that reads the header of a GGUF file and reports architecture, parameter count, quantization, bits per weight and context length, with an estimate of whether the weights fit in available RAM. Tensor data is never loaded.

## Scope

- In scope: the public API documented in [README.md](../README.md), documented and tested.
- Out of scope: loading tensor data, running inference and converting formats. Dependencies or I/O beyond the standard library require an accepted ADR.

## Timeline

| Date | Event                                                 |
| ---- | ----------------------------------------------------- |
| 2026 | Repository created from the factory utility template. |

## Effort metrics

Measured values only; a value that has not been measured stays "pending measurement".

| Metric                  | Value               |
| ----------------------- | ------------------- |
| Tokens (input / output) | 925316 / 101862     |
| Hours (human)           | pending measurement |
| Cost (USD)              | 0.3555              |

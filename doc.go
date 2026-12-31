// Package goggufinspector is a small, dependency-free Go library: Go CLI that reads the header of a GGUF file and reports architecture, parameter count, quantization and context length, with an estimate of whether it fits in available RAM
//
// The public API is every exported identifier of this root package. Functions are pure: they do
// no I/O, keep no global mutable state and report invalid input through returned errors.
package goggufinspector

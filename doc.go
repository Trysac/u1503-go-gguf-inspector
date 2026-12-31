// Package goggufinspector reads the header of a GGUF file and reports the
// architecture, parameter count, quantization and context length, with an
// estimate of whether the weights fit in available RAM. Only the header,
// metadata and tensor infos are read; tensor data is never loaded.
package goggufinspector

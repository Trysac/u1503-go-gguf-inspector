// Command gguf-inspector prints the facts of a GGUF file header.
package main

import (
	"os"

	goggufinspector "github.com/Trysac/u1503-go-gguf-inspector"
)

func main() {
	os.Exit(goggufinspector.Run(os.Args[1:], os.Stdout, os.Stderr))
}

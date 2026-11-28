package main

import (
	"io"
	"os"

	"github.com/spf13/cobra"
)

// system is what ikeward's command line reaches the system through on macOS: standard output
// alone, which the root's help and --version print to.
type system struct {
	stdout io.Writer
}

// live is the system ikeward runs on.
func live() system {
	return system{stdout: os.Stdout}
}

// commands are macOS's, none so far: the binary holds the root's help and --version alone.
func commands(system) []*cobra.Command { return nil }

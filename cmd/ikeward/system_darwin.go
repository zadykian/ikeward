package main

import (
	"io"
	"os"

	"github.com/spf13/cobra"

	"github.com/zadykian/ikeward/internal/files"
	"github.com/zadykian/ikeward/internal/host"
	"github.com/zadykian/ikeward/internal/install"
)

// system is what ikeward's commands reach macOS through. Its fields are Linux's, those that
// macOS has, so that the code both systems share reads either. Tests give fakes.
type system struct {
	// os is the system ikeward runs on, whose files install writes.
	os             files.OS
	stdin          io.Reader
	stdout, stderr io.Writer
	// terminal is standard input's, where that is a terminal.
	terminal terminal
	files    install.Files
	runner   install.Runner
	// names is the system's resolver.
	names names
	// euid is ikeward's effective user ID.
	euid func() int
	// runsAs returns the program ikeward runs as, and whether that is the file at path, or the
	// one a link at path names.
	runsAs func(path string) (string, bool, error)
}

// live is the system ikeward runs on.
func live() system {
	return system{
		os:    files.MacOS,
		stdin: os.Stdin, stdout: os.Stdout, stderr: os.Stderr,
		terminal: host.Terminal{File: os.Stdin},
		files:    host.Root("/"), runner: host.Commands{},
		euid: os.Geteuid, runsAs: host.RunsAs, names: host.Names{},
	}
}

// commands are macOS's, none so far: the binary holds the root's help and --version alone.
func commands(system) []*cobra.Command { return nil }

// installer is install's view of s, saying what it does on command's output. macOS's install
// reaches no table, network or charon.
func (s system) installer(command *cobra.Command, dryRun bool) install.System {
	return install.System{OS: s.os, Files: s.files, Runner: s.runner,
		Out: command.OutOrStdout(), DryRun: dryRun}
}

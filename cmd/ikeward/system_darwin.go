package main

import (
	"context"
	"io"
	"os"

	"github.com/spf13/cobra"

	"github.com/zadykian/ikeward/internal/files"
	"github.com/zadykian/ikeward/internal/host"
	"github.com/zadykian/ikeward/internal/install"
	"github.com/zadykian/ikeward/internal/status"
	"github.com/zadykian/ikeward/internal/updown"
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
	// checks are status's: launchd, charon, the utuns, the table and /etc/resolver.
	checks status.MacOS
	// route is the grants' routes in the one table, updownTunnel strongSwan as updown asks it,
	// stops off's mark, and env the environment strongSwan runs updown in.
	route        updown.Route
	updownTunnel status.Tunnel
	stops        updown.Stops
	env          func(key string) string
}

// live is the system ikeward runs on.
func live() system {
	root, runner, charon := host.Root("/"), host.Commands{}, host.VICI{Socket: host.VICISocket}
	table := host.RouteTable{Runner: runner, Utuns: host.Utuns{}}
	return system{
		os:    files.MacOS,
		stdin: os.Stdin, stdout: os.Stdout, stderr: os.Stderr,
		terminal: host.Terminal{File: os.Stdin},
		files:    root, runner: runner,
		euid: os.Geteuid, runsAs: host.RunsAs, names: host.Names{},
		checks: status.MacOS{
			Tunnel: charon, Charon: charon,
			Job:   host.Launchd{Runner: runner, VICI: charon},
			Links: host.Utuns{}, Table: table,
			Names: host.ResolverFiles{Files: root},
			Resolver: func(link string) status.Resolver {
				return host.DNS{Link: link}
			},
			Files: root,
		},
		route: table, updownTunnel: host.VICI{Socket: host.VICISocket, NoBlock: true},
		stops: host.Stop{Files: root}, env: os.Getenv,
	}
}

// commands are macOS's: install, status and updown.
func commands(sys system) []*cobra.Command {
	return []*cobra.Command{newInstall(sys), newStatus(sys), newUpdown(sys)}
}

// installer is install's view of s, saying what it does on command's output. macOS's install
// reaches no table, network or charon.
func (s system) installer(command *cobra.Command, dryRun bool) install.System {
	return install.System{OS: s.os, Files: s.files, Runner: s.runner,
		Out: command.OutOrStdout(), DryRun: dryRun}
}

// updownSystem is updown's view of s, saying what it does on out: a grant inside a floor alone,
// and off's mark in systemctl's place.
func (s system) updownSystem(out io.Writer) updown.System {
	return updown.System{Route: s.route, Files: s.files, Tunnel: s.updownTunnel, Stops: s.stops,
		MacOS: true, Env: s.env, Out: out}
}

// checkStatus is where the VPN stands, and what status's checks find.
func (s system) checkStatus(ctx context.Context) (status.Report, error) {
	return s.checks.Check(ctx)
}

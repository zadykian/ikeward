package main

import (
	"context"
	"io"
	"os"

	"github.com/spf13/cobra"

	"github.com/zadykian/ikeward/internal/files"
	"github.com/zadykian/ikeward/internal/host"
	"github.com/zadykian/ikeward/internal/install"
	"github.com/zadykian/ikeward/internal/routing"
	"github.com/zadykian/ikeward/internal/status"
	"github.com/zadykian/ikeward/internal/updown"
	"github.com/zadykian/ikeward/internal/watchdog"
)

// system is what ikeward's commands reach Linux through; tests give fakes.
type system struct {
	// os is the system ikeward runs on, whose files install writes.
	os             files.OS
	stdin          io.Reader
	stdout, stderr io.Writer
	// terminal is standard input's, where that is a terminal.
	terminal terminal
	files    install.Files
	runner   install.Runner
	// tunnel is strongSwan, and charon strongSwan as install reads what it loaded. network is the
	// kernel's addresses, links, rules and routes, and resolver the remote network's DNS server,
	// asked directly. names is the system's resolver.
	tunnel   status.Tunnel
	charon   install.Charon
	network  network
	resolver status.Resolver
	names    names
	// clock is the time, which the watchdog waits on.
	clock watchdog.Clock
	// route is the route through the tunnel's link, updownTunnel strongSwan as updown asks it,
	// and env the environment strongSwan runs updown in.
	route        updown.Route
	updownTunnel status.Tunnel
	env          func(key string) string
	// nat is ikeward's nftables table, which routing and the watchdog make, status reads and
	// uninstall removes.
	nat natTable
	// euid is ikeward's effective user ID.
	euid func() int
	// runsAs returns the program ikeward runs as, and whether that is the file at path, or the
	// one a link at path names.
	runsAs func(path string) (string, bool, error)
}

// network is the kernel's addresses, links, rules and routes, as each command reaches them.
type network interface {
	install.Network
	routing.Kernel
}

// natTable is routing.NATTable in nftables, as each command reaches it.
type natTable interface {
	routing.NAT
	install.Tables
	status.NAT
}

// live is the system ikeward runs on.
func live() system {
	return system{
		os:    files.Linux,
		stdin: os.Stdin, stdout: os.Stdout, stderr: os.Stderr,
		terminal: host.Terminal{File: os.Stdin},
		files:    host.Root("/"), runner: host.Commands{},
		tunnel: host.VICI{Socket: host.VICISocket}, charon: host.VICI{Socket: host.VICISocket},
		network:  host.Netlink{},
		resolver: host.DNS{Link: files.Link},
		clock:    host.Clock{}, route: host.Netlink{}, nat: host.NAT{}, env: os.Getenv,
		euid:         os.Geteuid,
		runsAs:       host.RunsAs,
		names:        host.Names{},
		updownTunnel: host.VICI{Socket: host.VICISocket, NoBlock: true},
	}
}

// commands are a server's: install, uninstall, status, watchdog, updown and routing.
func commands(sys system) []*cobra.Command {
	return []*cobra.Command{newInstall(sys), newUninstall(sys), newStatus(sys), newWatchdog(sys),
		newUpdown(sys), newRouting(sys)}
}

// installer is install's and uninstall's view of s, saying what they do on command's output.
func (s system) installer(command *cobra.Command, dryRun bool) install.System {
	return install.System{OS: s.os, Files: s.files, Runner: s.runner, Tables: s.nat,
		Network: s.network, Charon: s.charon, Out: command.OutOrStdout(), DryRun: dryRun}
}

// uninstall removes what install wrote, as command asks.
func (s system) uninstall(command *cobra.Command, dryRun bool) error {
	return s.installer(command, dryRun).Uninstall()
}

// updownSystem is updown's view of s, saying what it does on out.
func (s system) updownSystem(out io.Writer) updown.System {
	return updown.System{Route: s.route, Files: s.files, Tunnel: s.updownTunnel, Runner: s.runner,
		Env: s.env, Out: out}
}

// status is the checks' view of s.
func (s system) status() status.System {
	return status.System{Tunnel: s.tunnel, Network: s.network, Resolver: s.resolver,
		Runner: s.runner, Files: s.files, NAT: s.nat}
}

// checkStatus is what status's checks find. Linux's VPN is on from boot, so the report holds the
// results alone.
func (s system) checkStatus(ctx context.Context) (status.Report, error) {
	return status.Report{Results: s.status().Check(ctx)}, nil
}

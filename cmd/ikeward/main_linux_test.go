package main

import (
	"bytes"
	"slices"
	"strings"
	"testing"
)

// The root's help lists a server's commands, and ikeward help prints it too.
func TestHelpCommands(t *testing.T) {
	commands := []string{"\n  install     ", "\n  routing     ", "\n  status      ",
		"\n  uninstall   ", "\n  updown      ", "\n  watchdog    "}
	for _, args := range [][]string{nil, {"--help"}, {"-h"}, {"help"}} {
		for _, fault := range helpFaults(args, append(slices.Clone(rootHelp), commands...)) {
			t.Error(fault)
		}
	}
}

func TestCommandMistakes(t *testing.T) {
	for _, test := range []struct {
		args []string
		want string
	}{
		{[]string{"install"},
			"install needs --sswan FILE (see ikeward install --help)"},
		{[]string{"install", "--p12", "x.p12"},
			"install needs --sswan FILE (see ikeward install --help)"},
		{[]string{"install", "--sswan", "x.sswan"},
			"install needs --dns ADDR and --domain NAME (see ikeward install --help)"},
		{[]string{"install", "--p12"}, "flag needs an argument: --p12 (see ikeward install --help)"},
		{[]string{"install", "--profile", "x.zip"},
			"unknown flag: --profile (see ikeward install --help)"},
		{[]string{"install", "--p12", "x.p12", "--sswan", "x.sswan", "y"},
			`unknown command "y" for "ikeward install" (see ikeward install --help)`},
		{[]string{"install", "--nope"}, "unknown flag: --nope (see ikeward install --help)"},
		{[]string{"uninstall", "--p12", "x.p12"},
			"unknown flag: --p12 (see ikeward uninstall --help)"},
		{[]string{"help", "nope"}, `unknown help topic "nope" (see ikeward help --help)`},
		{[]string{"help", "install", "y"},
			`unknown help topic "install y" (see ikeward help --help)`},
		{[]string{"uninstall", "y"},
			`unknown command "y" for "ikeward uninstall" (see ikeward uninstall --help)`},
		{[]string{"status", "y"},
			`unknown command "y" for "ikeward status" (see ikeward status --help)`},
		{[]string{"status", "--dry-run"},
			"unknown flag: --dry-run (see ikeward status --help)"},
		{[]string{"watchdog", "now"},
			`unknown command "now" for "ikeward watchdog" (see ikeward watchdog --help)`},
		{[]string{"watchdog", "--dry-run"},
			"unknown flag: --dry-run (see ikeward watchdog --help)"},
		{[]string{"updown", "up-client"},
			`unknown command "up-client" for "ikeward updown" (see ikeward updown --help)`},
		{[]string{"updown", "--dry-run"},
			"unknown flag: --dry-run (see ikeward updown --help)"},
		{[]string{"routing", "now"},
			`unknown command "now" for "ikeward routing" (see ikeward routing --help)`},
		{[]string{"routing", "--remove"}, "unknown flag: --remove (see ikeward routing --help)"},
	} {
		for _, fault := range mistakeFaults(test.args, test.want) {
			t.Error(fault)
		}
	}
}

func TestCommandHelp(t *testing.T) {
	for _, test := range []struct {
		args []string
		long string
	}{
		{[]string{"install", "--help"}, installLong},
		{[]string{"help", "install"}, installLong},
		{[]string{"uninstall", "-h"}, uninstallLong},
		{[]string{"status", "--help"}, statusLong},
		{[]string{"help", "status"}, statusLong},
		{[]string{"watchdog", "--help"}, watchdogLong},
		{[]string{"help", "watchdog"}, watchdogLong},
		{[]string{"updown", "--help"}, updownLong},
		{[]string{"help", "updown"}, updownLong},
		{[]string{"routing", "--help"}, routingLong},
		{[]string{"help", "routing"}, routingLong},
	} {
		var out bytes.Buffer
		if err := run(test.args, system{stdout: &out}); err != nil {
			t.Fatalf("%q: %v", test.args, err)
		}
		if !strings.HasPrefix(out.String(), test.long+"\n") {
			t.Errorf("%q: the help does not start with the command's text:\n%s", test.args, out.String())
		}
	}
}

package main

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ikeward/internal/files"
	"github.com/zadykian/ikeward/internal/onoff"
)

// fakeSwitcher is on and off's VPN, which records each call, and fails with err.
type fakeSwitcher struct {
	calls []string
	err   error
}

func (f *fakeSwitcher) On(_ context.Context, timeout time.Duration) error {
	f.calls = append(f.calls, "on "+timeout.String())
	return f.err
}

func (f *fakeSwitcher) Off(_ context.Context, keepFloors bool) error {
	call := "off"
	if keepFloors {
		call += " --keep-floors"
	}
	f.calls = append(f.calls, call)
	return f.err
}

// runOnOff runs ikeward's command line on args, with on and off through vpn, on a macSystem under
// dir, as root where root is true. It returns what the command printed and its error.
func runOnOff(dir string, args []string, vpn *fakeSwitcher, root bool) (string, error) {
	f, err := newMacSystem(dir, "")
	if err != nil {
		return "", err
	}
	if !root {
		f.euid = func() int { return 501 }
	}
	line := commandLine(f.system)
	// darwin's own on and off reach the system: these reach vpn.
	for _, command := range line.Commands() {
		if command.Name() == "on" || command.Name() == "off" {
			line.RemoveCommand(command)
		}
	}
	switches := func(io.Writer) switcher { return vpn }
	line.AddCommand(newOn(f.system, switches), newOff(f.system, switches))
	line.SetArgs(args)
	err = line.Execute()
	return f.out.String(), err
}

// on waits 30 seconds by default, or for --timeout, and off removes the floors but with
// --keep-floors. Each exits 1 where the VPN fails it, and runs only as root.
func TestOnOffCommands(t *testing.T) {
	for _, test := range []struct {
		args []string
		want string
	}{
		{[]string{"on"}, "on " + onoff.DefaultTimeout.String()},
		{[]string{"on", "--timeout", "90s"}, "on 1m30s"},
		{[]string{"off"}, "off"},
		{[]string{"off", "--keep-floors"}, "off --keep-floors"},
	} {
		vpn := &fakeSwitcher{}
		if _, err := runOnOff(t.TempDir(), test.args, vpn, true); err != nil || len(vpn.calls) != 1 ||
			vpn.calls[0] != test.want {
			t.Errorf("%q: %v, called %q, want %q", test.args, err, vpn.calls, test.want)
		}
		vpn = &fakeSwitcher{err: errors.New("status did not pass within 30s")}
		_, err := runOnOff(t.TempDir(), test.args, vpn, true)
		if !errors.Is(err, vpn.err) || exitStatus(err) != 1 {
			t.Errorf("%q: %v, exit status %d; want %v, 1", test.args, err, exitStatus(err), vpn.err)
		}
		vpn = &fakeSwitcher{}
		_, err = runOnOff(t.TempDir(), test.args, vpn, false)
		want := test.args[0] + " changes the system's settings, and must run as root"
		if err == nil || err.Error() != want || exitStatus(err) != 1 || len(vpn.calls) > 0 {
			t.Errorf("%q not as root: %v, called %q; want %q", test.args, err, vpn.calls, want)
		}
	}
}

// uninstall on macOS stops the VPN as off does, with the floors, before it removes the files. Where
// off fails, it removes nothing, and wraps off's error. A dry run stops nothing, and says so.
func TestUninstallMacOS(t *testing.T) {
	boom := errors.New("cannot stop charon: exit status 5")
	for _, test := range []struct {
		name    string
		dryRun  bool
		offErr  error
		calls   []string
		removed bool
		want    string
	}{
		{name: "run", calls: []string{"off"}, removed: true},
		{name: "off fails", offErr: boom, calls: []string{"off"}, want: "uninstall stops the VPN " +
			"as off does, which failed: " + boom.Error()},
		{name: "dry run", dryRun: true, removed: true,
			want: "Would stop the VPN as ikeward off does\n"},
	} {
		vpn := &fakeSwitcher{err: test.offErr}
		var out strings.Builder
		var before []string
		removed := false
		err := uninstallMacOS(context.Background(), &out, test.dryRun, vpn, func() error {
			before, removed = append(before, vpn.calls...), true
			return nil
		})
		if test.offErr != nil {
			if !errors.Is(err, boom) || err.Error() != test.want {
				t.Errorf("%s: %v, want %q", test.name, err, test.want)
			}
		} else if err != nil || out.String() != test.want {
			t.Errorf("%s: %v, printed %q, want %q", test.name, err, out.String(), test.want)
		}
		if !slices.Equal(vpn.calls, test.calls) || removed != test.removed ||
			(removed && !slices.Equal(before, test.calls)) {
			t.Errorf("%s: off %q, removed %v after %q; want off %q, removed %v", test.name, vpn.calls,
				removed, before, test.calls, test.removed)
		}
	}
}

// A timeout that is no duration above 0, or an argument, is a mistake on the command line,
// which exits 2.
func TestOnOffMistakes(t *testing.T) {
	for _, args := range [][]string{{"on", "--timeout", "0s"}, {"on", "--timeout", "30"},
		{"on", "now"}, {"off", "--timeout", "30s"}, {"off", "now"}} {
		vpn := &fakeSwitcher{}
		if _, err := runOnOff(t.TempDir(), args, vpn, true); exitStatus(err) != 2 || len(vpn.calls) > 0 {
			t.Errorf("%q: %v, exit status %d, called %q", args, err, exitStatus(err), vpn.calls)
		}
	}
}

// The help of on, off and uninstall on macOS names the record, the job and the floors, and no
// systemd or table 220.
func TestMacOSOnOffHelp(t *testing.T) {
	for _, command := range []string{"on", "off", "uninstall"} {
		help, err := runOnOff(t.TempDir(), []string{command, "--help"}, &fakeSwitcher{}, true)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"as root", map[string]string{"on": onoff.Record,
			"off": onoff.Record, "uninstall": "ikeward off"}[command]} {
			if !strings.Contains(help, want) {
				t.Errorf("%s's help lacks %q:\n%s", command, want, help)
			}
		}
		for _, linux := range []string{"table 220", files.Link, "systemd", "networkd"} {
			if strings.Contains(help, linux) {
				t.Errorf("%s's help names %q:\n%s", command, linux, help)
			}
		}
	}
}

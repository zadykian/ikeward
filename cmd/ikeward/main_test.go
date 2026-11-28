package main

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zadykian/ikeward/internal/files"
)

func TestVersion(t *testing.T) {
	for _, option := range []string{"--version", "-v"} {
		var out bytes.Buffer
		if err := run([]string{option}, system{stdout: &out}); err != nil {
			t.Fatalf("%s: %v", option, err)
		}
		if got, want := out.String(), "ikeward version dev\n"; got != want {
			t.Errorf("%s printed %q, want %q", option, got, want)
		}
	}
}

// TestBinary builds ikeward, since install.sh will rely on the version that -X main.version
// stamps in, and only main prints an error and exits with its status.
func TestBinary(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "ikeward")
	build := exec.Command("go", "build", "-o", binary, "-ldflags", "-X main.version=1.2.3", ".")
	build.Env = append(build.Environ(), "CGO_ENABLED=0")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, output)
	}

	output, err := exec.Command(binary, "--version").Output()
	if err != nil {
		t.Fatalf("ikeward --version: %v", err)
	}
	if got, want := string(output), "ikeward version 1.2.3\n"; got != want {
		t.Errorf("ikeward --version printed %q, want %q", got, want)
	}

	var stdout, stderr bytes.Buffer
	nope := exec.Command(binary, "--nope")
	nope.Stdout, nope.Stderr = &stdout, &stderr
	var exit *exec.ExitError
	if err := nope.Run(); !errors.As(err, &exit) {
		t.Fatalf("ikeward --nope: %v, want an exit status", err)
	}
	if got := exit.ExitCode(); got != 2 {
		t.Errorf("ikeward --nope: exit status %d, want 2", got)
	}
	if stdout.Len() > 0 {
		t.Errorf("ikeward --nope printed %q to stdout", stdout.String())
	}
	want := "ikeward: unknown flag: --nope (see ikeward --help)\n"
	if got := stderr.String(); got != want {
		t.Errorf("ikeward --nope printed %q to stderr, want %q", got, want)
	}
}

// rootHelp is what the root's help holds on each system: its usage and the version's flag.
var rootHelp = []string{"\n  ikeward [flags]\n", "\n  -v, --version "}

func TestHelp(t *testing.T) {
	for _, args := range [][]string{nil, {"--help"}, {"-h"}} {
		for _, fault := range helpFaults(args, rootHelp) {
			t.Error(fault)
		}
	}
}

// On macOS, the root's help speaks of a Mac, switched by on and off, and not of this server. It
// does not promise that nothing leaves by the uplink: a reboot removes the floors.
func TestMacOSHelp(t *testing.T) {
	var out bytes.Buffer
	if err := run([]string{"--help"}, system{os: files.MacOS, stdout: &out}); err != nil {
		t.Fatal(err)
	}
	if help := out.String(); !strings.HasPrefix(help, macOSRootLong+"\n") ||
		strings.Contains(help, "this server") ||
		!strings.Contains(help, "A reboot removes the floors") {
		t.Errorf("the help does not start with macOS's text, names this server, or leaves out "+
			"that a reboot removes the floors:\n%s", help)
	}
}

// helpFaults runs ikeward with args, and says where what it prints is not the root's help: one
// that starts with the root's text and holds each of wants.
func helpFaults(args, wants []string) []string {
	var out bytes.Buffer
	if err := run(args, system{stdout: &out}); err != nil {
		return []string{fmt.Sprintf("%q: %v", args, err)}
	}
	help := out.String()
	var faults []string
	if !strings.HasPrefix(help, rootLong+"\n") {
		faults = append(faults,
			fmt.Sprintf("%q: the help does not start with the root's text:\n%s", args, help))
	}
	for _, want := range wants {
		if !strings.Contains(help, want) {
			faults = append(faults, fmt.Sprintf("%q: the help has no %q:\n%s", args, want, help))
		}
	}
	return faults
}

func TestMistakes(t *testing.T) {
	for _, test := range []struct {
		args []string
		want string
	}{
		{[]string{"--nope"}, "unknown flag: --nope (see ikeward --help)"},
		{[]string{"-x"}, "unknown shorthand flag: 'x' in -x (see ikeward --help)"},
		{[]string{"nope"}, `unknown command "nope" for "ikeward" (see ikeward --help)`},
		{[]string{"completion"}, `unknown command "completion" for "ikeward" (see ikeward --help)`},
		{[]string{"completion", "bash"},
			`unknown command "completion" for "ikeward" (see ikeward --help)`},
	} {
		for _, fault := range mistakeFaults(test.args, test.want) {
			t.Error(fault)
		}
	}
}

// mistakeFaults runs ikeward with args, a mistake on the command line, and says where it does not
// fail as one: with want, exit status 2, and nothing printed.
func mistakeFaults(args []string, want string) []string {
	var out bytes.Buffer
	err := run(args, system{stdout: &out})
	if err == nil {
		return []string{fmt.Sprintf("%q succeeded, printing %q", args, out.String())}
	}
	var faults []string
	if got := err.Error(); got != want {
		faults = append(faults, fmt.Sprintf("%q: %q, want %q", args, got, want))
	}
	if got := exitStatus(err); got != 2 {
		faults = append(faults, fmt.Sprintf("%q: exit status %d, want 2", args, got))
	}
	if out.Len() > 0 {
		faults = append(faults, fmt.Sprintf("%q printed %q", args, out.String()))
	}
	return faults
}

// Each error has its exit status, and main prints each but a changedError and an offError, which
// are no failures.
func TestExitStatus(t *testing.T) {
	for _, test := range []struct {
		err     error
		status  int
		message string
	}{
		{errors.New("failed"), 1, "ikeward: failed\n"},
		{usageError{errors.New("mistaken"), commandLine(system{})}, 2,
			"ikeward: mistaken (see ikeward --help)\n"},
		{watchdogError{errors.New("cannot restart")}, 3, "ikeward: cannot restart\n"},
		{changedError{}, 4, ""},
		{offError{}, 5, ""},
	} {
		if got := exitStatus(test.err); got != test.status {
			t.Errorf("%v: exit status %d, want %d", test.err, got, test.status)
		}
		if got := message(test.err); got != test.message {
			t.Errorf("%v: main prints %q, want %q", test.err, got, test.message)
		}
	}
}

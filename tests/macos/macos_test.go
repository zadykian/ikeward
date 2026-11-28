// Package macos runs ikeward's commands on CI's macOS runner on arm64, with route(8), launchd and
// Homebrew's charon and swanctl. This one test changes the host it runs on: an ephemeral runner,
// never a person's Mac.
//
// Its tests run only where IKEWARD_MACOS is set, as CI's macos job alone sets it, as root by
// go test -exec sudo. The job installs Homebrew's strongSwan first, and copies the build to
// /usr/local/sbin/ikeward, where install needs it.
package macos

import (
	"fmt"
	"net/netip"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"

	"github.com/zadykian/ikeward/internal/files"
	"github.com/zadykian/ikeward/internal/host"
)

// routeProgram is route(8), which the cases run where RouteTable has no method of their own.
const routeProgram = "/sbin/route"

// TestMain runs the tests where IKEWARD_MACOS is set alone, and on macOS as root alone.
func TestMain(m *testing.M) {
	if os.Getenv("IKEWARD_MACOS") == "" {
		fmt.Println("tests/macos changes the host: CI's macos job runs it, on an ephemeral runner")
		os.Exit(0)
	}
	if runtime.GOOS != "darwin" || os.Geteuid() != 0 {
		fmt.Fprintf(os.Stderr, "tests/macos runs on macOS as root, by go test -exec sudo, not on "+
			"%s as user %d\n", runtime.GOOS, os.Geteuid())
		os.Exit(1)
	}
	os.Exit(m.Run())
}

// lo0 stands for the tunnel's utun, which the runner lacks: every address is lo0's.
type lo0 struct{}

func (lo0) Holding(netip.Addr) (string, bool, error) { return "lo0", true, nil }

// table is macOS's one table, whose routes go through lo0 in the utun's place.
func table() host.RouteTable {
	return host.RouteTable{Runner: host.Commands{}, Utuns: lo0{}}
}

// deleteRoutes is a case's cleanup, which deletes the routes to ps, so that a case that failed
// leaves the next one a clean table. A prefix with no route is no error.
func deleteRoutes(ps ...netip.Prefix) func() {
	return func() {
		for _, p := range ps {
			//nolint:errcheck // Most of ps have no route left, which route(8) reports as an error.
			host.Commands{}.Run(routeProgram, "-n", "delete", "-inet", "-net", p.String())
		}
	}
}

// checkFloor fails unless whether p's own route is a reject is want.
func checkFloor(r host.RouteTable, p netip.Prefix, want bool) error {
	got, err := r.IsFloor(p)
	if err == nil && got != want {
		err = fmt.Errorf("IsFloor(%s) = %t; want %t", p, got, want)
	}
	return err
}

// checkRoutes fails unless whether p goes through lo0, by its own route or its halves', is want.
func checkRoutes(r host.RouteTable, p netip.Prefix, want bool) error {
	got, err := r.Routes(p, "lo0")
	if err == nil && got != want {
		err = fmt.Errorf("Routes(%s, lo0) = %t; want %t", p, got, want)
	}
	return err
}

// ikeward runs files.Binary with args, stdin on its standard input. It returns what it printed on
// both streams, a line that names the run first, and its exit status. It fails where none ran.
func ikeward(stdin string, args ...string) (string, int, error) {
	cmd := exec.Command(files.Binary, args...)
	cmd.Stdin = strings.NewReader(stdin)
	out, err := cmd.CombinedOutput()
	if cmd.ProcessState == nil {
		return "", 0, fmt.Errorf("cannot run ikeward %s: %w", strings.Join(args, " "), err)
	}
	code := cmd.ProcessState.ExitCode()
	return fmt.Sprintf("ikeward %s exited %d:\n%s", strings.Join(args, " "), code, out), code, nil
}

// loadedJob is whether launchd holds charon's job, files.MacOSLabel.
func loadedJob() (bool, error) {
	loaded, err := host.Launchd{Runner: host.Commands{}}.Loaded(files.MacOSLabel)
	if err != nil {
		return false, fmt.Errorf("cannot ask launchd for %s: %w", files.MacOSLabel, err)
	}
	return loaded, nil
}

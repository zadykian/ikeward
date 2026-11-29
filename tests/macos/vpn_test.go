package macos

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ikeward/internal/files"
	"github.com/zadykian/ikeward/internal/host"
	"github.com/zadykian/ikeward/internal/onoff"
	"github.com/zadykian/ikeward/internal/profile/profiletest"
)

// The VPN's values. No server answers at server, a documentation address in the profile's place
// for its name, which install would resolve.
const (
	server, dns, domain = "192.0.2.1", "192.0.2.53", "example.test"
	password            = "test-password"
	// onTimeout is on's --timeout: time to see charon answer before on fails.
	onTimeout = 40 * time.Second
)

// vpnFloor is install's --floor.
var vpnFloor = netip.MustParsePrefix("198.51.100.0/24")

// resolverFile is the names' file that on writes for domain.
var resolverFile = filepath.Join(host.ResolverDir, domain)

// TestVPN installs ikeward, and runs on against no server: charon starts as launchd's job, VICI
// answers and swanctl lists the connection, then on fails by its timeout. off leaves no job,
// floor, names' file or record, and status exits 5. Each step starts where the last one left.
func TestVPN(t *testing.T) {
	t.Cleanup(deleteRoutes(vpnFloor))
	// && runs no step after one that failed.
	_ = t.Run("install", install) && t.Run("on", on) && t.Run("off", off)
}

// install installs ikeward from profiletest's profile, its server an address, with its password
// on standard input.
func install(t *testing.T) {
	dir := t.TempDir()
	issued := profiletest.Files(t, "client", password)
	sswan := bytes.ReplaceAll(issued.SSwan.Data, []byte(profiletest.Server), []byte(server))
	if bytes.Equal(sswan, issued.SSwan.Data) {
		t.Fatalf("the .sswan names no %s", profiletest.Server)
	}
	p12, sswanPath := filepath.Join(dir, issued.P12.Name), filepath.Join(dir, issued.SSwan.Name)
	for path, data := range map[string][]byte{p12: issued.P12.Data, sswanPath: sswan} {
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	out, code, err := ikeward(password+"\n", "install", "--p12", p12, "--sswan", sswanPath,
		"--dns", dns, "--domain", domain, "--floor", vpnFloor.String())
	t.Log(out)
	if err != nil || code != 0 {
		t.Fatalf("install exited %d, %v; want 0", code, err)
	}
	for _, path := range []string{files.MacOSPlist, files.MacOSConf, files.MacOSSettings} {
		if _, err := os.Stat(path); err != nil {
			t.Fatal(err)
		}
	}
}

// on runs ikeward on, and checks the job, VICI and swanctl once it loaded the connection, while it
// waits for status. No server answers, so on fails by its timeout, and keeps the floor.
func on(t *testing.T) {
	cmd := exec.Command(files.Binary, "on", "--timeout", onTimeout.String())
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	lines := make(chan string, 256)
	go func() {
		defer close(lines)
		for s := bufio.NewScanner(stdout); s.Scan(); {
			lines <- s.Text()
		}
	}()
	// No Fatal before Wait, which on's run must reach.
	said, listed, err := follow(lines)
	t.Logf("swanctl --list-conns, while on runs:\n%s", listed)
	if err != nil {
		t.Error(err)
	}
	waitErr := cmd.Wait()
	t.Logf("ikeward on:\n%s\n%s", strings.Join(said, "\n"), stderr.String())
	if code := cmd.ProcessState.ExitCode(); code != 1 {
		t.Fatalf("on exited %d, %v; want 1", code, waitErr)
	}
	if want := "status did not pass within " + onTimeout.String(); !strings.Contains(
		stderr.String(), want) {
		t.Errorf("on's error says no %q", want)
	}
	job, err := loadedJob()
	if err := errors.Join(err, checkFloor(table(), vpnFloor, true)); err != nil {
		t.Fatal(err)
	}
	if job {
		t.Error("launchd holds charon's job after on failed")
	}
}

// follow reads on's lines until on ends, and runs running once on loaded the connection. It
// returns the lines, swanctl's list, and what failed.
func follow(lines <-chan string) ([]string, string, error) {
	loaded := "Loaded the connection " + files.Connection
	var said []string
	listed, err := "", fmt.Errorf("on printed no line %q", loaded)
	for line := range lines {
		said = append(said, line)
		if line == loaded {
			listed, err = running()
		}
	}
	return said, listed, err
}

// running checks, while on waits for status, that launchd holds charon's job, that charon answers
// on VICI, that swanctl lists the connection, and that the floor stands. It returns swanctl's list.
func running() (string, error) {
	var errs []error
	if job, err := loadedJob(); err != nil || !job {
		errs = append(errs, errors.Join(fmt.Errorf("launchd holds no job %s", files.MacOSLabel), err))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := (host.VICI{Socket: host.VICISocket}).Answers(ctx); err != nil {
		errs = append(errs, fmt.Errorf("charon does not answer on %s: %w", host.VICISocket, err))
	}
	listed, err := host.Commands{}.Run(onoff.Swanctl, "--list-conns")
	if err != nil || !strings.Contains(listed, files.Connection+":") {
		errs = append(errs, errors.Join(fmt.Errorf("swanctl --list-conns names no connection %s",
			files.Connection), err))
	}
	return listed, errors.Join(append(errs, checkFloor(table(), vpnFloor, true))...)
}

// off runs ikeward off, which leaves no job, floor, names' file or record, then status, which
// exits 5.
func off(t *testing.T) {
	out, code, err := ikeward("", "off")
	t.Log(out)
	if err != nil || code != 0 {
		t.Fatalf("off exited %d, %v; want 0", code, err)
	}
	job, err := loadedJob()
	if err := errors.Join(err, checkFloor(table(), vpnFloor, false)); err != nil {
		t.Error(err)
	}
	if job {
		t.Error("launchd holds charon's job after off")
	}
	for _, path := range []string{resolverFile, onoff.Record} {
		if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("off left %s: %v", path, err)
		}
	}
	out, code, err = ikeward("", "status")
	t.Log(out)
	if err != nil || code != 5 {
		t.Errorf("status exited %d, %v after off; want 5", code, err)
	}
}

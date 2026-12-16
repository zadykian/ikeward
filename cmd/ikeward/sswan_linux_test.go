package main

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ikeward/internal/host"
)

// install reads the key from the .sswan alone, and writes what it writes with the .p12 beside it.
func TestInstallSSwanAlone(t *testing.T) {
	dir := writeProfile(t, "secret")
	both, alone := newFakeSystem(t, "secret\n"), newFakeSystem(t, "secret\n")
	if err := run(installArgs(dir), both.system); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, "client.p12")); err != nil {
		t.Fatal(err)
	}
	if err := run(installWith(sswanArgs(dir)), alone.system); err != nil {
		t.Fatal(err)
	}
	if got := alone.installed(t); !slices.Equal(got, allFiles) {
		t.Fatalf("install wrote %q, want %q", got, allFiles)
	}
	for _, path := range allFiles {
		want, _, err := host.Root(both.root).Read(path)
		if err != nil {
			t.Fatal(err)
		}
		if got, _, err := host.Root(alone.root).Read(path); err != nil || !bytes.Equal(got, want) {
			t.Errorf("%s is not what the .p12 gives, or cannot be read: %v", path, err)
		}
	}
	want := "from client.sswan's local.p12, which has a password\n"
	if got := alone.out.String(); !strings.Contains(got, want) {
		t.Errorf("the output lacks %q:\n%s", want, got)
	}
}

// An empty --p12, as a script's unset variable gives, counts as none: install reads the .sswan's.
func TestInstallEmptyP12(t *testing.T) {
	f := newFakeSystem(t, "")
	args := append([]string{"--p12", ""}, sswanArgs(writeProfile(t, ""))...)
	if err := run(installWith(args), f.system); err != nil {
		t.Fatal(err)
	}
	if want := "from client.sswan's local.p12, "; !strings.Contains(f.out.String(), want) {
		t.Errorf("the output lacks %q:\n%s", want, f.out.String())
	}
}

// install's usage on Linux asks for the .sswan, and shows the .p12 as optional.
func TestInstallUsage(t *testing.T) {
	var out bytes.Buffer
	if err := run([]string{"install", "--help"}, system{stdout: &out}); err != nil {
		t.Fatal(err)
	}
	if want := "ikeward install --sswan FILE [--p12 FILE] "; !strings.Contains(out.String(), want) {
		t.Errorf("the help lacks %q:\n%s", want, out.String())
	}
}

// Where a .sswan given alone holds no local.p12, install fails, names both that and --p12, and
// writes nothing.
func TestInstallKeyless(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "client.sswan"), []byte(`{"type": "ikev2-cert",
		"remote": {"addr": "vpn.example.org"}, "ike-proposal": "aes256-sha256-modp2048",
		"esp-proposal": "aes128gcm16"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	f := newFakeSystem(t, "")
	err := run(installWith(sswanArgs(dir)), f.system)
	want := "client.sswan holds no local.p12, and no .p12 was given: give one by --p12 FILE"
	if err == nil || err.Error() != want || exitStatus(err) != 1 {
		t.Errorf("%v, want %s, and exit status 1", err, want)
	}
	if got := f.installed(t); len(got) > 0 {
		t.Errorf("wrote %q", got)
	}
}

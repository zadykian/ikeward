package main

import (
	"strings"
	"testing"

	"github.com/zadykian/ikeward/internal/files"
	"github.com/zadykian/ikeward/internal/host"
	"github.com/zadykian/ikeward/internal/install"
)

// macOSArgs are install's arguments on macOS with the profile's files in dir, then more: the
// remote network's values but the floors, which more gives.
func macOSArgs(dir string, more ...string) []string {
	args := append([]string{"install"}, profileArgs(dir)...)
	return append(append(args, "--dns", "192.0.2.10", "--domain", "example.test"), more...)
}

// macOS's install writes macOS's files, the settings and the record, and starts nothing: it runs
// no command. The .p12's password comes from standard input.
func TestMacOSInstallCommand(t *testing.T) {
	f, err := newMacSystem(t.TempDir(), "secret\n")
	if err != nil {
		t.Fatal(err)
	}
	if err := run(macOSArgs(writeProfile(t, "secret"), "--floor", "10.88.0.0/16"),
		f.system); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{files.MacOSConf, files.MacOSOpenSSL, files.MacOSPlist,
		files.MacOSSettings, install.MacOSRecord, files.MacOSSwanctl + "/private/client-key.pem"} {
		if _, _, err := host.Root(f.root).Read(path); err != nil {
			t.Errorf("install wrote no %s: %v", path, err)
		}
	}
	settings, _, err := host.Root(f.root).Read(files.MacOSSettings)
	if err != nil || !strings.Contains(string(settings), "floor 10.88.0.0/16\n") {
		t.Errorf("the settings hold %q, %v", settings, err)
	}
	if len(f.ran.commands) > 0 {
		t.Errorf("install ran %q", f.ran.commands)
	}
	for _, want := range []string{"Created directory /etc/ikeward, mode 0700\n",
		"Created " + install.MacOSRecord + "\n"} {
		if !strings.Contains(f.out.String(), want) {
			t.Errorf("the output lacks %q:\n%s", want, f.out.String())
		}
	}
}

// macOS's install takes the .sswan alone, and reads the key from it.
func TestMacOSInstallSSwanAlone(t *testing.T) {
	f, err := newMacSystem(t.TempDir(), "secret\n")
	if err != nil {
		t.Fatal(err)
	}
	args := append([]string{"install"}, sswanArgs(writeProfile(t, "secret"))...)
	if err := run(append(args, "--dns", "192.0.2.10", "--domain", "example.test", "--floor",
		"10.88.0.0/16"), f.system); err != nil {
		t.Fatal(err)
	}
	key := files.MacOSSwanctl + "/private/client-key.pem"
	if _, _, err := host.Root(f.root).Read(key); err != nil {
		t.Errorf("install wrote no %s: %v", key, err)
	}
	want := "from client.sswan's local.p12, which has a password\n"
	if got := f.out.String(); !strings.Contains(got, want) {
		t.Errorf("the output lacks %q:\n%s", want, got)
	}
}

// macOS's install takes at least one --floor, and refuses a /32, as a mistake on the command
// line. It writes nothing then.
func TestMacOSInstallFloors(t *testing.T) {
	dir := writeProfile(t, "")
	for _, test := range []struct {
		more []string
		want string
	}{
		{nil, "install needs --floor CIDR on macOS, which routes a grant inside a floor alone"},
		{[]string{"--floor", "10.88.0.0/16", "--floor", "192.0.2.77/32"},
			"--floor 192.0.2.77/32: a /32 has no halves in macOS's one table, so a grant's " +
				"route would replace it: give its /31, 192.0.2.76/31"},
	} {
		f, err := newMacSystem(t.TempDir(), "")
		if err != nil {
			t.Fatal(err)
		}
		err = run(macOSArgs(dir, test.more...), f.system)
		want := test.want + " (see ikeward install --help)"
		if err == nil || err.Error() != want || exitStatus(err) != 2 {
			t.Errorf("%q: %v, want %q, exit status 2", test.more, err, want)
		}
		if _, _, err := host.Root(f.root).Read(files.MacOSSettings); err == nil {
			t.Errorf("%q: install wrote the settings", test.more)
		}
	}
}

// Without Homebrew's charon, install fails and names what to run.
func TestMacOSInstallNeedsStrongSwan(t *testing.T) {
	f, err := newMacSystem(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	if err := host.Root(f.root).Remove(files.MacOSCharon); err != nil {
		t.Fatal(err)
	}
	err = run(macOSArgs(writeProfile(t, ""), "--floor", "10.88.0.0/16"), f.system)
	if err == nil || !strings.HasSuffix(err.Error(), "by brew install strongswan") ||
		exitStatus(err) != 1 {
		t.Errorf("install returns %v, want brew install strongswan named, exit status 1", err)
	}
}

// install refuses to run as another program than files.Binary, which strongSwan runs.
func TestMacOSInstallAsBinary(t *testing.T) {
	f, err := newMacSystem(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	f.runsAs = func(string) (string, bool, error) { return "/tmp/ikeward", false, nil }
	err = run(macOSArgs(writeProfile(t, ""), "--floor", "10.88.0.0/16"), f.system)
	want := "install must run as " + files.Binary + ", which strongSwan runs as the tunnel " +
		"goes up or down, not as /tmp/ikeward"
	if err == nil || err.Error() != want {
		t.Errorf("install returns %v, want %q", err, want)
	}
}

// macOS's help says what install does there: Homebrew's strongSwan, the floors it needs, and no
// step of Linux's.
func TestMacOSInstallHelp(t *testing.T) {
	f, err := newMacSystem(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"install", "--help"}, f.system); err != nil {
		t.Fatal(err)
	}
	help := f.out.String()
	for _, want := range []string{"[--p12 FILE]", "--floor CIDR...", "brew install strongswan",
		files.MacOSSettings} {
		if !strings.Contains(help, want) {
			t.Errorf("the help lacks %q:\n%s", want, help)
		}
	}
	for _, linux := range []string{"apt-get", "systemd", "networkd", files.SettingsFile} {
		if strings.Contains(help, linux) {
			t.Errorf("the help names %q:\n%s", linux, help)
		}
	}
	if len(f.ran.commands) > 0 {
		t.Errorf("the help ran %q", f.ran.commands)
	}
}

package installer

import (
	"os"
	"slices"
	"strings"
	"testing"
)

// The installer finds the latest release, then downloads its ikeward.sha256 and the binary for
// this machine by its tag. It checks the binary, runs it for its version and installs it, in sh and
// in bash.
func TestInstall(t *testing.T) {
	t.Parallel()
	for _, shell := range []string{"sh", "bash"} {
		t.Run(shell, func(t *testing.T) {
			t.Parallel()
			in := newInstaller(t)
			in.publish(t, "latest", "0.2.0")
			got := in.run(t, shell, installScript(t), nil)
			want := result{stdout: "installed ikeward version 0.2.0 as " + in.dir + "/ikeward\n"}
			if got != want {
				t.Fatalf("got %+v, want %+v", got, want)
			}
			checkInstalled(t, in.dir, fakeBinary("0.2.0", "linux-amd64"))
			wantAsked := append([]string{askedLatest}, downloads("v0.2.0", in.dir)...)
			if asked := in.asked(t); !slices.Equal(asked, wantAsked) {
				t.Errorf("curl was asked for\n%s\nwant\n%s", strings.Join(asked, "\n"),
					strings.Join(wantAsked, "\n"))
			}
		})
	}
}

// Run again, the installer replaces the ikeward it installed with the latest release's.
func TestInstallAgain(t *testing.T) {
	t.Parallel()
	in := newInstaller(t)
	in.publish(t, "latest", "0.2.0")
	if got := in.run(t, "sh", installScript(t), nil); got.code != 0 {
		t.Fatalf("the first install: %+v", got)
	}
	in.publish(t, "latest", "0.3.0")
	got := in.run(t, "sh", installScript(t), nil)
	want := result{stdout: "installed ikeward version 0.3.0 as " + in.dir + "/ikeward\n"}
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	checkInstalled(t, in.dir, fakeBinary("0.3.0", "linux-amd64"))
}

// The binary is the one for the machine's system and processor: Linux on either, or macOS on
// arm64. Another system, or another processor, is refused before curl runs.
func TestInstallPlatforms(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		system, machine   string
		platform, refusal string
	}{
		{"Linux", "x86_64", "linux-amd64", ""},
		{"Linux", "amd64", "linux-amd64", ""},
		{"Linux", "aarch64", "linux-arm64", ""},
		{"Linux", "arm64", "linux-arm64", ""},
		{"Darwin", "arm64", "darwin-arm64", ""},
		{"Darwin", "x86_64", "", "ikeward is released for macOS on arm64 alone, not x86_64"},
		{"FreeBSD", "amd64", "", "ikeward is released for Linux and macOS, not FreeBSD"},
		{"Linux", "riscv64", "", "ikeward is released for x86_64 and aarch64, not riscv64"},
	} {
		t.Run(test.system+" "+test.machine, func(t *testing.T) {
			t.Parallel()
			in := newInstaller(t)
			in.publish(t, "latest", "0.2.0")
			got := in.run(t, "sh", installScript(t), map[string]string{
				"FAKE_UNAME_S": test.system, "FAKE_UNAME_M": test.machine,
			})
			if test.refusal != "" {
				if want := (result{1, "", "install.sh: " + test.refusal + "\n"}); got != want {
					t.Errorf("got %+v, want %+v", got, want)
				}
				checkNothing(t, in)
				return
			}
			if got.code != 0 {
				t.Fatalf("got %+v", got)
			}
			checkInstalled(t, in.dir, fakeBinary("0.2.0", test.platform))
		})
	}
}

// Where the PATH holds no sha256sum, as on macOS, shasum takes the checksum.
func TestInstallShasum(t *testing.T) {
	t.Parallel()
	in := newInstaller(t)
	if !in.has("shasum") {
		t.Skip("shasum is not installed")
	}
	if in.has("sha256sum") {
		in.remove(t, "sha256sum")
	}
	in.publish(t, "latest", "0.2.0")
	got := in.run(t, "sh", installScript(t), map[string]string{
		"FAKE_UNAME_S": "Darwin", "FAKE_UNAME_M": "arm64",
	})
	want := result{stdout: "installed ikeward version 0.2.0 as " + in.dir + "/ikeward\n"}
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	checkInstalled(t, in.dir, fakeBinary("0.2.0", "darwin-arm64"))
}

// Only root may install ikeward, which runs as root: any other user is refused before curl runs.
func TestInstallRoot(t *testing.T) {
	t.Parallel()
	in := newInstaller(t)
	in.publish(t, "latest", "0.2.0")
	got := in.run(t, "sh", installScript(t), map[string]string{"FAKE_UID": "1000"})
	refusal := "install.sh: ikeward installs and runs as root: run install.sh as root\n"
	if want := (result{1, "", refusal}); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
	checkNothing(t, in)
}

// Without IKEWARD_INSTALL_DIR, ikeward goes in /usr/local/sbin. A mkdir, mktemp and mv that fail,
// and a curl that writes only into the test's directory, keep the installer out of the host's.
func TestInstallDefaultDir(t *testing.T) {
	t.Parallel()
	in := newInstaller(t)
	in.publish(t, "latest", "0.2.0")
	for _, name := range hostWriters {
		in.fake(t, name, fakeRefuse)
	}
	got := in.run(t, "sh", installScript(t), map[string]string{"IKEWARD_INSTALL_DIR": ""})
	if want := (result{1, "", "install.sh: cannot create /usr/local/sbin\n"}); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if refused, want := in.refused(t), []string{"mkdir -p /usr/local/sbin"}; !slices.Equal(
		refused, want) {
		t.Errorf("the installer ran %q, want %q", refused, want)
	}
	want := []string{askedLatest, downloads("v0.2.0", in.dir)[0]}
	if asked := in.asked(t); !slices.Equal(asked, want) {
		t.Errorf("curl was asked for %q, want %q", asked, want)
	}
}

// IKEWARD_RELEASES_URL stands in for GitHub's releases, over HTTP too, as CI's release job serves a
// build on localhost. The installer finds the latest release there, or takes IKEWARD_VERSION's.
func TestInstallReleasesURL(t *testing.T) {
	t.Parallel()
	const served = "http://127.0.0.1:8000/releases"
	for version, asked := range map[string][]string{
		"":      {served + "/latest > /dev/null"},
		"0.1.0": nil,
	} {
		t.Run("version "+version, func(t *testing.T) {
			t.Parallel()
			in := newInstaller(t)
			in.publish(t, "latest", "0.1.0")
			got := in.run(t, "sh", installScript(t), map[string]string{
				"IKEWARD_RELEASES_URL": served, "FAKE_SERVED": served,
				"IKEWARD_VERSION": version,
			})
			want := result{stdout: "installed ikeward version 0.1.0 as " + in.dir + "/ikeward\n"}
			if got != want {
				t.Fatalf("got %+v, want %+v", got, want)
			}
			asked = append(asked, served+"/download/v0.1.0/ikeward.sha256 > -",
				served+"/download/v0.1.0/ikeward-linux-amd64 > "+in.dir+"/.ikeward.XXXXXX")
			if got := in.asked(t); !slices.Equal(got, asked) {
				t.Errorf("curl was asked for\n%s\nwant\n%s", strings.Join(got, "\n"),
					strings.Join(asked, "\n"))
			}
		})
	}
}

// An https:// IKEWARD_RELEASES_URL is fetched over HTTPS alone, as GitHub's are. Only an http://
// one takes HTTP, so that a mirror's redirect to HTTP is never followed.
func TestInstallReleasesHTTPS(t *testing.T) {
	t.Parallel()
	const served = "https://mirror.example.test/releases"
	in := newInstaller(t)
	in.publish(t, "latest", "0.1.0")
	got := in.run(t, "sh", installScript(t), map[string]string{
		"IKEWARD_RELEASES_URL": served, "FAKE_SERVED": served, "IKEWARD_VERSION": "0.1.0",
	})
	want := result{stdout: "installed ikeward version 0.1.0 as " + in.dir + "/ikeward\n"}
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

// The installer runs the system's tools alone, whatever PATH it gets. Under sudo on a Mac, PATH
// puts Homebrew's files first, which a user may write and root would run. With no IKEWARD_PATH,
// a uname on the PATH never runs.
func TestInstallPath(t *testing.T) {
	t.Parallel()
	in := newInstaller(t)
	in.fake(t, "uname", fakeRefuse)
	got := in.run(t, "sh", installScript(t), map[string]string{
		"IKEWARD_PATH": "", "IKEWARD_VERSION": "0.0.1",
	})
	refusal := "install.sh: ikeward 0.0.1 was never released: 0.1.0 is the first\n"
	if want := (result{1, "", refusal}); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if refused := in.refused(t); len(refused) != 0 {
		t.Errorf("the installer ran %q from its PATH", refused)
	}
}

// ikeward runs as root from its directory, so one that a group or others may write is refused, as
// Homebrew leaves /usr/local/sbin on an Intel Mac. The ikeward there stays.
func TestInstallDirWritable(t *testing.T) {
	t.Parallel()
	for _, mode := range []os.FileMode{0o775, 0o757} {
		t.Run(mode.String(), func(t *testing.T) {
			t.Parallel()
			in := newInstaller(t)
			in.publish(t, "latest", "0.2.0")
			old := fakeBinary("0.2.0", "linux-amd64")
			if got := in.run(t, "sh", installScript(t), nil); got.code != 0 {
				t.Fatalf("the first install: %+v", got)
			}
			if err := os.Chmod(in.dir, mode); err != nil {
				t.Fatal(err)
			}
			in.publish(t, "latest", "0.3.0")
			got := in.run(t, "sh", installScript(t), nil)
			refusal := "install.sh: " + in.dir +
				" is writable by its group or others: ikeward runs as root from it\n"
			if want := (result{1, "", refusal}); got != want {
				t.Errorf("got %+v, want %+v", got, want)
			}
			checkInstalled(t, in.dir, old)
		})
	}
}

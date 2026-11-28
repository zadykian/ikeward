package files

import (
	"bytes"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
)

// macOSFile returns the file at path among macOS's files for the issued profile.
func macOSFile(path string) (File, error) {
	files, err := Generate(MacOS, profiles["issued"], testSettings)
	if err != nil {
		return File{}, err
	}
	i := slices.IndexFunc(files, func(f File) bool { return f.Path == path })
	if i < 0 {
		return File{}, fmt.Errorf("Generate(MacOS) returns no %s", path)
	}
	return files[i], nil
}

// macOS's files are root's own, under MacOSDir: neither in /opt/homebrew/etc, the user's, nor in
// /Library/LaunchDaemons, which launchd loads at boot. SettingsFile alone lies elsewhere.
func TestMacOSPaths(t *testing.T) {
	files, err := Generate(MacOS, profiles["issued"], testSettings)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if !strings.HasPrefix(f.Path, MacOSDir+"/") && f.Path != SettingsFile {
			t.Errorf("%s lies outside %s", f.Path, MacOSDir)
		}
	}
}

// strongswan.conf is whole, as charon and swanctl read no other: it holds these settings alone.
func TestMacOSConf(t *testing.T) {
	socket := "unix://" + MacOSSocket
	want := map[string]string{
		"charon.port":                    "0",
		"charon.port_nat_t":              "0",
		"charon.install_routes":          "no",
		"charon.retry_initiate_interval": "30s",
		"charon.plugins.vici.socket":     socket,
		"swanctl.socket":                 socket,
	}
	f, err := macOSFile(MacOSConf)
	if err != nil {
		t.Fatal(err)
	}
	got := settings(t, f)
	load := got["charon.load"]
	delete(got, "charon.load")
	if !maps.Equal(got, want) {
		t.Errorf("%s holds %v, want %v", MacOSConf, got, want)
	}
	plugins := strings.Fields(load)
	for _, name := range []string{"vici", "updown", "openssl"} {
		if !slices.Contains(plugins, name) {
			t.Errorf("charon.load is %q, which lacks %s", load, name)
		}
	}
	for _, name := range []string{"stroke", "osx-attr"} {
		if slices.Contains(plugins, name) {
			t.Errorf("charon.load is %q, which holds %s", load, name)
		}
	}
}

// swanctl reads SWANCTL_DIR's swanctl.conf alone, which includes the connection's directory.
func TestMacOSSwanctl(t *testing.T) {
	path := MacOSSwanctl + "/swanctl.conf"
	f, err := macOSFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if want := header + "\ninclude conf.d/*.conf\n"; string(f.Data) != want {
		t.Errorf("%s is %q, want %q", path, f.Data, want)
	}
}

// macOS's connection is Linux's without the interface ID, for each profile: the same peers, CA,
// proposals, retries and close_action.
func TestMacOSConnection(t *testing.T) {
	child := "connections." + Connection + ".children." + Connection + "."
	for name, p := range profiles {
		linux, err := Generate(Linux, p, testSettings)
		if err != nil {
			t.Fatal(err)
		}
		macOS, err := Generate(MacOS, p, testSettings)
		if err != nil {
			t.Fatal(err)
		}
		want := settings(t, linux[0])
		delete(want, child+"if_id_in")
		delete(want, child+"if_id_out")
		path := MacOSSwanctl + "/conf.d/" + Connection + ".conf"
		i := slices.IndexFunc(macOS, func(f File) bool { return f.Path == path })
		if i < 0 {
			t.Fatalf("%s: Generate(MacOS) returns no %s", name, path)
		}
		if got := settings(t, macOS[i]); !maps.Equal(got, want) {
			t.Errorf("%s: %s holds %v, want %v", name, path, got, want)
		}
	}
}

// No file of strongSwan's on macOS names Linux's link or the watchdog, which macOS lacks.
// SettingsFile is Linux's.
func TestMacOSNamesNoLinux(t *testing.T) {
	files, err := Generate(MacOS, profiles["options"], testSettings)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files[:len(files)-1] {
		for _, word := range []string{Link, "watchdog", "systemd", "networkd"} {
			if bytes.Contains(bytes.ToLower(f.Data), []byte(word)) {
				t.Errorf("%s names %s:\n%s", f.Path, word, f.Data)
			}
		}
	}
}

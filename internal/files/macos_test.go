package files

import (
	"bytes"
	"encoding/xml"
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
// /Library/LaunchDaemons, which launchd loads at boot. The settings lie under MacOSRecords, which
// macOS's /var/db holds in place of Linux's /var/lib.
func TestMacOSPaths(t *testing.T) {
	files, err := Generate(MacOS, profiles["issued"], testSettings)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		dir := MacOSDir
		if f.Path == MacOSSettings {
			dir = MacOSRecords
		}
		if !strings.HasPrefix(f.Path, dir+"/") {
			t.Errorf("%s lies outside %s", f.Path, dir)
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
		"charon.retransmit_timeout":      "2",
		"charon.retransmit_base":         "1.4",
		"charon.retransmit_tries":        "4",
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
	for _, name := range []string{"vici", "updown", "openssl", "kernel-pfkey", "kernel-pfroute"} {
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

// openssl.cnf sets nothing: OpenSSL reads it in place of Homebrew's, and only a comment is in it.
func TestMacOSOpenSSL(t *testing.T) {
	f, err := macOSFile(MacOSOpenSSL)
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.SplitSeq(string(f.Data), "\n") {
		if line != "" && !strings.HasPrefix(line, "#") {
			t.Errorf("%s holds %q, which is no comment", f.Path, line)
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

// No file on macOS names Linux's link or the watchdog, which macOS lacks, nor Linux's records.
func TestMacOSNamesNoLinux(t *testing.T) {
	files, err := Generate(MacOS, profiles["options"], testSettings)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		for _, word := range []string{Link, "watchdog", "systemd", "networkd", "/var/lib"} {
			if bytes.Contains(bytes.ToLower(f.Data), []byte(word)) {
				t.Errorf("%s names %s:\n%s", f.Path, word, f.Data)
			}
		}
	}
}

// launchd's job runs Homebrew's charon by its opt link with ikeward's strongswan.conf, as it
// loads, and never again by itself.
func TestMacOSPlist(t *testing.T) {
	want := map[string]string{
		"Label":                                MacOSLabel,
		"ProgramArguments":                     MacOSCharon,
		"EnvironmentVariables.STRONGSWAN_CONF": MacOSConf,
		"EnvironmentVariables.OPENSSL_CONF":    MacOSOpenSSL,
		"RunAtLoad":                            "true",
	}
	f, err := macOSFile(MacOSPlist)
	if err != nil {
		t.Fatal(err)
	}
	var root struct {
		Dict node `xml:"dict"`
	}
	if err := xml.Unmarshal(f.Data, &root); err != nil {
		t.Fatalf("%s: %v", f.Path, err)
	}
	got := map[string]string{}
	if err := root.Dict.read("", got); err != nil {
		t.Fatalf("%s: %v", f.Path, err)
	}
	if !maps.Equal(got, want) {
		t.Errorf("%s holds %v, want %v", MacOSPlist, got, want)
	}
}

// node is an element of a property list, with its text and the elements in it.
type node struct {
	XMLName xml.Name
	Text    string `xml:",chardata"`
	Nodes   []node `xml:",any"`
}

// read reads n, a dict, into each value by its keys' dotted path after prefix: a string's text,
// true or false, and an array's strings joined by spaces. Another element is an error.
func (n node) read(prefix string, values map[string]string) error {
	if len(n.Nodes)%2 != 0 {
		return fmt.Errorf("%s: a key without its value", prefix)
	}
	for i := 0; i < len(n.Nodes); i += 2 {
		key, value := n.Nodes[i], n.Nodes[i+1]
		if key.XMLName.Local != "key" {
			return fmt.Errorf("%s: a %s where a key goes", prefix, key.XMLName.Local)
		}
		path := prefix + key.Text
		switch value.XMLName.Local {
		case "string":
			values[path] = value.Text
		case "true", "false":
			values[path] = value.XMLName.Local
		case "array":
			var texts []string
			for _, item := range value.Nodes {
				texts = append(texts, item.Text)
			}
			values[path] = strings.Join(texts, " ")
		case "dict":
			if err := value.read(path+".", values); err != nil {
				return err
			}
		default:
			return fmt.Errorf("%s: a %s, which ikeward's job has none of", path, value.XMLName.Local)
		}
	}
	return nil
}

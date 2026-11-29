package host

import (
	"errors"
	"io/fs"
	"net/netip"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// The remote network's resolver, another, and the file ikeward writes for a domain with the first.
var (
	resolver, another = netip.MustParseAddr("192.0.2.53"), netip.MustParseAddr("198.51.100.53")
	ours              = "# Written by ikeward, which removes it at off.\nnameserver 192.0.2.53\n"
)

// Set writes a domain's file, 0644 and marked as ikeward's, under a directory it makes, and again
// where its mode or resolver changed. Read reads it back, and Remove removes it.
func TestResolverFiles(t *testing.T) {
	dir := t.TempDir()
	files := ResolverFiles{Files: Root(dir)}
	if set, err := files.Set("example.test", resolver); !set || err != nil {
		t.Fatalf("Set: %v, %v; want it set", set, err)
	}
	name := filepath.Join(dir, ResolverDir, "example.test")
	checkFile(t, name, ours, 0o644)
	got, err := files.Read("example.test")
	want := ResolverFile{Ours: true, Nameservers: []netip.Addr{resolver}}
	if !reflect.DeepEqual(got, want) || err != nil || !got.Names(resolver) || got.Names(another) {
		t.Errorf("Read: %+v, %v; want %+v, which names %s alone", got, err, want, resolver)
	}
	if err := os.Chmod(name, 0o600); err != nil {
		t.Fatal(err)
	}
	if set, err := files.Set("example.test", resolver); !set || err != nil {
		t.Errorf("Set again: %v, %v; want it set", set, err)
	}
	checkFile(t, name, ours, 0o644)
	if set, err := files.Set("example.test", another); !set || err != nil {
		t.Errorf("Set to another: %v, %v; want it set", set, err)
	}
	checkFile(t, name, "# Written by ikeward, which removes it at off.\nnameserver 198.51.100.53\n",
		0o644)
	if removed, err := files.Remove("example.test"); !removed || err != nil {
		t.Errorf("Remove: %v, %v; want it removed", removed, err)
	}
	if _, err := os.Stat(name); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Remove left %s: %v", name, err)
	}
	if removed, err := files.Remove("example.test"); removed || err != nil {
		t.Errorf("Remove of none: %v, %v; want nothing removed", removed, err)
	}
	if _, err := files.Read("example.test"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Read of none: %v, want fs.ErrNotExist", err)
	}
}

// A file that ikeward did not write stays unchanged, and names the resolver where a nameserver line
// gives it.
func TestResolverFilesOfAnother(t *testing.T) {
	dir := t.TempDir()
	files := ResolverFiles{Files: Root(dir)}
	mine := "# the VPN's names\nnameserver 198.51.100.53\nnameserver 192.0.2.53\nport 53\n"
	if err := Root(dir).Write("/etc/resolver/example.test", []byte(mine), 0o600); err != nil {
		t.Fatal(err)
	}
	if set, err := files.Set("example.test", resolver); set || err != nil {
		t.Errorf("Set: %v, %v; want the file left", set, err)
	}
	if removed, err := files.Remove("example.test"); removed || err != nil {
		t.Errorf("Remove: %v, %v; want the file left", removed, err)
	}
	checkFile(t, filepath.Join(dir, ResolverDir, "example.test"), mine, 0o600)
	got, err := files.Read("example.test")
	want := ResolverFile{Nameservers: []netip.Addr{another, resolver}}
	if !reflect.DeepEqual(got, want) || err != nil || !got.Names(resolver) {
		t.Errorf("Read: %+v, %v; want %+v, which names %s", got, err, want, resolver)
	}
}

// A domain that is no file's name in the directory is refused, and nothing is written.
func TestResolverFilesRefused(t *testing.T) {
	dir := t.TempDir()
	files := ResolverFiles{Files: Root(dir)}
	for _, domain := range []string{"", ".", "..", "../hosts", "example.test/x"} {
		want := "the domain " + `"` + domain + `"` + " is no file's name in /etc/resolver"
		if _, err := files.Set(domain, resolver); errorText(err) != want {
			t.Errorf("Set(%q): %v, want %s", domain, err, want)
		}
		if _, err := files.Remove(domain); errorText(err) != want {
			t.Errorf("Remove(%q): %v, want %s", domain, err, want)
		}
		if _, err := files.Read(domain); errorText(err) != want {
			t.Errorf("Read(%q): %v, want %s", domain, err, want)
		}
	}
	if entries, err := os.ReadDir(dir); len(entries) != 0 || err != nil {
		t.Errorf("wrote %v, %v; want nothing", entries, err)
	}
}

// Set and Remove fail where the file cannot be read, and say which.
func TestResolverFilesErrors(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ResolverDir, "example.test"), 0o755); err != nil {
		t.Fatal(err)
	}
	files := ResolverFiles{Files: Root(dir)}
	want := "/etc/resolver/example.test: not a regular file"
	if _, err := files.Set("example.test", resolver); errorText(err) != want {
		t.Errorf("Set: %v, want %s", err, want)
	}
	if _, err := files.Remove("example.test"); errorText(err) != want {
		t.Errorf("Remove: %v, want %s", err, want)
	}
	if _, err := files.Read("example.test"); errorText(err) != want || errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Read: %v, want %s", err, want)
	}
}

// Sends says whether a domain's file names the resolver, and whether ikeward wrote it, as status
// reads them. No file is neither, and no error.
func TestResolverFilesSends(t *testing.T) {
	dir := t.TempDir()
	files := ResolverFiles{Files: Root(dir)}
	if _, err := files.Set("example.test", resolver); err != nil {
		t.Fatal(err)
	}
	theirs := filepath.Join(dir, ResolverDir, "other.test")
	if err := os.WriteFile(theirs, []byte("nameserver 192.0.2.53\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		domain      string
		dns         netip.Addr
		sends, ours bool
	}{
		{"example.test", resolver, true, true},
		{"example.test", another, false, true},
		{"other.test", resolver, true, false},
		{"none.test", resolver, false, false},
	} {
		sends, ours, err := files.Sends(test.domain, test.dns)
		if sends != test.sends || ours != test.ours || err != nil {
			t.Errorf("Sends(%s, %s) = %v, %v, %v; want %v, %v", test.domain, test.dns, sends,
				ours, err, test.sends, test.ours)
		}
	}
	if _, _, err := files.Sends("..", resolver); err == nil {
		t.Error("Sends takes .. as a domain")
	}
}

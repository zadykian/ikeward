package host

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// Mkdir gives a new directory its mode whatever the umask, and Write leaves that mode, though its
// file is 0644. A missing parent gets 0755.
func TestRootMkdirNew(t *testing.T) {
	umask := syscall.Umask(0o077)
	t.Cleanup(func() { syscall.Umask(umask) })
	dir := t.TempDir()
	root := Root(dir)
	if err := root.Mkdir("/var/db/ikeward", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := root.Write("/var/db/ikeward/settings", []byte("dns 192.0.2.10\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	checkDir(t, filepath.Join(dir, "var"), 0o755, "db")
	checkDir(t, filepath.Join(dir, "var", "db", "ikeward"), 0o700, "settings")
	checkFile(t, filepath.Join(dir, "var", "db", "ikeward", "settings"), "dns 192.0.2.10\n", 0o644)
}

// Mkdir sets the mode of a directory that exists, and Write leaves it as Mkdir set it.
func TestRootMkdirExisting(t *testing.T) {
	dir := t.TempDir()
	root := Root(dir)
	name := filepath.Join(dir, "srv", "ikeward")
	if err := os.MkdirAll(name, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(name, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := root.Write("/srv/ikeward/strongswan.conf", []byte("charon {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := root.Mkdir("/srv/ikeward", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := root.Write("/srv/ikeward/other.conf", []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	checkDir(t, name, 0o700, "other.conf", "strongswan.conf")
	mode, err := root.Dir("/srv/ikeward")
	if err != nil || mode != 0o700 {
		t.Errorf("Dir is %04o, %v; want 0700", mode, err)
	}
}

// Dir and Mkdir refuse a path that is no directory, and Dir wraps fs.ErrNotExist for a missing one.
func TestRootDirErrors(t *testing.T) {
	dir := t.TempDir()
	root := Root(dir)
	if _, err := root.Dir("/missing"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Dir of a missing directory returns %v, want one that wraps fs.ErrNotExist", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "file"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := root.Dir("/file"); err == nil || err.Error() != "not a directory" {
		t.Errorf("Dir of a file returns %v, want not a directory", err)
	}
	if err := root.Mkdir("/file", 0o700); err == nil || err.Error() != "not a directory" {
		t.Errorf("Mkdir of a file returns %v, want not a directory", err)
	}
	if err := root.Mkdir("relative", 0o700); err == nil {
		t.Error("Mkdir takes a relative path")
	}
}

// Dir and Mkdir refuse a symbolic link, whose target a chmod would change. They refuse a directory
// that another user owns, who could swap what root writes there.
func TestRootDirRefusesLinkAndOwner(t *testing.T) {
	dir := t.TempDir()
	root := Root(dir)
	target := filepath.Join(dir, "target")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(target, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/link", "/target"} {
		euid := geteuid
		if path == "/target" {
			geteuid = func() int { return os.Geteuid() + 1 }
		}
		_, dirErr := root.Dir(path)
		mkdirErr := root.Mkdir(path, 0o700)
		geteuid = euid
		if dirErr == nil || mkdirErr == nil {
			t.Errorf("Dir(%q) returns %v and Mkdir %v, want errors", path, dirErr, mkdirErr)
		}
	}
	checkDir(t, target, 0o755)
}

// RemoveDir removes a directory with what it holds, and none is no error. It refuses a file, and
// the root itself.
func TestRootRemoveDir(t *testing.T) {
	dir := t.TempDir()
	root := Root(dir)
	if err := root.Write("/srv/ikeward/swanctl/conf.d/a.conf", []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := root.RemoveDir("/srv/ikeward"); err != nil {
		t.Fatal(err)
	}
	checkDir(t, filepath.Join(dir, "srv"), 0o755)
	if err := root.RemoveDir("/srv/ikeward"); err != nil {
		t.Errorf("RemoveDir of a missing directory returns %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "file"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/file", "/"} {
		if err := root.RemoveDir(path); err == nil {
			t.Errorf("RemoveDir(%q) succeeds", path)
		}
	}
	checkFile(t, filepath.Join(dir, "file"), "", 0o644)
}

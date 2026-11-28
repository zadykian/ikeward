package install

import (
	"bytes"
	"io/fs"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ikeward/internal/files"
)

// macOS's layout makes the key's directory and the records' alone, each 0700, and Linux's none: its
// directories are the system's.
func TestLayoutDirs(t *testing.T) {
	want := []dir{{"/etc/ikeward", 0o700}, {"/var/db/ikeward", 0o700}}
	if got := layouts[files.MacOS].dirs; !slices.Equal(got, want) {
		t.Errorf("macOS's directories are %v, want %v", got, want)
	}
	if got := layouts[files.Linux].dirs; len(got) > 0 {
		t.Errorf("Linux's layout makes the directories %v", got)
	}
}

// macOSOn is install's system for macOS on f, saying what it does on out.
func macOSOn(f *fakeFiles, out *bytes.Buffer) System {
	return System{OS: files.MacOS, Files: f, Runner: newFakeRunner(), Out: out}
}

// makeDirs makes each directory of macOS's layout that is missing, and sets the mode of one that
// has another, in its order, and says so. A dry run does neither.
func TestMakeDirs(t *testing.T) {
	f := newFakeFiles()
	f.dirs["/var/db/ikeward"] = 0o755
	var out bytes.Buffer
	s := macOSOn(f, &out)
	due, err := s.dirsDue()
	if err != nil || len(due) != 2 {
		t.Fatalf("dirsDue returns %v, %v; want both directories", due, err)
	}
	dry := macOSOn(f, &out)
	dry.DryRun = true
	if err := dry.makeDirs(&printer{w: &out}, due); err != nil {
		t.Fatal(err)
	}
	if len(f.made) > 0 {
		t.Errorf("a dry run made %v", f.made)
	}
	checkLines(t, "a dry run says", strings.Split(strings.TrimSpace(out.String()), "\n"), []string{
		"Would create directory /etc/ikeward, mode 0700",
		"Would set the mode of /var/db/ikeward, from 0755 to 0700"})
	out.Reset()
	if err := s.makeDirs(&printer{w: &out}, due); err != nil {
		t.Fatal(err)
	}
	checkLines(t, "the directories made", f.made, []string{"/etc/ikeward", "/var/db/ikeward"})
	checkLines(t, "it says", strings.Split(strings.TrimSpace(out.String()), "\n"), []string{
		"Created directory /etc/ikeward, mode 0700",
		"Set the mode of /var/db/ikeward, from 0755 to 0700"})
	if due, err := s.dirsDue(); err != nil || len(due) > 0 {
		t.Errorf("dirsDue returns %v, %v after they are made; want none", due, err)
	}
}

// A directory that Files cannot make stops install with its path.
func TestMakeDirsFails(t *testing.T) {
	f := newFakeFiles()
	f.failMkdir["/etc/ikeward"] = fs.ErrPermission
	s := macOSOn(f, &bytes.Buffer{})
	due, err := s.dirsDue()
	if err != nil {
		t.Fatal(err)
	}
	err = s.makeDirs(&printer{w: &bytes.Buffer{}}, due)
	if err == nil || err.Error() != "cannot make /etc/ikeward: permission denied" {
		t.Errorf("makeDirs returns %v", err)
	}
}

// uninstall removes both directories of macOS's layout with what they hold, and a dry run says it
// would. One that is missing is passed over.
func TestRemoveDirs(t *testing.T) {
	f := newFakeFiles()
	f.dirs["/etc/ikeward"], f.dirs["/var/db/ikeward"] = 0o700, 0o700
	f.files["/etc/ikeward/swanctl/swanctl.conf"] = file{[]byte("x\n"), 0o644}
	f.files["/var/db/ikeward/settings"] = file{[]byte("y\n"), 0o644}
	var out bytes.Buffer
	dry := macOSOn(f, &out)
	dry.DryRun = true
	if err := dry.removeDirs(&printer{w: &out}); err != nil || len(f.unmade) > 0 {
		t.Fatalf("a dry run removed %v, %v", f.unmade, err)
	}
	checkLines(t, "a dry run says", strings.Split(strings.TrimSpace(out.String()), "\n"), []string{
		"Would remove directory /etc/ikeward", "Would remove directory /var/db/ikeward"})
	delete(f.dirs, "/etc/ikeward")
	out.Reset()
	if err := macOSOn(f, &out).removeDirs(&printer{w: &out}); err != nil {
		t.Fatal(err)
	}
	checkLines(t, "the directories removed", f.unmade, []string{"/var/db/ikeward"})
	checkLines(t, "it says", strings.Split(strings.TrimSpace(out.String()), "\n"),
		[]string{"Removed directory /var/db/ikeward"})
	if _, ok := f.files["/var/db/ikeward/settings"]; ok {
		t.Error("the record is left in the removed directory")
	}
}

// Linux's directories are the system's: install makes none and uninstall removes none. A system
// that is none is an error in uninstall.
func TestLinuxHasNoDirs(t *testing.T) {
	f, _ := installed(t)
	if len(f.made) > 0 || len(f.dirs) > 0 {
		t.Errorf("install made the directories %v", f.made)
	}
	err := System{Files: f, Out: &bytes.Buffer{}}.Uninstall()
	if err == nil || err.Error() != "cannot uninstall: no system 0" {
		t.Errorf("uninstall with no system returns %v", err)
	}
}

// install makes macOS's directories before it writes a file, the journal included, so that a
// file's mode never sets a directory's. A second run makes none, and uninstall removes both,
// with every file in them and no other: Homebrew's charon stays.
func TestInstallMakesDirsFirst(t *testing.T) {
	f := brewed()
	s := onHome(f, newFakeRunner(Packages...), &bytes.Buffer{})
	s.OS = files.MacOS
	p := newProfile(t, "client")
	changed, err := s.Install(t.Context(), p, settings)
	if err != nil || !changed {
		t.Fatalf("install returns %v, %v", changed, err)
	}
	if got := f.ops[:2]; !slices.Equal(got, []string{"mkdir /etc/ikeward", "mkdir /var/db/ikeward"}) {
		t.Errorf("install starts with %v, want the two directories", got)
	}
	if _, _, err := f.Read(MacOSRecord); err != nil {
		t.Errorf("install wrote no %s: %v", MacOSRecord, err)
	}
	if _, _, err := f.Read(files.MacOSSettings); err != nil {
		t.Errorf("install wrote no %s: %v", files.MacOSSettings, err)
	}
	f.made = nil
	if _, err := s.Install(t.Context(), p, settings); err != nil || len(f.made) > 0 {
		t.Errorf("a second install made %v, %v", f.made, err)
	}
	f.files["/etc/other.conf"] = file{[]byte("the user's\n"), 0o644}
	if err := (System{OS: files.MacOS, Files: f, Runner: s.Runner, Tables: s.Tables,
		Network: s.Network, Out: &bytes.Buffer{}}).Uninstall(); err != nil {
		t.Fatal(err)
	}
	checkLines(t, "the directories removed", f.unmade, []string{"/etc/ikeward", "/var/db/ikeward"})
	checkLines(t, "the files left", f.paths(), []string{"/etc/other.conf", files.MacOSCharon})
}

// Where macOS has no record, uninstall still removes the directories, and a dry run says so.
// Install may have stopped before it wrote one, or uninstall may have failed on a directory.
func TestUninstallNothingRemovesDirs(t *testing.T) {
	f := newFakeFiles()
	f.dirs["/etc/ikeward"], f.dirs["/var/db/ikeward"] = 0o700, 0o700
	var out bytes.Buffer
	dry := macOSOn(f, &out)
	dry.DryRun = true
	if err := dry.Uninstall(); err != nil || len(f.unmade) > 0 {
		t.Fatalf("a dry run removed %v, %v", f.unmade, err)
	}
	if err := macOSOn(f, &out).Uninstall(); err != nil {
		t.Fatal(err)
	}
	checkLines(t, "the directories removed", f.unmade, []string{"/etc/ikeward", "/var/db/ikeward"})
	want := "Nothing to remove: there is no " + MacOSRecord + ", which install writes\n"
	if !strings.HasPrefix(out.String(), want) {
		t.Errorf("printed %q, want it to start with %q", out.String(), want)
	}
}

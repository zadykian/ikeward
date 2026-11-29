package install

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ikeward/internal/files"
)

// brewed are files with Homebrew's charon, as brew install strongswan leaves it.
func brewed() *fakeFiles {
	f := newFakeFiles()
	f.files[files.MacOSCharon] = file{[]byte("charon\n"), 0o755}
	return f
}

// macOS's install runs no command: it installs no package, as Homebrew refuses root, and takes no
// step, as ikeward on starts charon. It makes the directories, writes macOS's files and the
// record, and a second run changes nothing.
func TestMacOSInstall(t *testing.T) {
	f, r := brewed(), newFakeRunner()
	var out bytes.Buffer
	s := System{OS: files.MacOS, Files: f, Runner: r, Out: &out}
	p := newProfile(t, "client")
	changed, err := s.Install(t.Context(), p, settings)
	if err != nil || !changed {
		t.Fatalf("install returns %v, %v", changed, err)
	}
	if len(r.commands) > 0 {
		t.Errorf("install ran %q", r.commands)
	}
	generated, err := files.Generate(files.MacOS, p, settings)
	if err != nil {
		t.Fatal(err)
	}
	credentials, err := files.Credentials(files.MacOS, p)
	if err != nil {
		t.Fatal(err)
	}
	wrote := append(pathsOf(append(generated, credentials...)), MacOSRecord, files.MacOSCharon)
	slices.Sort(wrote)
	checkLines(t, "the files", f.paths(), wrote)
	checkLines(t, "the directories", f.made, []string{files.MacOSDir, files.MacOSRecords})
	for _, line := range outputLines(t, out.String()) {
		if strings.HasPrefix(line, "Running ") {
			t.Errorf("install says %q", line)
		}
	}
	out.Reset()
	if changed, err := s.Install(t.Context(), p, settings); err != nil || changed {
		t.Errorf("a second install returns %v, %v:\n%s", changed, err, out.String())
	}
	if len(r.commands) > 0 {
		t.Errorf("a second install ran %q", r.commands)
	}
}

// Without Homebrew's charon, install fails before it changes anything, and names what to run, a
// dry run too. Another error reading charon fails it as well.
func TestMacOSNeedsStrongSwan(t *testing.T) {
	p := newProfile(t, "client")
	for _, dryRun := range []bool{false, true} {
		f, r := newFakeFiles(), newFakeRunner()
		s := System{OS: files.MacOS, Files: f, Runner: r, Out: &bytes.Buffer{}, DryRun: dryRun}
		changed, err := s.Install(t.Context(), p, settings)
		want := "no charon at " + files.MacOSCharon + ": install Homebrew's strongSwan as " +
			"your user, not root, by brew install strongswan"
		if err == nil || err.Error() != want || changed {
			t.Errorf("dry run %v: install returns %v, %v, want %q", dryRun, changed, err, want)
		}
		if len(f.ops) > 0 || len(r.commands) > 0 {
			t.Errorf("dry run %v: install did %q and ran %q", dryRun, f.ops, r.commands)
		}
	}
	f := brewed()
	f.failRead[files.MacOSCharon] = errors.New("permission denied")
	_, err := System{OS: files.MacOS, Files: f, Runner: newFakeRunner(),
		Out: &bytes.Buffer{}}.Install(t.Context(), p, settings)
	want := "cannot read " + files.MacOSCharon + ", Homebrew's charon: permission denied"
	if err == nil || err.Error() != want {
		t.Errorf("install returns %v, want %q", err, want)
	}
}

// running is the VPN as ikeward on runs it, which records what install hands it.
type running struct {
	changed  [][]string
	settings []files.Settings
	dryRun   []bool
	err      error
}

func (r *running) TakeUp(_ context.Context, changed []string, settings files.Settings,
	dryRun bool) error {
	r.changed, r.settings = append(r.changed, changed), append(r.settings, settings)
	r.dryRun = append(r.dryRun, dryRun)
	return r.err
}

// Once it wrote the files, install hands the VPN that runs the paths it changed and the settings,
// in a dry run too. Its error is install's.
func TestMacOSInstallWhileOn(t *testing.T) {
	p := newProfile(t, "client")
	for _, dryRun := range []bool{false, true} {
		on := &running{}
		s := System{OS: files.MacOS, Files: brewed(), Runner: newFakeRunner(), Running: on,
			Out: &bytes.Buffer{}, DryRun: dryRun}
		if _, err := s.Install(t.Context(), p, settings); err != nil {
			t.Fatal(err)
		}
		if len(on.changed) != 1 || !slices.Contains(on.changed[0], files.MacOSSettings) ||
			!slices.Contains(on.changed[0], files.MacOSPlist) || on.dryRun[0] != dryRun ||
			!slices.Equal(on.settings[0].Floors, settings.Floors) {
			t.Errorf("dry run %v: the VPN took up %q, %+v, %v", dryRun, on.changed, on.settings,
				on.dryRun)
		}
	}
	on := &running{err: errors.New("charon did not answer")}
	s := System{OS: files.MacOS, Files: brewed(), Runner: newFakeRunner(), Running: on,
		Out: &bytes.Buffer{}}
	if _, err := s.Install(t.Context(), p, settings); err == nil || err.Error() != on.err.Error() {
		t.Errorf("install returns %v, want %v", err, on.err)
	}
}

// macOS's uninstall runs no command, and reaches no table or network, which macOS's install has
// none of. It removes the files, the records and the directories.
func TestMacOSUninstall(t *testing.T) {
	f, r := brewed(), newFakeRunner()
	var out bytes.Buffer
	s := System{OS: files.MacOS, Files: f, Runner: r, Out: &out}
	if _, err := s.Install(t.Context(), newProfile(t, "client"), settings); err != nil {
		t.Fatal(err)
	}
	if err := s.Uninstall(); err != nil {
		t.Fatal(err)
	}
	if len(r.commands) > 0 {
		t.Errorf("uninstall ran %q", r.commands)
	}
	checkLines(t, "the files", f.paths(), []string{files.MacOSCharon})
	for _, dir := range []string{files.MacOSDir, files.MacOSRecords} {
		if _, err := f.Dir(dir); err == nil {
			t.Errorf("uninstall left %s:\n%s", dir, out.String())
		}
	}
}

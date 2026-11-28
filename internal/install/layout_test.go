package install

import (
	"bytes"
	"strings"
	"testing"

	"github.com/zadykian/ikeward/internal/files"
	"github.com/zadykian/ikeward/internal/routing"
)

// Each system keeps install's records at its own paths. Linux's lie under /var/lib/ikeward, with
// the watchdog's and updown's. macOS's lie under /var/db/ikeward, with no other record.
func TestLayouts(t *testing.T) {
	linux, macOS := layouts[files.Linux], layouts[files.MacOS]
	if linux.record != "/var/lib/ikeward/installed" ||
		linux.journal != "/var/lib/ikeward/pending-steps" ||
		linux.pending != "/var/lib/ikeward/pending-restarts" {
		t.Errorf("Linux's layout is %+v", linux)
	}
	checkLines(t, "Linux's records", linux.records, []string{LastRestart, Journal, Pending,
		routing.Learned})
	if macOS.record != "/var/db/ikeward/installed" ||
		macOS.journal != "/var/db/ikeward/pending-steps" || macOS.pending != "" {
		t.Errorf("macOS's layout is %+v", macOS)
	}
	checkLines(t, "macOS's records", macOS.records, []string{"/var/db/ikeward/pending-steps"})
}

// install on macOS writes its record, and the settings, under /var/db/ikeward, and none under
// /var/lib/ikeward.
func TestInstallOnMacOS(t *testing.T) {
	f := newFakeFiles()
	s := onHome(f, newFakeRunner(Packages...), &bytes.Buffer{})
	s.OS = files.MacOS
	if _, err := s.Install(t.Context(), newProfile(t, "client"), settings); err != nil {
		t.Fatal(err)
	}
	for _, name := range append(f.paths(), f.writes...) {
		if strings.HasPrefix(name, "/var/lib/") {
			t.Errorf("install wrote %s", name)
		}
	}
	for _, name := range []string{MacOSRecord, files.MacOSSettings} {
		if _, _, err := f.Read(name); err != nil {
			t.Errorf("install wrote no %s: %v", name, err)
		}
	}
}

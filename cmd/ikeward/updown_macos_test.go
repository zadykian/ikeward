package main

import (
	"strings"
	"testing"

	"github.com/zadykian/ikeward/internal/files"
)

// macOS's help says that updown routes a grant inside a floor alone, through a utun, and records
// nothing: it names no table 220 and no learned ranges.
func TestMacOSUpdownHelp(t *testing.T) {
	f, err := newMacSystem(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"updown", "--help"}, f.system); err != nil {
		t.Fatal(err)
	}
	help := f.out.String()
	for _, want := range []string{"inside a floor", files.MacOSSettings, "utun",
		"/var/run/ikeward.stopping", "PLUTO_MY_SOURCEIP"} {
		if !strings.Contains(help, want) {
			t.Errorf("the help lacks %q:\n%s", want, help)
		}
	}
	for _, linux := range []string{"table 220", files.Link, "learned-ranges", "systemd"} {
		if strings.Contains(help, linux) {
			t.Errorf("the help names %q:\n%s", linux, help)
		}
	}
}

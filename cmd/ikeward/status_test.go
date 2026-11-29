package main

import (
	"strings"
	"testing"

	"github.com/zadykian/ikeward/internal/files"
	"github.com/zadykian/ikeward/internal/status"
)

// Where the VPN stands sets status's exit status: 0 on with every check passing, 5 off, and 1 for
// a failed check or neither on nor off. Off prints one line, and main nothing more.
func TestStatusReport(t *testing.T) {
	ok := status.Result{Name: "IKE SA", OK: true, Detail: "ikeward is ESTABLISHED"}
	failed := status.Result{Name: "route", Detail: "utun4 takes not 10.88.0.0/16"}
	for _, test := range []struct {
		name          string
		report        status.Report
		status        int
		printed, says string
	}{
		{"on", status.Report{Results: []status.Result{ok}}, 0,
			"ok    IKE SA    ikeward is ESTABLISHED\n", ""},
		{"failed", status.Report{Results: []status.Result{ok, failed}}, 1,
			"ok    IKE SA    ikeward is ESTABLISHED\n" +
				"FAIL  route     utun4 takes not 10.88.0.0/16\n",
			"ikeward: 1 of 2 checks failed\n"},
		{"off", status.Report{Off: true}, 5, "the VPN is off: launchd holds no job " +
			files.MacOSLabel + ", and ikeward on left nothing\n", ""},
		{"neither", status.Report{Neither: "run ikeward off"}, 1, "",
			"ikeward: the VPN is neither on nor off: run ikeward off\n"},
		{"deleted", status.Report{Results: []status.Result{failed}, Neither: "no IKE SA"}, 1,
			"FAIL  route     utun4 takes not 10.88.0.0/16\n",
			"ikeward: the VPN is neither on nor off: no IKE SA\n"},
	} {
		var out strings.Builder
		err := printStatus(&out, test.report)
		code, says := 0, ""
		if err != nil {
			code, says = exitStatus(err), message(err)
		}
		if code != test.status || out.String() != test.printed || says != test.says {
			t.Errorf("%s: exit status %d, printed %q, and main says %q; want %d, %q and %q",
				test.name, code, out.String(), says, test.status, test.printed, test.says)
		}
	}
}

// macOS's help says where the VPN stands, and names exit status 5 and macOS's checks.
func TestMacOSStatusHelp(t *testing.T) {
	f, err := newMacSystem(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"status", "--help"}, f.system); err != nil {
		t.Fatal(err)
	}
	help := f.out.String()
	for _, want := range []string{files.MacOSLabel, "/etc/resolver", "utun", "5 where it is off",
		files.MacOSSettings, "outside every floor"} {
		if !strings.Contains(help, want) {
			t.Errorf("the help lacks %q:\n%s", want, help)
		}
	}
	for _, linux := range []string{"resolvectl", "table 220", "nftables", files.SettingsFile} {
		if strings.Contains(help, linux) {
			t.Errorf("the help names %q:\n%s", linux, help)
		}
	}
}

// Status asks launchd and charon, which only root may. A user who is not root is refused before
// either is asked, and is not told that the VPN is neither on nor off.
func TestMacOSStatusAsRoot(t *testing.T) {
	f, err := newMacSystem(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	f.euid = func() int { return 1000 }
	err = run([]string{"status"}, f.system)
	if err == nil || !strings.Contains(err.Error(), "must run as root") {
		t.Errorf("status as another user: %v; want it refused, as it must run as root", err)
	}
	if f.out.Len() > 0 {
		t.Errorf("status printed %q as another user", f.out.String())
	}
}

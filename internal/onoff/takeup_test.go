package onoff

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ikeward/internal/files"
	"github.com/zadykian/ikeward/internal/install"
	"github.com/zadykian/ikeward/internal/routing"
)

// takeUp runs TakeUp on m with changed and m's settings, and returns what it printed and its error.
func (m *mac) takeUp(dryRun bool, changed ...string) (string, error) {
	settings, err := routing.ReadMacOSSettings(macFiles{m})
	if err != nil {
		return "", err
	}
	var out strings.Builder
	err = m.system(&out).TakeUp(context.Background(), changed, settings, dryRun)
	return out.String(), err
}

// Where the VPN is off, TakeUp changes nothing: on takes the files up as it starts.
func TestTakeUpOff(t *testing.T) {
	m := newMac()
	out, err := m.takeUp(false, files.MacOSConf, files.MacOSSettings)
	if err != nil || out != "" || len(m.steps) > 0 {
		t.Errorf("%q, %v, took %q", out, err, m.steps)
	}
}

// Where strongswan.conf, openssl.cnf, the plist or the settings changed, charon starts again as off
// and on would, but for the floors that both keep. A floor the settings drop goes once charon
// stopped.
func TestTakeUpRestart(t *testing.T) {
	for _, path := range []string{files.MacOSConf, files.MacOSOpenSSL, files.MacOSPlist,
		files.MacOSSettings} {
		m, err := running()
		if err != nil {
			t.Fatal(err)
		}
		m.files[files.MacOSSettings] = settings[:strings.Index(settings, "floor 192")]
		out, err := m.takeUp(false, path)
		if err != nil {
			t.Fatal(err)
		}
		want := []string{"mark", "--terminate", "bootout " + files.MacOSLabel,
			"remove " + files.MacOSSocket, "unmark",
			"write " + Record, "unfloor 192.0.2.0/24", "write " + Record,
			"bootstrap " + files.MacOSPlist, "--load-all"}
		if !slices.Equal(m.steps, want) {
			t.Errorf("%s: took %q, want %q", path, m.steps, want)
		}
		if !strings.HasPrefix(out, "ikeward on runs, so charon starts again to take up "+path+
			"\n") || !strings.HasSuffix(out, "The VPN is on\n") {
			t.Errorf("%s: printed:\n%s", path, out)
		}
		if !m.routes[grant] || m.floors[floorB] {
			t.Errorf("%s: left the grant's route %v, the dropped floor %v", path, m.routes[grant],
				m.floors[floorB])
		}
	}
}

// Where a file under swanctl's directory changed alone, swanctl loads it again, and charon runs
// on.
func TestTakeUpLoad(t *testing.T) {
	m, err := running()
	if err != nil {
		t.Fatal(err)
	}
	out, err := m.takeUp(false, files.MacOSSwanctl+"/swanctl.conf",
		files.MacOSSwanctl+"/x509ca/ca.pem")
	if err != nil || !slices.Equal(m.steps, []string{"--load-all"}) {
		t.Errorf("%v, took %q", err, m.steps)
	}
	if want := "ikeward on runs, so swanctl loads " + files.MacOSSwanctl + "/swanctl.conf again\n" +
		"Loaded the connection ikeward\n"; out != want {
		t.Errorf("printed:\n%s\nwant:\n%s", out, want)
	}
	m.steps = nil
	// charon reads no record of install's.
	if out, err := m.takeUp(false, install.MacOSRecord); err != nil || out != "" || len(m.steps) > 0 {
		t.Errorf("for install's record alone: %q, %v, took %q", out, err, m.steps)
	}
}

// A dry run says what TakeUp would do, and does nothing.
func TestTakeUpDryRun(t *testing.T) {
	for path, want := range map[string]string{
		files.MacOSPlist: "Would start charon again, as ikeward on runs, to take up " +
			files.MacOSPlist + "\n",
		files.MacOSSwanctl + "/swanctl.conf": "Would have swanctl load " + files.MacOSSwanctl +
			"/swanctl.conf again, as ikeward on runs\n",
	} {
		m, err := running()
		if err != nil {
			t.Fatal(err)
		}
		out, err := m.takeUp(true, path)
		if err != nil || out != want || len(m.steps) > 0 {
			t.Errorf("%s: %q, %v, took %q; want %q", path, out, err, m.steps, want)
		}
	}
}

// Where charon does not start again, TakeUp ends as off --keep-floors, and says to run off. Where
// it cannot stop, TakeUp fails, and the floors and the names' file stay.
func TestTakeUpFails(t *testing.T) {
	m, err := running()
	if err != nil {
		t.Fatal(err)
	}
	m.fail["bootstrap"] = errors.New("exit status 5")
	_, err = m.takeUp(false, files.MacOSConf)
	want := "exit status 5; charon is stopped, and the floors hold: ikeward off removes them"
	if err == nil || err.Error() != want {
		t.Errorf("%v, want %q", err, want)
	}
	if m.loaded || len(m.floors) != 2 || m.names["example.test"] {
		t.Errorf("left %s, want the floors alone", m.clean())
	}
	m, err = running()
	if err != nil {
		t.Fatal(err)
	}
	m.fail["bootout"] = errors.New("exit status 5")
	_, err = m.takeUp(false, files.MacOSConf)
	if want := "cannot stop charon: exit status 5"; err == nil || err.Error() != want {
		t.Errorf("%v, want %q", err, want)
	}
	if len(m.floors) != 2 || !m.names["example.test"] || m.marked {
		t.Errorf("left %s, marked %v", m.clean(), m.marked)
	}
}

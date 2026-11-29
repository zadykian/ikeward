package onoff

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ikeward/internal/files"
)

// on runs On on m with the default timeout, and returns what it printed and its error.
func (m *mac) on() (string, error) {
	var out strings.Builder
	err := m.system(&out).On(context.Background(), DefaultTimeout)
	return out.String(), err
}

// The steps of an on from off: Record first, then the floors and the names' file, then charon
// and the connection.
var onSteps = []string{"write " + Record, "floor 10.88.0.0/16", "floor 192.0.2.0/24",
	"names example.test", "bootstrap " + files.MacOSPlist, "--load-all"}

// The lines of status's checks as the fake passes them.
const passed = "ok    IKE SA    ikeward is ESTABLISHED\nok    floor     the floors reject\n"

// On, from off, records the floors and the domain, then sets them, starts charon as launchd's job,
// loads the connection and waits for status. Each step says so.
func TestOn(t *testing.T) {
	m := newMac()
	out, err := m.on()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(m.steps, onSteps) {
		t.Errorf("took %q, want %q", m.steps, onSteps)
	}
	want := "Set the floor 10.88.0.0/16, a reject route\nSet the floor 192.0.2.0/24, a reject " +
		"route\nWrote /etc/resolver/example.test, which sends its names to 192.0.2.10\n" +
		"Started charon as launchd's job " + files.MacOSLabel + "\ncharon answers on " +
		files.MacOSSocket + "\nLoaded the connection ikeward\n" + passed + "The VPN is on\n"
	if out != want {
		t.Errorf("printed:\n%s\nwant:\n%s", out, want)
	}
	recorded := recordHeader + "floor 10.88.0.0/16\nfloor 192.0.2.0/24\ndomain example.test\n"
	if m.files[Record] != recorded {
		t.Errorf("recorded %q, want %q", m.files[Record], recorded)
	}
	if !m.loaded || !m.routes[grant] || !m.names["example.test"] {
		t.Errorf("left the job %v, the grant's route %v, the names' file %v", m.loaded,
			m.routes[grant], m.names["example.test"])
	}
}

// On while on changes nothing where status passes: it prints the checks.
func TestOnAgain(t *testing.T) {
	m := newMac()
	if _, err := m.on(); err != nil {
		t.Fatal(err)
	}
	m.steps = nil
	out, err := m.on()
	if want := passed + "The VPN is on already: every check passes\n"; err != nil || out != want {
		t.Errorf("%q, %v; want %q", out, err, want)
	}
	if len(m.steps) > 0 {
		t.Errorf("took %q", m.steps)
	}
}

// On while on clears the mark that a killed off left, and changes nothing else.
func TestOnAgainClearsTheMark(t *testing.T) {
	m := newMac()
	if _, err := m.on(); err != nil {
		t.Fatal(err)
	}
	m.marked, m.steps = true, nil
	if _, err := m.on(); err != nil || m.marked || !slices.Equal(m.steps, []string{"unmark"}) {
		t.Errorf("%v, marked %v, took %q; want only unmark", err, m.marked, m.steps)
	}
}

// Over a job whose charon is dead, on boots the job out and starts again. A mark that an off
// left goes first.
func TestOnDeadCharon(t *testing.T) {
	m := newMac()
	if _, err := m.on(); err != nil {
		t.Fatal(err)
	}
	m.stop()
	m.marked, m.steps = true, nil
	out, err := m.on()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"bootout " + files.MacOSLabel, "unmark", "write " + Record,
		"bootstrap " + files.MacOSPlist, "--load-all"}
	if !slices.Equal(m.steps, want) {
		t.Errorf("took %q, want %q", m.steps, want)
	}
	if !strings.HasPrefix(out, "launchd holds the job "+files.MacOSLabel+", but its charon does "+
		"not answer: it starts again\n") || !strings.HasSuffix(out, "The VPN is on\n") {
		t.Errorf("printed:\n%s", out)
	}
}

// Where status does not pass within the timeout, as with no server, on fails. It ends as off
// --keep-floors: charon and the names' file go, the floors stay, and Record names them alone.
func TestOnTimeout(t *testing.T) {
	m := newMac()
	m.server = false
	start := m.now
	out, err := m.on()
	want := "status did not pass within 30s: no IKE SA; charon is stopped, and the floors " +
		"hold: ikeward off removes them"
	if err == nil || err.Error() != want {
		t.Errorf("on returns %v, want %q", err, want)
	}
	if waited := m.now.Sub(start); waited < DefaultTimeout || waited > DefaultTimeout+statusPoll {
		t.Errorf("waited %v, want %v", waited, DefaultTimeout)
	}
	tail := "Loaded the connection ikeward\nFAIL  IKE SA    no IKE SA\nikeward on failed, so it " +
		"stops as ikeward off --keep-floors does\nStopped charon: launchd booted its job " +
		files.MacOSLabel + " out\nRemoved /etc/resolver/example.test\nThe VPN is off but for " +
		"the floors 10.88.0.0/16, 192.0.2.0/24, which ikeward off removes\n"
	if !strings.HasSuffix(out, tail) {
		t.Errorf("printed:\n%s\nwant it to end:\n%s", out, tail)
	}
	if m.loaded || m.running || m.names["example.test"] || len(m.floors) != 2 || m.marked {
		t.Errorf("left %s, want the floors alone", m.clean())
	}
	if want := recordHeader + "floor 10.88.0.0/16\nfloor 192.0.2.0/24\n"; m.files[Record] != want {
		t.Errorf("recorded %q, want %q", m.files[Record], want)
	}
}

// on's context ends with its timeout, which ends the last sleep as host.Clock does, a little
// before the deadline. on still says which checks failed, as status did not pass.
func TestOnTimeoutEndsSleep(t *testing.T) {
	m := newMac()
	m.server = false
	m.expires = m.now.Add(DefaultTimeout - time.Millisecond)
	out, err := m.on()
	want := "status did not pass within 30s: no IKE SA; charon is stopped, and the floors " +
		"hold: ikeward off removes them"
	if err == nil || err.Error() != want {
		t.Errorf("on returns %v, want %q", err, want)
	}
	if !strings.Contains(out, "FAIL  IKE SA    no IKE SA\nikeward on failed") {
		t.Errorf("printed:\n%s", out)
	}
}

// on's context may end inside status's checks, which then find no answer. on still says that
// status did not pass, not that the VPN is neither on nor off.
func TestOnTimeoutEndsCheck(t *testing.T) {
	m := newMac()
	m.hang = true
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	var out strings.Builder
	err := m.system(&out).On(ctx, DefaultTimeout)
	want := "status did not pass within 30s: its charon does not answer: " +
		"context deadline exceeded; charon is stopped"
	if err == nil || !strings.HasPrefix(err.Error(), want) {
		t.Errorf("on returns %v, want %q", err, want)
	}
}

// Where swanctl loads no connection, on fails at once, with no wait, and ends as off
// --keep-floors. So it does where a floor cannot be made, as over another's route, or launchd
// cannot load the job.
func TestOnFailsAtOnce(t *testing.T) {
	another := errors.New("10.88.0.0/16 holds another's route")
	for _, test := range []struct {
		name string
		fail map[string]error
		want string
	}{
		{"no connection", nil, "swanctl --load-all loaded no connection ikeward from " +
			files.MacOSSwanctl},
		{"floor", map[string]error{"floor": another}, "cannot make the floor 10.88.0.0/16: " +
			another.Error()},
		{"bootstrap", map[string]error{"bootstrap": errors.New("launchctl bootstrap system " +
			files.MacOSPlist + ": exit status 5")}, "launchctl bootstrap system " +
			files.MacOSPlist + ": exit status 5"},
	} {
		m := newMac()
		m.noConn, m.fail = test.fail == nil, test.fail
		if m.fail == nil {
			m.fail = map[string]error{}
		}
		start := m.now
		out, err := m.on()
		want := test.want + "; charon is stopped, and the floors hold: ikeward off removes them"
		if err == nil || err.Error() != want || m.now != start {
			t.Errorf("%s: %v after %v; want %q at once", test.name, err, m.now.Sub(start), want)
		}
		if m.loaded || m.running || m.names["example.test"] {
			t.Errorf("%s: left %s:\n%s", test.name, m.clean(), out)
		}
	}
}

// Without the settings that install writes, on fails, and changes nothing.
func TestOnNotInstalled(t *testing.T) {
	m := newMac()
	delete(m.files, files.MacOSSettings)
	_, err := m.on()
	if err == nil || !strings.HasPrefix(err.Error(), "cannot read "+files.MacOSSettings+
		", which install writes") || len(m.steps) > 0 {
		t.Errorf("on returns %v, and took %q", err, m.steps)
	}
}

// A floor or a domain that Record names, and the settings lack, goes as on runs again. Record
// names both until it does, then the settings' alone.
func TestOnSettingsChange(t *testing.T) {
	m := newMac()
	if _, err := m.on(); err != nil {
		t.Fatal(err)
	}
	m.files[files.MacOSSettings] = "dns 192.0.2.10\ndomain example.net\nprobe example.net\n" +
		"floor 10.88.0.0/16\n"
	m.sas, m.steps = nil, nil
	if _, err := m.on(); err != nil {
		t.Fatal(err)
	}
	want := []string{"write " + Record, "names example.net", "unnames example.test",
		"unfloor 192.0.2.0/24", "write " + Record, "--load-all"}
	if !slices.Equal(m.steps, want) {
		t.Errorf("took %q, want %q", m.steps, want)
	}
	if want := recordHeader + "floor 10.88.0.0/16\ndomain example.net\n"; m.files[Record] != want {
		t.Errorf("recorded %q, want %q", m.files[Record], want)
	}
}

// The timeout bounds the waits: charon's answer too.
func TestOnCharonSilent(t *testing.T) {
	m := newMac()
	var out strings.Builder
	s := m.system(&out)
	s.Charon = silentCharon{macCharon{m}}
	err := s.On(context.Background(), 2*time.Second)
	want := "charon did not answer on " + files.MacOSSocket + " within 2s: no answer"
	if err == nil || !strings.HasPrefix(err.Error(), want) {
		t.Errorf("on returns %v, want %q", err, want)
	}
}

// on's context ends the last sleep before charon answers, as host.Clock does. on still says that
// charon did not answer, and why.
func TestOnCharonSilentEndsSleep(t *testing.T) {
	m := newMac()
	m.expires = m.now.Add(2*time.Second - time.Millisecond)
	var out strings.Builder
	s := m.system(&out)
	s.Charon = silentCharon{macCharon{m}}
	err := s.On(context.Background(), 2*time.Second)
	want := "charon did not answer on " + files.MacOSSocket + " within 2s: no answer"
	if err == nil || !strings.HasPrefix(err.Error(), want) {
		t.Errorf("on returns %v, want %q", err, want)
	}
}

// silentCharon is a charon that never answers.
type silentCharon struct{ macCharon }

func (silentCharon) Answers(context.Context) error { return errors.New("no answer") }

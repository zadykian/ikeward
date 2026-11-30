package onoff

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ikeward/internal/files"
)

// off runs Off on m, with keepFloors, and returns what it printed and its error.
func (m *mac) off(keepFloors bool) (string, error) {
	var out strings.Builder
	err := m.system(&out).Off(context.Background(), keepFloors)
	return out.String(), err
}

// running is a Mac where on ran, its steps cleared.
func running() (*mac, error) {
	m := newMac()
	_, err := m.on()
	m.steps = nil
	return m, err
}

// Off marks the stop, ends the IKE SA and boots charon out, whose utun takes the routes along.
// Then it clears the mark, and removes what Record names: the names' file and the floors, then
// Record. Each step says so, and off leaves nothing of on's.
func TestOff(t *testing.T) {
	m, err := running()
	if err != nil {
		t.Fatal(err)
	}
	out, err := m.off(false)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"mark", "--terminate", "bootout " + files.MacOSLabel,
		"remove " + files.MacOSSocket, "unmark",
		"unnames example.test", "unfloor 10.88.0.0/16", "unfloor 192.0.2.0/24", "remove " + Record}
	if !slices.Equal(m.steps, want) {
		t.Errorf("took %q, want %q", m.steps, want)
	}
	if printed := "Ended the IKE SA ikeward\nStopped charon: launchd booted its job " +
		files.MacOSLabel + " out\nRemoved /etc/resolver/example.test\nRemoved the floor " +
		"10.88.0.0/16\nRemoved the floor 192.0.2.0/24\nThe VPN is off\n"; out != printed {
		t.Errorf("printed:\n%s\nwant:\n%s", out, printed)
	}
	if left := m.clean(); left != "" {
		t.Errorf("left %s", left)
	}
}

// Off with nothing on: no job, no charon, no Record. It marks the stop and clears it, and says
// the VPN is off.
func TestOffNothing(t *testing.T) {
	m := newMac()
	out, err := m.off(false)
	want := "launchd holds no job " + files.MacOSLabel + "\nThe VPN is off\n"
	if err != nil || out != want || !slices.Equal(m.steps, []string{"mark", "unmark"}) {
		t.Errorf("%q, %v, took %q; want %q", out, err, m.steps, want)
	}
}

// Off --keep-floors leaves the floors, and Record names them alone. A later off removes each that
// is still a reject route, and leaves another's route there.
func TestOffKeepFloors(t *testing.T) {
	m, err := running()
	if err != nil {
		t.Fatal(err)
	}
	out, err := m.off(true)
	if err != nil || !strings.HasSuffix(out, "Removed /etc/resolver/example.test\nThe VPN is off "+
		"but for the floors 10.88.0.0/16, 192.0.2.0/24, which ikeward off removes\n") {
		t.Errorf("%q, %v", out, err)
	}
	if want := recordHeader + "floor 10.88.0.0/16\nfloor 192.0.2.0/24\n"; m.files[Record] != want {
		t.Errorf("recorded %q, want %q", m.files[Record], want)
	}
	// Another took 192.0.2.0/24 over with a route of its own.
	delete(m.floors, floorB)
	m.steps = nil
	if _, err := m.off(false); err != nil {
		t.Fatal(err)
	}
	want := []string{"mark", "unmark", "unfloor 10.88.0.0/16", "remove " + Record}
	if !slices.Equal(m.steps, want) {
		t.Errorf("took %q, want %q", m.steps, want)
	}
	if left := m.clean(); left != "" {
		t.Errorf("left %s", left)
	}
}

// Where swanctl cannot end the SA, off says so and goes on: the bootout ends it.
func TestOffTerminateFails(t *testing.T) {
	m, err := running()
	if err != nil {
		t.Fatal(err)
	}
	m.fail["--terminate"] = errors.New("exit status 1")
	out, err := m.off(false)
	if err != nil || !strings.HasPrefix(out, "Could not end the IKE SA ikeward, which the bootout "+
		"ends: swanctl --terminate: ") {
		t.Errorf("%q, %v", out, err)
	}
	if left := m.clean(); left != "" {
		t.Errorf("left %s", left)
	}
}

// Where charon cannot be stopped, off fails, and leaves the floors and Record: a range the server
// grants would go in the clear without them. So it does where a charon that launchd does not hold
// answers, and where Record cannot be read. Charon may run on, so off clears its mark.
func TestOffKeepsTheFloors(t *testing.T) {
	for _, test := range []struct {
		name string
		mess func(*mac)
		want string
	}{
		{"bootout", func(m *mac) { m.fail["bootout"] = errors.New("exit status 5") },
			"cannot stop charon: exit status 5"},
		{"by hand", func(m *mac) { m.loaded = false }, "a charon answers on " +
			files.MacOSSocket + ", though launchd holds no job " + files.MacOSLabel + ": stop " +
			"it, then run ikeward off again"},
		{"record", func(m *mac) { m.files[Record] += "route 10.88.1.0/24\n" }, Record +
			": line 5: \"route 10.88.1.0/24\" is neither floor CIDR nor domain NAME"},
	} {
		m, err := running()
		if err != nil {
			t.Fatal(err)
		}
		test.mess(m)
		start := m.now
		_, err = m.off(false)
		if err == nil || err.Error() != test.want {
			t.Errorf("%s: %v, want %q", test.name, err, test.want)
		}
		if len(m.floors) != 2 || !m.names["example.test"] {
			t.Errorf("%s: removed the floors or the names' file", test.name)
		}
		if m.marked {
			t.Errorf("%s: left the mark, so updown drops a route that a charon on keeps", test.name)
		}
		if test.name == "by hand" && m.now.Sub(start) < silentAfter {
			t.Errorf("%s: waited %v, want %v", test.name, m.now.Sub(start), silentAfter)
		}
	}
}

// Where launchd lists the job for a poll after the bootout, off waits, then removes the socket.
func TestOffWaitsForTheJob(t *testing.T) {
	m, err := running()
	if err != nil {
		t.Fatal(err)
	}
	m.lingers = 3
	start := m.now
	if _, err := m.off(false); err != nil {
		t.Fatal(err)
	}
	if m.now.Sub(start) < 3*charonPoll {
		t.Errorf("waited %v, want 3 polls of %v", m.now.Sub(start), charonPoll)
	}
	if left := m.clean(); left != "" {
		t.Errorf("left %s", left)
	}
}

// Where launchd holds the job past silentAfter, off fails and keeps the floors and the mark off.
func TestOffJobStays(t *testing.T) {
	m, err := running()
	if err != nil {
		t.Fatal(err)
	}
	m.stuck = true
	want := "launchd still holds the job " + files.MacOSLabel + ", though its bootout returned: " +
		"run ikeward off again"
	if _, err := m.off(false); err == nil || err.Error() != want {
		t.Errorf("%v, want %q", err, want)
	}
	if len(m.floors) != 2 || m.marked {
		t.Errorf("removed the floors, or left the mark")
	}
}

// Where the socket cannot be removed, off fails and keeps the floors.
func TestOffSocketStays(t *testing.T) {
	m, err := running()
	if err != nil {
		t.Fatal(err)
	}
	m.fail["remove"] = errFailed
	_, err = m.off(false)
	if err == nil || !strings.HasPrefix(err.Error(), "cannot remove "+files.MacOSSocket) {
		t.Errorf("%v", err)
	}
	if len(m.floors) != 2 {
		t.Errorf("removed the floors")
	}
}

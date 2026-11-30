package onoff

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net/netip"
	"slices"
	"strings"
	"time"

	"github.com/zadykian/ikeward/internal/files"
	"github.com/zadykian/ikeward/internal/status"
)

// mac is a fake Mac: its files, launchd's job, charon, the one table, /etc/resolver and off's mark.
// Each change it makes is a step, which it logs. At the step killAt, counted from 1, it panics
// with killed, as a kill ends ikeward there. fail makes the step of that name fail instead.
type mac struct {
	files  map[string]string
	loaded bool
	// running is whether charon runs and answers; conn whether it loaded the connection. server
	// is whether the VPN server answers, and grants grants.
	running, conn, server bool
	// noConn has swanctl load no connection, as where it read no file of ikeward's.
	noConn bool
	grants []netip.Prefix
	sas    []status.IKESA
	// floors are the table's reject routes, and routes the grants' routes through the utun.
	floors, routes map[netip.Prefix]bool
	// names are /etc/resolver's files by domain: true for ikeward's, false for another's.
	names  map[string]bool
	marked bool
	steps  []string
	killAt int
	fail   map[string]error
	now    time.Time
	// expires, where set, is when on's context ends, which a sleep past it returns, as
	// host.Clock does.
	expires time.Time
	// hang has status wait until on's context ends, as a check that runs out of time does.
	hang bool
	// lingers is how many polls launchd still lists the job after its bootout; stuck, always.
	lingers int
	stuck   bool
}

// killed is the panic of a kill.
type killed struct{}

// errFailed is a step's failure, where a test asks for one.
var errFailed = errors.New("operation not permitted")

// firstWord is the name of step, by which fail names it.
func firstWord(step string) string { return strings.Fields(step)[0] }

// vip is the address the server assigns, which the utun holds.
var vip = netip.MustParseAddr("203.0.113.130")

// settings are install's, with two floors and a domain.
const settings = "dns 192.0.2.10\ndomain example.test\nprobe example.test\n" +
	"floor 10.88.0.0/16\nfloor 192.0.2.0/24\n"

// floorA and floorB are the settings' floors, and grant a range the server grants inside one.
var (
	floorA = netip.MustParsePrefix("10.88.0.0/16")
	floorB = netip.MustParsePrefix("192.0.2.0/24")
	grant  = netip.MustParsePrefix("10.88.1.0/24")
)

// newMac is a Mac where install ran and the VPN is off, with a server that grants grant.
func newMac() *mac {
	return &mac{
		files:  map[string]string{files.MacOSSettings: settings, files.MacOSPlist: "plist\n"},
		server: true, grants: []netip.Prefix{grant},
		floors: map[netip.Prefix]bool{}, routes: map[netip.Prefix]bool{},
		names: map[string]bool{}, fail: map[string]error{},
		now: time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC),
	}
}

// step logs the change name, and fails or panics where the test asks.
func (m *mac) step(name string) error {
	m.steps = append(m.steps, name)
	if len(m.steps) == m.killAt {
		panic(killed{})
	}
	return m.fail[firstWord(name)]
}

// system is on and off's view of m, saying what they do on out.
func (m *mac) system(out *strings.Builder) System {
	return System{Files: macFiles{m}, Job: macJob{m}, Charon: macCharon{m}, Table: macTable{m},
		Names: macNames{m}, Stop: macStop{m}, Runner: macRunner{m}, Status: macStatus{m},
		Clock: macClock{m}, Out: out}
}

// clean says what of on's m still holds, or "" where off left nothing.
func (m *mac) clean() string {
	var left []string
	if m.loaded || m.running {
		left = append(left, "charon")
	}
	if _, ok := m.files[files.MacOSSocket]; ok {
		left = append(left, files.MacOSSocket)
	}
	if len(m.floors) > 0 || len(m.routes) > 0 {
		left = append(left, fmt.Sprintf("floors %v, routes %v", slices.Collect(maps.Keys(m.floors)),
			slices.Collect(maps.Keys(m.routes))))
	}
	if m.names["example.test"] {
		left = append(left, "/etc/resolver/example.test")
	}
	if _, ok := m.files[Record]; ok {
		left = append(left, Record)
	}
	if m.marked {
		left = append(left, "the mark")
	}
	return strings.Join(left, ", ")
}

// stop ends charon, whose utun takes the grants' routes along. With the mark, updown removed
// them already.
func (m *mac) stop() {
	m.running, m.conn, m.sas = false, false, nil
	clear(m.routes)
}

type macFiles struct{ *mac }

func (f macFiles) Read(path string) ([]byte, fs.FileMode, error) {
	if err := f.fail["read "+path]; err != nil {
		return nil, 0, err
	}
	data, ok := f.files[path]
	if !ok {
		return nil, 0, fs.ErrNotExist
	}
	return []byte(data), 0o644, nil
}

func (f macFiles) Write(path string, data []byte, _ fs.FileMode) error {
	if err := f.step("write " + path); err != nil {
		return err
	}
	f.files[path] = string(data)
	return nil
}

func (f macFiles) Remove(path string) error {
	if _, ok := f.files[path]; !ok {
		return fs.ErrNotExist
	}
	if err := f.step("remove " + path); err != nil {
		return err
	}
	delete(f.files, path)
	return nil
}

func (macFiles) Dir(string) (fs.FileMode, error) { return 0o700, nil }
func (macFiles) Mkdir(string, fs.FileMode) error { return nil }
func (macFiles) RemoveDir(string) error          { return nil }

type macJob struct{ *mac }

// Bootstrap loads the job, whose RunAtLoad starts charon.
func (j macJob) Bootstrap(plist string) error {
	if err := j.step("bootstrap " + plist); err != nil {
		return err
	}
	if j.loaded {
		return errors.New("Bootstrap failed: 5: Input/output error")
	}
	j.loaded, j.running = true, true
	j.files[files.MacOSSocket] = ""
	return nil
}

func (j macJob) Bootout(label string) (bool, error) {
	if !j.loaded {
		return false, nil
	}
	if err := j.step("bootout " + label); err != nil {
		return false, err
	}
	j.loaded = false
	j.stop()
	return true, nil
}

func (j macJob) Loaded(string) (bool, error) {
	if !j.loaded && (j.stuck || j.lingers > 0) {
		j.lingers--
		return true, j.fail["loaded"]
	}
	return j.loaded, j.fail["loaded"]
}

type macCharon struct{ *mac }

func (c macCharon) Answers(context.Context) error {
	if !c.running {
		return errors.New("/var/run/ikeward.vici: connection refused")
	}
	return nil
}

func (c macCharon) HasConn(context.Context, string) (bool, error) { return c.conn, nil }

func (c macCharon) IKESAs(context.Context, string) ([]status.IKESA, error) {
	if !c.running {
		return nil, errors.New("/var/run/ikeward.vici: connection refused")
	}
	return c.sas, nil
}

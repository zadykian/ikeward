package updown

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ikeward/internal/files"
	"github.com/zadykian/ikeward/internal/status"
)

// macSettings are macOS's settings, with a floor that holds remote, and none that holds second.
const macSettings = "dns 192.0.2.10\ndomain example.test\nprobe example.test\n" +
	"floor 192.0.0.0/16\nfloor 10.88.0.0/16\n"

// runMac runs updown on macOS in env, with route, tunnel and off's mark stop. settings, where not
// empty, are files.MacOSSettings. It returns what it printed, the files it left, and its error.
func runMac(route *fakeRoute, tunnel *fakeTunnel, stop fakeStop, settings string,
	env map[string]string) (string, *fakeFiles, error) {
	f := &fakeFiles{files: map[string]string{}}
	if settings != "" {
		f.files[files.MacOSSettings] = settings
	}
	var out strings.Builder
	err := System{Route: route, Files: f, Tunnel: tunnel, Stops: stop, MacOS: true,
		Env: func(key string) string { return env[key] }, Out: &out}.Run(context.Background())
	return out.String(), f, err
}

// On macOS, Run routes a grant inside a floor of the settings through the tunnel's utun, and
// removes the route as the tunnel goes down. It makes no floor, records nothing, and asks no
// systemd.
func TestMacOSRun(t *testing.T) {
	route := &fakeRoute{}
	out, f, err := runMac(route, &fakeTunnel{}, fakeStop{}, macSettings, up)
	if want := "Routed " + remote + " through the tunnel's utun, inside the floor " +
		"192.0.0.0/16\n"; err != nil || out != want {
		t.Errorf("up: %q, %v; want %q", out, err, want)
	}
	down, _, err := runMac(route, &fakeTunnel{}, fakeStop{}, macSettings, goingDown)
	if want := "Removed the route to " + remote + " through the tunnel's utun\n"; err != nil ||
		down != want {
		t.Errorf("down: %q, %v; want %q", down, err, want)
	}
	stopping, _, err := runMac(route, &fakeTunnel{}, fakeStop{marked: true}, macSettings,
		goingDown)
	if want := "Removed the route to " + remote + " through the tunnel's utun, as strongSwan " +
		"stops\n"; err != nil || stopping != want {
		t.Errorf("down as off stops: %q, %v; want %q", stopping, err, want)
	}
	if want := []string{set, unset, unset}; !slices.Equal(route.calls, want) {
		t.Errorf("did %q, want %q", route.calls, want)
	}
	if len(f.files) != 1 {
		t.Errorf("wrote %d files, want the settings alone", len(f.files)-1)
	}
}

// On macOS, a grant inside no floor of the settings is refused, up and down, as its route would
// lie over nothing in the one table. It takes no route and no record, and no error, so that the SA
// stays up for the other ranges. Another SA that grants it keeps no route either.
func TestMacOSRefused(t *testing.T) {
	const why = ", which the server granted: it lies inside no floor of " +
		files.MacOSSettings + "\n"
	upSAs := &fakeTunnel{sas: []status.IKESA{upSA("203.0.113.131", second)}}
	for _, test := range []struct {
		client, want string
	}{
		{second, "Refused " + second + why},
		{"192.0.0.0/15", "Refused 192.0.0.0/15" + why},
		{"0.0.0.0/0", "Refused 0.0.0.0/0, which the server granted: wider than /8, it would " +
			"take the server's own traffic\n"},
	} {
		for _, env := range []map[string]string{up, goingDown} {
			route := &fakeRoute{}
			out, f, err := runMac(route, upSAs, fakeStop{}, macSettings, with(env, test.client))
			if err != nil || out != test.want || len(route.calls) > 0 || len(f.files) != 1 {
				t.Errorf("%s, %s: %q, %v, did %q, wrote %d files; want %q alone", test.client,
					env["PLUTO_VERB"], out, err, route.calls, len(f.files)-1, test.want)
			}
		}
	}
}

// On macOS, another SA that grants the range keeps its route through the tunnel's utun.
func TestMacOSKeep(t *testing.T) {
	route := &fakeRoute{}
	tunnel := &fakeTunnel{sas: []status.IKESA{upSA("203.0.113.131", remote)}}
	out, _, err := runMac(route, tunnel, fakeStop{}, macSettings, goingDown)
	want := "Kept the route to " + remote + " through the tunnel's utun, as another SA grants it\n"
	if err != nil || out != want || len(route.moves) != 1 {
		t.Errorf("%q, %v, moved %q; want %q and a move", out, err, route.moves, want)
	}
}

// Where it cannot read the settings, Run fails on macOS, up and down, and changes no route: it
// cannot tell which grants lie inside a floor. The route's error names the utun, not table 220.
func TestMacOSErrors(t *testing.T) {
	for _, env := range []map[string]string{up, goingDown} {
		route := &fakeRoute{}
		out, _, err := runMac(route, &fakeTunnel{}, fakeStop{}, "", env)
		want := "cannot read " + files.MacOSSettings + ", which install writes"
		if err == nil || !strings.HasPrefix(err.Error(), want) || out != "" ||
			len(route.calls) > 0 {
			t.Errorf("%s: %q, %v, did %q; want %q", env["PLUTO_VERB"], out, err, route.calls,
				want)
		}
	}
	noUtun := errors.New("no utun holds 203.0.113.130, the virtual address")
	_, _, err := runMac(&fakeRoute{err: noUtun}, &fakeTunnel{}, fakeStop{}, macSettings, up)
	want := "cannot route " + remote + " through the tunnel's utun: " + noUtun.Error()
	if err == nil || err.Error() != want {
		t.Errorf("up: %v; want %q", err, want)
	}
}

// What Run prints on macOS fits in one of strongSwan's reads of 127 bytes, a line at a time.
func TestMacOSLineLengths(t *testing.T) {
	const widest = "255.255.255.254/31"
	settings := "dns 192.0.2.10\ndomain example.test\nprobe example.test\nfloor " + widest + "\n"
	server := map[string]string{"PLUTO_PEER": "198.51.100.10", "PLUTO_MY_SOURCEIP": "203.0.113.1"}
	failed := map[string]error{
		Up:   errors.New("no utun holds 203.0.113.1, the virtual address"),
		Down: errors.New("operation not permitted"),
	}
	var lines []string
	for _, verb := range []string{Up, Down} {
		env := with(server, widest)
		env["PLUTO_VERB"] = verb
		for _, client := range []string{widest, "198.18.255.255/32"} {
			out, _, err := runMac(&fakeRoute{err: failed[verb]}, &fakeTunnel{},
				fakeStop{marked: true}, settings, with(env, client))
			if err != nil {
				out += "ikeward: " + err.Error() + "\n"
			}
			lines = slices.AppendSeq(lines, strings.Lines(out))
		}
	}
	if len(lines) != 4 {
		t.Errorf("printed %d lines, want 4:\n%s", len(lines), strings.Join(lines, ""))
	}
	for _, line := range lines {
		if len(line) > 127 {
			t.Errorf("%d bytes, past 127: %q", len(line), line)
		}
	}
}

package host

import (
	"errors"
	"net/netip"
	"slices"
	"testing"
)

// A floor as route get prints it: a reject route by 127.0.0.1 on lo0.
const getFloor = `   route to: 10.88.0.0
destination: 10.88.0.0
       mask: 255.255.0.0
    gateway: 127.0.0.1
  interface: lo0
      flags: <UP,GATEWAY,DONE,STATIC,PRCLONING,REJECT>
 recvpipe  sendpipe  ssthresh  rtt,msec    rttvar  hopcount      mtu     expire
       0         0         0         0         0         0     16384         0
`

// parseRoute reads a route's prefix, gateway, link and flags. A host route has no mask, and the
// default route's destination and mask are "default". Output with no destination names no route.
func TestParseRoute(t *testing.T) {
	for _, test := range []struct {
		out    string
		want   tableRoute
		ok     bool
		reject bool
	}{
		{getFloor, tableRoute{dst: netip.MustParsePrefix("10.88.0.0/16"), gateway: "127.0.0.1",
			link: "lo0", flags: []string{"UP", "GATEWAY", "DONE", "STATIC", "PRCLONING",
				"REJECT"}}, true, true},
		{"destination: 10.1.2.3\n  interface: utun4\n      flags: <UP,HOST,DONE,STATIC>\n",
			tableRoute{dst: netip.MustParsePrefix("10.1.2.3/32"), link: "utun4",
				flags: []string{"UP", "HOST", "DONE", "STATIC"}}, true, false},
		{"destination: default\n       mask: default\n    gateway: 192.168.1.1\n" +
			"  interface: en0\n", tableRoute{dst: netip.MustParsePrefix("0.0.0.0/0"),
			gateway: "192.168.1.1", link: "en0"}, true, false},
		{"", tableRoute{}, false, false},
	} {
		got, ok, err := parseRoute(test.out)
		if err != nil || ok != test.ok || got.dst != test.want.dst || got.gateway !=
			test.want.gateway || got.link != test.want.link || !slices.Equal(got.flags,
			test.want.flags) || got.reject() != test.reject {
			t.Errorf("%q: %+v, %v, %v; want %+v", test.out, got, ok, err, test.want)
		}
	}
}

// parseRoute fails on a destination that is no IPv4 address, and on a mask that is no netmask.
func TestParseRouteErrors(t *testing.T) {
	for out, want := range map[string]string{
		"destination: example.test\n": `destination "example.test" is no IPv4 address`,
		"destination: fd00::1\n":      `destination "fd00::1" is no IPv4 address`,
		"destination: 10.0.0.0\n       mask: 255.0.255.0\n": `mask "255.0.255.0" is no IPv4 ` +
			"netmask",
		"destination: 10.0.0.0\n       mask: 0xff000000\n": `mask "0xff000000" is no IPv4 ` +
			"netmask",
	} {
		if _, ok, err := parseRoute(out); ok || err == nil || err.Error() != want {
			t.Errorf("%q: %v, %v; want %s", out, ok, err, want)
		}
	}
}

// get reads a prefix's own route alone: a wider one that route(8) prints, as the default route for
// a /32, is none. get, add and remove fail where route(8) does, and name its command.
func TestRouteCommand(t *testing.T) {
	route := newRouteCmd(nil)
	if got, ok, err := route.routeTable().get(netip.MustParsePrefix("10.1.2.3/32")); ok ||
		err != nil {
		t.Errorf("get of a /32 under the default route: %+v, %v, %v; want none", got, ok, err)
	}
	refused := errors.New("exit status 1: route: must be root to alter routing table")
	commands := []string{"route -n get -inet -net 10.88.0.0/16",
		"route -n add -inet -net 10.88.0.0/16 -interface utun4",
		"route -n delete -inet -net 10.88.0.0/16"}
	route.errs = map[string]error{}
	for _, c := range commands {
		route.errs[c] = refused
	}
	table, grant := route.routeTable(), netip.MustParsePrefix("10.88.0.0/16")
	_, _, getErr := table.get(grant)
	for i, err := range []error{getErr, table.add(grant, "-interface", "utun4"),
		table.remove(grant)} {
		if want := commands[i] + ": " + refused.Error(); err == nil || err.Error() != want {
			t.Errorf("%v, want %s", err, want)
		}
	}
}

// namesRun records the programs that it runs, and prints nothing.
type namesRun struct{ names []string }

func (n *namesRun) Run(name string, _ ...string) (string, error) {
	n.names = append(n.names, name)
	return "", nil
}

// Each route(8) command runs it by its path. Root under sudo has the user's PATH, where a Homebrew
// bin that the user can write comes first.
func TestRouteByPath(t *testing.T) {
	runner := &namesRun{}
	table, grant := RouteTable{Runner: runner}, netip.MustParsePrefix("10.88.0.0/16")
	_, _, getErr := table.get(grant)
	if err := errors.Join(getErr, table.add(grant, "-interface", "utun4"),
		table.remove(grant)); err != nil {
		t.Fatal(err)
	}
	if want := []string{"/sbin/route", "/sbin/route", "/sbin/route"}; !slices.Equal(runner.names,
		want) {
		t.Errorf("ran %q, want %q", runner.names, want)
	}
}

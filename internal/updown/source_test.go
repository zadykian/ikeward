package updown

import (
	"maps"
	"net/netip"
	"slices"
	"testing"

	"github.com/zadykian/ikeward/internal/status"
)

// Run gives Route the virtual address that strongSwan names in PLUTO_MY_SOURCEIP, as it sets and
// removes a route. Where it keeps one, it gives that of the SA it keeps it for. macOS finds the
// tunnel's utun by it. Where strongSwan names none, or no address, Run gives the zero address.
func TestSource(t *testing.T) {
	vip := netip.MustParseAddr("203.0.113.130")
	none, other := maps.Clone(up), maps.Clone(up)
	delete(none, "PLUTO_MY_SOURCEIP")
	other["PLUTO_MY_SOURCEIP"] = "not an address"
	route := &fakeRoute{}
	for _, env := range []map[string]string{up, goingDown, none, other} {
		if _, err := run(route, env); err != nil {
			t.Fatal(err)
		}
	}
	tunnel := &fakeTunnel{sas: []status.IKESA{upSA("203.0.113.131", remote)}}
	if _, err := runWith(route, tunnel, goingDown); err != nil {
		t.Fatal(err)
	}
	want := []netip.Addr{vip, vip, {}, {}, netip.MustParseAddr("203.0.113.131")}
	if !slices.Equal(route.srcs, want) {
		t.Errorf("gave %v with %q, want %v", route.srcs, route.calls, want)
	}
}

// Where another SA that grants the range holds another virtual address, as a reauthentication
// brings up, macOS gave it its own utun. Down moves the route to it from this SA's, which ends
// next, and does not set the route again through the utun that ends. Where both hold one address,
// or the other SA holds none, Down sets the route again.
func TestKeepMoves(t *testing.T) {
	vip := netip.MustParseAddr("203.0.113.130")
	for _, test := range []struct {
		name  string
		sa    status.IKESA
		moves []string
		srcs  []netip.Addr
	}{
		{"another address", upSA("203.0.113.131", remote), []string{"203.0.113.130 to 203.0.113.131"},
			[]netip.Addr{netip.MustParseAddr("203.0.113.131")}},
		{"the same", upSA("203.0.113.130", remote), nil, []netip.Addr{vip}},
		{"none", status.IKESA{State: "ESTABLISHED", Children: upSA("", remote).Children}, nil,
			[]netip.Addr{vip}},
	} {
		route := &fakeRoute{}
		out, err := runWith(route, &fakeTunnel{sas: []status.IKESA{test.sa}}, goingDown)
		if err != nil || out != kept || !slices.Equal(route.moves, test.moves) ||
			!slices.Equal(route.srcs, test.srcs) {
			t.Errorf("%s: %q, %v, moved %q and gave %v; want %q and %v", test.name, out, err,
				route.moves, route.srcs, test.moves, test.srcs)
		}
	}
}

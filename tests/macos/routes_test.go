package macos

import (
	"net/netip"
	"testing"

	"github.com/zadykian/ikeward/internal/host"
	"github.com/zadykian/ikeward/internal/routing"
)

// The route cases' prefixes, apart from the VPN's floor, so that none meets another's routes.
var (
	routesFloor  = netip.MustParsePrefix("203.0.113.0/25")
	changedFloor = netip.MustParsePrefix("203.0.113.128/25")
)

// source is the virtual address that SetRoute and RemoveRoute take, which lo0 stands for.
var source = netip.MustParseAddr("192.0.2.2")

// TestRoutes sets a floor in the runner's table, routes a range over it by its halves on lo0, and
// removes those, which leaves the floor. Then the floor goes too.
func TestRoutes(t *testing.T) {
	low, high, _ := routing.Halves(routesFloor)
	t.Cleanup(deleteRoutes(routesFloor, low, high))
	r := table()
	if err := r.SetFloor(routesFloor); err != nil {
		t.Fatal(err)
	}
	if err := checkFloor(r, routesFloor, true); err != nil {
		t.Fatal(err)
	}
	// Again, SetRoute leaves the halves that are there.
	for range 2 {
		if err := r.SetRoute(routesFloor, source); err != nil {
			t.Fatal(err)
		}
	}
	for _, err := range []error{
		checkRoutes(r, routesFloor, true), checkFloor(r, routesFloor, true),
		checkFloor(r, low, false), checkRoutes(r, low, true),
		checkFloor(r, high, false), checkRoutes(r, high, true),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := r.RemoveRoute(routesFloor, source); err != nil {
		t.Fatal(err)
	}
	for _, err := range []error{
		checkRoutes(r, routesFloor, false), checkRoutes(r, low, false),
		checkRoutes(r, high, false), checkFloor(r, routesFloor, true),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	removed, err := r.RemoveFloor(routesFloor)
	if err != nil || !removed {
		t.Fatalf("RemoveFloor(%s) = %t, %v; want true, nil", routesFloor, removed, err)
	}
	if err := checkFloor(r, routesFloor, false); err != nil {
		t.Fatal(err)
	}
}

// TestRouteChange logs what route change does to a floor's reject flag, which no Mac had shown.
// ikeward changes no route, and the log keeps what the runner's XNU did.
func TestRouteChange(t *testing.T) {
	t.Cleanup(deleteRoutes(changedFloor))
	r := table()
	if err := r.SetFloor(changedFloor); err != nil {
		t.Fatal(err)
	}
	out, err := host.Commands{}.Run(routeProgram, "-n", "change", "-inet", "-net",
		changedFloor.String(), "-interface", "lo0")
	if err != nil {
		t.Fatalf("route change of the floor %s to lo0: %v\n%s", changedFloor, err, out)
	}
	floor, err := r.IsFloor(changedFloor)
	if err != nil {
		t.Fatal(err)
	}
	got, err := host.Commands{}.Run(routeProgram, "-n", "get", "-inet", "-net",
		changedFloor.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("route change -interface lo0 left %s a reject route: %t\n%s", changedFloor, floor, got)
}

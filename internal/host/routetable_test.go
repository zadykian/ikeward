package host

import (
	"errors"
	"net/netip"
	"slices"
	"testing"
)

// floorAt is a floor as SetFloor makes it.
var floorAt = tableEntry{gateway: "127.0.0.1", link: "lo0", reject: true}

// SetFloor makes a reject route by 127.0.0.1, and leaves a reject that is there, another's too.
// RemoveFloor removes a reject. Another route is no floor: SetFloor fails and names it, and
// RemoveFloor leaves it.
func TestRouteTableFloor(t *testing.T) {
	ours, theirs, other := netip.MustParsePrefix("10.88.0.0/16"),
		netip.MustParsePrefix("10.1.0.0/16"), netip.MustParsePrefix("10.2.0.0/16")
	reject := tableEntry{gateway: "192.0.2.1", link: "en0", reject: true}
	en0 := tableEntry{gateway: "192.168.1.254", link: "en0"}
	route := newRouteCmd(map[string]tableEntry{theirs.String(): reject, other.String(): en0})
	table := route.routeTable()
	for _, p := range []netip.Prefix{ours, ours, theirs} {
		if err := table.SetFloor(p); err != nil {
			t.Fatalf("SetFloor(%s): %v", p, err)
		}
	}
	if route.table[ours] != floorAt || route.table[theirs] != reject {
		t.Errorf("left %v, want a floor at %s and another's at %s", route.table, ours, theirs)
	}
	if err := table.SetFloor(other); err == nil || err.Error() != "10.2.0.0/16 holds a route "+
		"by 192.168.1.254 on en0, flags <UP,DONE,STATIC,GATEWAY>, which is no floor: ikeward "+
		"leaves it" {
		t.Errorf("SetFloor over another's route: %v", err)
	}
	for i, p := range []netip.Prefix{other, ours, theirs, ours} {
		if removed, err := table.RemoveFloor(p); removed != (i == 1 || i == 2) || err != nil {
			t.Errorf("RemoveFloor(%s), %d: %v, %v", p, i, removed, err)
		}
	}
	want := []string{"route -n add -inet -net 10.88.0.0/16 127.0.0.1 -reject",
		"route -n delete -inet -net 10.88.0.0/16", "route -n delete -inet -net 10.1.0.0/16"}
	if !slices.Equal(route.changed, want) || len(route.table) != 2 || route.table[other] != en0 {
		t.Errorf("ran %q, and left %v; want %q", route.changed, route.table, want)
	}
}

// Over a floor at the range, SetRoute routes the range's halves through the utun that holds the
// virtual address, as they win by length, and again changes nothing. RemoveRoute removes them. As
// the utun ends, XNU drops them, and RemoveRoute has nothing left to remove. Each leaves the floor.
func TestRouteTableOverFloor(t *testing.T) {
	route := newRouteCmd(nil)
	table, grant := route.routeTable(), netip.MustParsePrefix("10.88.0.0/16")
	for i, step := range []func() error{
		func() error { return table.SetFloor(grant) },
		func() error { return table.SetFloor(grant) },
		func() error { return table.SetRoute(grant, vip) },
		func() error { return table.SetRoute(grant, vip) },
		func() error { return table.RemoveRoute(grant, vip) },
		func() error { return table.SetRoute(grant, vip) },
		func() error { route.end(); return table.RemoveRoute(grant, vip) },
	} {
		if err := step(); err != nil {
			t.Fatalf("step %d: %v", i, err)
		}
		if route.table[grant] != floorAt {
			t.Fatalf("step %d: the floor is %+v", i, route.table[grant])
		}
	}
	want := []string{
		"route -n add -inet -net 10.88.0.0/16 127.0.0.1 -reject",
		"route -n add -inet -net 10.88.0.0/17 -interface utun4",
		"route -n add -inet -net 10.88.128.0/17 -interface utun4",
		"route -n delete -inet -net 10.88.0.0/17",
		"route -n delete -inet -net 10.88.128.0/17",
		"route -n add -inet -net 10.88.0.0/17 -interface utun4",
		"route -n add -inet -net 10.88.128.0/17 -interface utun4",
	}
	if !slices.Equal(route.changed, want) || len(route.table) != 2 {
		t.Errorf("ran %q, and left %v; want %q, the default route and the floor", route.changed,
			route.table, want)
	}
}

// Inside a wider floor, SetRoute routes the range itself through the utun, a /32 by -host, and
// RemoveRoute removes it. The floor stays.
func TestRouteTableInsideFloor(t *testing.T) {
	wide := netip.MustParsePrefix("10.0.0.0/8")
	route := newRouteCmd(map[string]tableEntry{wide.String(): floorAt})
	table := route.routeTable()
	for _, grant := range []netip.Prefix{netip.MustParsePrefix("10.88.0.0/16"),
		netip.MustParsePrefix("10.1.2.3/32")} {
		if err := table.SetRoute(grant, vip); err != nil {
			t.Fatal(err)
		}
		if route.table[grant] != (tableEntry{link: "utun4"}) {
			t.Errorf("%s: %+v, want a route through utun4", grant, route.table[grant])
		}
		if err := table.RemoveRoute(grant, vip); err != nil {
			t.Fatal(err)
		}
	}
	want := []string{
		"route -n add -inet -net 10.88.0.0/16 -interface utun4",
		"route -n delete -inet -net 10.88.0.0/16",
		"route -n add -inet -host 10.1.2.3 -interface utun4",
		"route -n delete -inet -host 10.1.2.3",
	}
	if !slices.Equal(route.changed, want) || route.table[wide] != floorAt || len(route.table) != 2 {
		t.Errorf("ran %q, and left %v; want %q and the floor", route.changed, route.table, want)
	}
}

// Another's reject at the range is a floor, which SetRoute routes over.
func TestRouteTableTheirFloor(t *testing.T) {
	grant := netip.MustParsePrefix("10.88.0.0/16")
	theirs := tableEntry{gateway: "192.0.2.1", link: "en0", reject: true}
	route := newRouteCmd(map[string]tableEntry{grant.String(): theirs})
	if err := route.routeTable().SetRoute(grant, vip); err != nil || route.table[grant] != theirs ||
		len(route.table) != 4 {
		t.Errorf("SetRoute over another's reject: %v, and left %v", err, route.table)
	}
}

// Another's route at the range is no floor: SetRoute fails and names it, and RemoveRoute leaves
// it. So do they a route through another utun.
func TestRouteTableTheirRoute(t *testing.T) {
	grant := netip.MustParsePrefix("10.88.0.0/16")
	for entry, name := range map[tableEntry]string{
		{gateway: "192.168.1.254", link: "en0"}: "a route by 192.168.1.254 on en0, " +
			"flags <UP,DONE,STATIC,GATEWAY>",
		{link: "utun9"}: "a route on utun9, flags <UP,DONE,STATIC>",
	} {
		route := newRouteCmd(map[string]tableEntry{grant.String(): entry})
		table := route.routeTable()
		if err := table.SetRoute(grant, vip); err == nil || err.Error() != "10.88.0.0/16 holds "+
			name+", another's route: ikeward routes nothing over it" {
			t.Errorf("SetRoute over %s: %v", name, err)
		}
		if err := table.RemoveRoute(grant, vip); err != nil {
			t.Errorf("RemoveRoute of %s: %v", name, err)
		}
		if len(route.changed) > 0 || route.table[grant] != entry {
			t.Errorf("over %s, ran %q, and left %+v", name, route.changed, route.table[grant])
		}
	}
}

// SetRoute and RemoveRoute fail without a virtual address, and SetRoute where no utun holds it or
// a /32 is a floor.
func TestRouteTableErrors(t *testing.T) {
	grant, host := netip.MustParsePrefix("10.88.0.0/16"), netip.MustParsePrefix("10.1.2.3/32")
	noVIP := "strongSwan names no virtual address, by which ikeward finds the tunnel's utun"
	for _, test := range []struct {
		name string
		do   func(RouteTable) error
		want string
	}{
		{"no address", func(r RouteTable) error { return r.SetRoute(grant, netip.Addr{}) }, noVIP},
		{"no address down", func(r RouteTable) error { return r.RemoveRoute(grant, netip.Addr{}) },
			noVIP},
		{"no utun", func(r RouteTable) error {
			return r.SetRoute(grant, netip.MustParseAddr("203.0.113.131"))
		}, "no utun holds 203.0.113.131, the virtual address"},
		{"a /32 floor", func(r RouteTable) error {
			return errors.Join(r.SetFloor(host), r.SetRoute(host, vip))
		}, "10.1.2.3/32 is a floor, and a /32 has no halves to route over it"},
	} {
		if err := test.do(newRouteCmd(nil).routeTable()); err == nil || err.Error() != test.want {
			t.Errorf("%s: %v, want %s", test.name, err, test.want)
		}
	}
}

// Say uninstall or a person's route(8) removed the floor at the range. RemoveRoute still removes
// the halves that SetRoute routed over it, and leaves a half through another link.
func TestRouteTableFloorGone(t *testing.T) {
	route := newRouteCmd(nil)
	table, grant := route.routeTable(), netip.MustParsePrefix("10.88.0.0/16")
	for _, step := range []func() error{
		func() error { return table.SetFloor(grant) },
		func() error { return table.SetRoute(grant, vip) },
		func() error { _, err := table.RemoveFloor(grant); return err },
	} {
		if err := step(); err != nil {
			t.Fatal(err)
		}
	}
	high := netip.MustParsePrefix("10.88.128.0/17")
	route.table[high] = tableEntry{link: "utun5"}
	if err := table.RemoveRoute(grant, vip); err != nil {
		t.Fatal(err)
	}
	if len(route.table) != 2 || route.table[high] != (tableEntry{link: "utun5"}) {
		t.Errorf("left %v, want the default route and a half through utun5", route.table)
	}
}

// MoveRoute takes the route from the utun that holds one address to the one that holds another.
// That is the range inside a wider floor, or its halves over a floor at it. The floor stays. A utun
// that ended with its routes leaves nothing to take.
func TestRouteTableMove(t *testing.T) {
	wide, grant := netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("10.88.0.0/16")
	floors := netip.MustParsePrefix("10.99.0.0/16")
	route := newRouteCmd(map[string]tableEntry{wide.String(): floorAt, floors.String(): floorAt})
	table := route.routeTable()
	for _, p := range []netip.Prefix{grant, floors} {
		if err := table.SetRoute(p, vip); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range []netip.Prefix{grant, floors} {
		if err := table.MoveRoute(p, vip, newVIP); err != nil {
			t.Fatalf("MoveRoute(%s): %v", p, err)
		}
	}
	want := []string{
		"route -n delete -inet -net 10.88.0.0/16",
		"route -n add -inet -net 10.88.0.0/16 -interface utun5",
		"route -n delete -inet -net 10.99.0.0/17",
		"route -n delete -inet -net 10.99.128.0/17",
		"route -n add -inet -net 10.99.0.0/17 -interface utun5",
		"route -n add -inet -net 10.99.128.0/17 -interface utun5",
	}
	if got := route.changed[3:]; !slices.Equal(got, want) {
		t.Errorf("ran %q, want %q", got, want)
	}
	if route.table[grant] != (tableEntry{link: "utun5"}) || route.table[wide] != floorAt ||
		route.table[floors] != floorAt {
		t.Errorf("left %v, want the route through utun5 and the floors", route.table)
	}
	route = newRouteCmd(map[string]tableEntry{wide.String(): floorAt})
	table = route.routeTable()
	route.end()
	if err := table.MoveRoute(grant, vip, newVIP); err != nil || route.table[grant] !=
		(tableEntry{link: "utun5"}) {
		t.Errorf("MoveRoute from an utun that ended: %v, and left %v", err, route.table)
	}
}

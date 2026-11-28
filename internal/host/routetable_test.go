package host

import (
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

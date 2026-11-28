package host

import (
	"errors"
	"net/netip"
	"testing"
)

// IsFloor finds a reject route at the prefix alone, another's too. Routes finds the prefix routed
// through the link, by its own route or by its halves' over a floor, nested floors too, and no
// other route.
func TestRouteTableReads(t *testing.T) {
	utun := tableEntry{link: "utun4"}
	route := newRouteCmd(map[string]tableEntry{
		"10.88.0.0/16": floorAt, "10.88.0.0/17": utun, "10.88.128.0/17": utun,
		"10.89.0.0/16": floorAt, "10.89.0.0/17": utun,
		"10.90.0.0/16": utun,
		"10.91.0.0/16": floorAt, "10.91.0.0/17": floorAt, "10.91.0.0/18": utun,
		"10.91.64.0/18": utun, "10.91.128.0/17": utun,
		"10.92.0.0/16": {gateway: "192.168.1.254", link: "en0"},
	})
	table := route.routeTable()
	for _, test := range []struct {
		dst          string
		floor, route bool
	}{
		{"10.88.0.0/16", true, true},
		{"10.89.0.0/16", true, false},
		{"10.90.0.0/16", false, true},
		{"10.91.0.0/16", true, true},
		{"10.92.0.0/16", false, false},
		{"10.93.0.0/16", false, false},
		{"10.88.0.0/17", false, true},
	} {
		dst := netip.MustParsePrefix(test.dst)
		if floor, err := table.IsFloor(dst); floor != test.floor || err != nil {
			t.Errorf("IsFloor(%s) = %v, %v; want %v", dst, floor, err, test.floor)
		}
		if routed, err := table.Routes(dst, "utun4"); routed != test.route || err != nil {
			t.Errorf("Routes(%s, utun4) = %v, %v; want %v", dst, routed, err, test.route)
		}
		if routed, err := table.Routes(dst, "utun5"); routed || err != nil {
			t.Errorf("Routes(%s, utun5) = %v, %v; want false", dst, routed, err)
		}
	}
	if len(route.changed) > 0 {
		t.Errorf("the reads ran %q", route.changed)
	}
	route.errs = map[string]error{
		"route -n get -inet -net 10.88.128.0/17": errors.New("exit status 2")}
	if _, err := table.Routes(netip.MustParsePrefix("10.88.0.0/16"), "utun4"); err == nil {
		t.Error("Routes reads no route, and fails nothing")
	}
}

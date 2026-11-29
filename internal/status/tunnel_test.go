package status

import (
	"net/netip"
	"slices"
	"testing"
)

// Grants finds whether an IKE SA that is up with its CHILD SA of the connection grants a range,
// as updown asks while an SA of the connection goes down.
func TestGrants(t *testing.T) {
	sa := func(state, child string, remote ...string) IKESA {
		return IKESA{State: state, VIPs: []string{"203.0.113.130"},
			Children: []ChildSA{{Name: "ikeward", State: child, RemoteTS: remote}}}
	}
	granted := []string{"192.0.2.0/24", "198.18.0.0/24"}
	for _, test := range []struct {
		name string
		sas  []IKESA
		want bool
	}{
		{"up", []IKESA{sa("ESTABLISHED", "INSTALLED", granted...)}, true},
		{"rekeying", []IKESA{sa("REKEYING", "REKEYING", granted...)}, true},
		{"the one with its child", []IKESA{sa("ESTABLISHED", "CREATED", granted...),
			sa("ESTABLISHED", "INSTALLED", "fd00::/8", "198.18.0.0/24[tcp/80]")}, true},
		{"another range", []IKESA{sa("ESTABLISHED", "INSTALLED", "192.0.2.0/24")}, false},
		{"none", nil, false},
		{"connecting", []IKESA{sa("CONNECTING", "CREATED", granted...)}, false},
		{"deleting", []IKESA{sa("DELETING", "INSTALLED", granted...)}, false},
		{"child deleted", []IKESA{sa("ESTABLISHED", "DELETED", granted...)}, false},
		{"no child", []IKESA{{State: "ESTABLISHED", VIPs: []string{"203.0.113.130"}}}, false},
		{"other child", []IKESA{{State: "ESTABLISHED", Children: []ChildSA{{Name: "other",
			State: "INSTALLED", RemoteTS: granted}}}}, false},
	} {
		if got := Grants(test.sas, netip.MustParsePrefix("198.18.0.0/24")); got != test.want {
			t.Errorf("%s: %v, want %v", test.name, got, test.want)
		}
	}
}

// Ranges reads the IPv4 subnets of strongSwan's traffic selectors, once each and in order. A
// range of addresses takes the least subnet that holds it, as updown's PLUTO_PEER_CLIENT does.
func TestRanges(t *testing.T) {
	got := Ranges([]string{"192.0.2.0/24", "198.18.0.0/24[tcp/http]", "192.0.2.0/24[udp]",
		"10.0.0.1..10.0.0.5", "10.0.1.0..10.0.1.255", "0.0.0.0..255.255.255.255", "0.0.0.0/0",
		"203.0.113.7/24", "fd00::/8", "fd00::1..fd00::5", "10.0.0.1..fd00::1", "dynamic", ""})
	var want []netip.Prefix
	for _, p := range []string{"192.0.2.0/24", "198.18.0.0/24", "10.0.0.0/29", "10.0.1.0/24",
		"0.0.0.0/0", "203.0.113.0/24"} {
		want = append(want, netip.MustParsePrefix(p))
	}
	if !slices.Equal(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
}

// Granter names the address that the server assigned the SA that grants a range. That is the zero
// address where the SA holds no IPv4 one. Granter says whether an SA grants the range.
func TestGranter(t *testing.T) {
	sa := func(state string, vips ...string) IKESA {
		return IKESA{State: state, VIPs: vips, Children: []ChildSA{{Name: "ikeward",
			State: "INSTALLED", RemoteTS: []string{"198.18.0.0/24"}}}}
	}
	vip := netip.MustParseAddr("203.0.113.131")
	for _, test := range []struct {
		name string
		sas  []IKESA
		want netip.Addr
		ok   bool
	}{
		{"the SA", []IKESA{sa("ESTABLISHED", "fd00::1", "203.0.113.131")}, vip, true},
		{"the one that is up", []IKESA{sa("DELETING", "203.0.113.130"),
			sa("ESTABLISHED", "203.0.113.131")}, vip, true},
		{"no address", []IKESA{sa("ESTABLISHED", "fd00::1")}, netip.Addr{}, true},
		{"none", []IKESA{sa("DELETING", "203.0.113.130")}, netip.Addr{}, false},
	} {
		got, ok := Granter(test.sas, netip.MustParsePrefix("198.18.0.0/24"))
		if got != test.want || ok != test.ok {
			t.Errorf("%s: %v, %v; want %v, %v", test.name, got, ok, test.want, test.ok)
		}
	}
}

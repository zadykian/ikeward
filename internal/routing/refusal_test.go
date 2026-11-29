package routing

import (
	"net/netip"
	"testing"
)

// Refusal allows a range of /8 or longer that holds no server's address. It refuses one wider than
// /8, as every address or half of it, and one that holds a server's address, at its edges too. A
// range beside the server's, or an IPv6 server's address, changes nothing.
func TestRefusal(t *testing.T) {
	const wide = "wider than /8, it would take the server's own traffic"
	holds := "it holds 198.51.100.10, the VPN server's address"
	servers := []netip.Addr{netip.MustParseAddr("fd00::1"), server}
	for dst, want := range map[string]string{
		"10.0.0.0/8": "", "11.0.0.0/8": "", "10.0.0.0/7": wide, "0.0.0.0/0": wide,
		"0.0.0.0/1": wide, "128.0.0.0/1": wide, "10.88.0.0/16": "", "198.51.100.0/24": holds,
		"198.51.100.10/32": holds, "198.51.100.8/29": holds, "198.51.101.0/24": "",
		"198.51.100.0/29": "", "198.51.100.11/32": "", "198.0.0.0/8": holds,
	} {
		if got := Refusal(netip.MustParsePrefix(dst), servers); got != want {
			t.Errorf("%s: %q, want %q", dst, got, want)
		}
	}
	mapped := []netip.Addr{netip.MustParseAddr("::ffff:198.51.100.10")}
	if got := Refusal(netip.MustParsePrefix("198.51.100.0/24"), mapped); got != holds {
		t.Errorf("a mapped server's address: %q, want %q", got, holds)
	}
}

// Halves are a prefix's two halves, one bit longer, of its network. A /32 has none.
func TestHalves(t *testing.T) {
	for p, want := range map[string][2]string{
		"192.0.2.0/24":  {"192.0.2.0/25", "192.0.2.128/25"},
		"192.0.2.77/24": {"192.0.2.0/25", "192.0.2.128/25"},
		"10.0.0.0/8":    {"10.0.0.0/9", "10.128.0.0/9"},
		"10.88.0.0/16":  {"10.88.0.0/17", "10.88.128.0/17"},
		"10.1.2.2/31":   {"10.1.2.2/32", "10.1.2.3/32"},
		"10.1.2.3/32":   {},
	} {
		lo, hi, ok := Halves(netip.MustParsePrefix(p))
		if got := [2]string{lo.String(), hi.String()}; ok != (want[0] != "") || ok && got != want {
			t.Errorf("%s: %s, %v; want %s", p, got, ok, want)
		}
	}
}

// macOS takes a floor that has halves, and refuses a /32, naming the /31 that holds it.
func TestMacOSFloorRefusal(t *testing.T) {
	for floor, want := range map[string]string{
		"10.0.0.0/8": "", "192.0.2.0/24": "", "10.1.2.2/31": "",
		"10.1.2.3/32": "a /32 has no halves in macOS's one table, so a grant's route would " +
			"replace it: give its /31, 10.1.2.2/31",
		"192.0.2.0/32": "a /32 has no halves in macOS's one table, so a grant's route would " +
			"replace it: give its /31, 192.0.2.0/31",
	} {
		if got := MacOSFloorRefusal(netip.MustParsePrefix(floor)); got != want {
			t.Errorf("%s: %q, want %q", floor, got, want)
		}
	}
}

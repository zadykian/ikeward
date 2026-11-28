package host

import (
	"errors"
	"net/netip"
	"testing"
)

// macLinks are a Mac's links as fakeLinks gives them: the loopback, the uplink, a utun of macOS's
// own, and charon's, which holds the virtual address.
var macLinks = []linkAddrs{
	{"lo0", parsePrefixes("127.0.0.1/8", "::1/128")},
	{"en0", parsePrefixes("192.168.1.20/24")},
	{"utun0", parsePrefixes("fe80::1/64")},
	{"utun4", parsePrefixes("203.0.113.130/32")},
}

// parsePrefixes are addrs, each a prefix.
func parsePrefixes(addrs ...string) []netip.Prefix {
	out := make([]netip.Prefix, 0, len(addrs))
	for _, a := range addrs {
		out = append(out, netip.MustParsePrefix(a))
	}
	return out
}

// fakeLinks lists macLinks, or fails with err.
func fakeLinks(err error) func() ([]linkAddrs, error) {
	return func() ([]linkAddrs, error) { return macLinks, err }
}

// Holding names the utun that holds the address, and no link of another kind, as the uplink.
func TestUtunsHolding(t *testing.T) {
	utuns := Utuns{list: fakeLinks(nil)}
	for addr, want := range map[string]string{"203.0.113.130": "utun4", "192.168.1.20": "",
		"127.0.0.1": "", "198.51.100.1": ""} {
		name, ok, err := utuns.Holding(netip.MustParseAddr(addr))
		if name != want || ok != (want != "") || err != nil {
			t.Errorf("Holding(%s): %q, %v, %v; want %q", addr, name, ok, err, want)
		}
	}
}

// Holding fails where the links cannot be listed, and says so.
func TestUtunsHoldingError(t *testing.T) {
	utuns := Utuns{list: fakeLinks(errors.New("route ip+net: invalid argument"))}
	_, ok, err := utuns.Holding(netip.MustParseAddr("203.0.113.130"))
	if want := "cannot list the links: route ip+net: invalid argument"; ok || err == nil ||
		err.Error() != want {
		t.Errorf("Holding: %v, %v; want %s", ok, err, want)
	}
}

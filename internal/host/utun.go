package host

import (
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strings"
)

// Utuns are macOS's tunnel links, named utun and a number. charon takes one as it connects, and no
// name is fixed. The tunnel's link is the utun that holds the virtual address, which VICI's
// local-vips gives.
type Utuns struct {
	// list lists the links with their addresses: the system's where nil. Tests give a fake.
	list func() ([]linkAddrs, error)
}

// linkAddrs is a link, by name, and its addresses.
type linkAddrs struct {
	name  string
	addrs []netip.Prefix
}

// Holding returns the name of the utun that holds addr, and whether one does. A link of another
// kind, as the uplink, is not the tunnel's, whatever it holds.
func (u Utuns) Holding(addr netip.Addr) (string, bool, error) {
	list := u.list
	if list == nil {
		list = systemUtuns
	}
	links, err := list()
	if err != nil {
		return "", false, fmt.Errorf("cannot list the links: %w", err)
	}
	for _, l := range links {
		held := slices.ContainsFunc(l.addrs, func(p netip.Prefix) bool { return p.Addr() == addr })
		if strings.HasPrefix(l.name, "utun") && held {
			return l.name, true, nil
		}
	}
	return "", false, nil
}

// systemUtuns are the system's utuns, with their addresses.
func systemUtuns() ([]linkAddrs, error) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil, reason(err)
	}
	var out []linkAddrs
	for _, iface := range ifaces {
		if !strings.HasPrefix(iface.Name, "utun") {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", iface.Name, reason(err))
		}
		l := linkAddrs{name: iface.Name}
		for _, a := range addrs {
			n, _ := a.(*net.IPNet)
			if p, ok := prefix(n); ok {
				l.addrs = append(l.addrs, p)
			}
		}
		out = append(out, l)
	}
	return out, nil
}

// prefix is n as a prefix, where n is one.
func prefix(n *net.IPNet) (netip.Prefix, bool) {
	if n == nil {
		return netip.Prefix{}, false
	}
	addr, ok := netip.AddrFromSlice(n.IP)
	ones, bits := n.Mask.Size()
	if !ok || bits == 0 {
		return netip.Prefix{}, false
	}
	return netip.PrefixFrom(addr.Unmap(), ones), true
}

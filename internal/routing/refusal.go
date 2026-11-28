package routing

import (
	"fmt"
	"net/netip"
)

// MinBits is the shortest prefix of a range that ikeward routes through the tunnel: /8, as of
// 10.0.0.0/8, the widest private block. Rule 32001 passes over a route to 0.0.0.0/0 alone. A wider
// grant, as 0.0.0.0/1 with 128.0.0.0/1, would take the server's traffic to the Internet into the
// tunnel. Its floors would cut that traffic off while the tunnel is down.
const MinBits = 8

// Refusal says why ikeward neither routes dst through the tunnel nor makes a floor of it, or
// nothing where it may. dst is wider than MinBits, or holds an address of servers, the VPN
// server's. A route there would take IKE's and ESP's own packets into the tunnel, and a floor
// would keep the tunnel from coming up again, from boot on.
func Refusal(dst netip.Prefix, servers []netip.Addr) string {
	if dst.Bits() < MinBits {
		return fmt.Sprintf("wider than /%d, it would take the server's own traffic", MinBits)
	}
	for _, a := range servers {
		if dst.Contains(a.Unmap()) {
			return fmt.Sprintf("it holds %s, the VPN server's address", a.Unmap())
		}
	}
	return ""
}

// Halves are p's two halves, one bit longer, of its network, and whether it has them: a /32 has
// none. On macOS, which has one table, they route a range over its floor, as they win by length.
func Halves(p netip.Prefix) (netip.Prefix, netip.Prefix, bool) {
	p = p.Masked()
	if !p.IsValid() || p.Bits() >= p.Addr().BitLen() {
		return netip.Prefix{}, netip.Prefix{}, false
	}
	high := p.Addr().AsSlice()
	high[p.Bits()/8] |= 0x80 >> (p.Bits() % 8)
	addr, _ := netip.AddrFromSlice(high)
	return netip.PrefixFrom(p.Addr(), p.Bits()+1), netip.PrefixFrom(addr, p.Bits()+1), true
}

// MacOSFloorRefusal says why macOS's install refuses floor, or nothing where it takes it. A /32
// has no halves, so a grant's route would replace it, and a dead charon would leave the address in
// the clear. The /31 that holds it has halves.
func MacOSFloorRefusal(floor netip.Prefix) string {
	if _, _, ok := Halves(floor); ok {
		return ""
	}
	wider := netip.PrefixFrom(floor.Addr(), floor.Bits()-1).Masked()
	return fmt.Sprintf("a /%d has no halves in macOS's one table, so a grant's route would "+
		"replace it: give its /%d, %s", floor.Bits(), wider.Bits(), wider)
}

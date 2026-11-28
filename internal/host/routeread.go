package host

import (
	"net/netip"

	"github.com/zadykian/ikeward/internal/routing"
)

// IsFloor is whether dst's own route is a reject, a floor, ikeward's or another's. status reads it.
func (r RouteTable) IsFloor(dst netip.Prefix) (bool, error) {
	route, ok, err := r.get(dst.Masked())
	return ok && route.reject(), err
}

// Routes is whether dst goes through link: by its own route, or over a floor at dst by its halves',
// as SetRoute routes them. status reads it.
func (r RouteTable) Routes(dst netip.Prefix, link string) (bool, error) {
	route, ok, err := r.get(dst.Masked())
	switch {
	case err != nil || !ok:
		return false, err
	case !route.reject():
		return route.link == link, nil
	}
	low, high, halved := routing.Halves(dst.Masked())
	if !halved {
		return false, nil
	}
	if routed, err := r.Routes(low, link); !routed || err != nil {
		return false, err
	}
	return r.Routes(high, link)
}

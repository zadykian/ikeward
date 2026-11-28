package host

import (
	"errors"
	"fmt"
	"net/netip"

	"github.com/zadykian/ikeward/internal/install"
	"github.com/zadykian/ikeward/internal/routing"
)

// RouteTable is macOS's one routing table, through route(8): one route to a prefix at most. A
// floor is a reject route on lo0, and a range's route lies over it by length, through the utun.
// route get reads a prefix's route before each add or delete, so that another's stays.
type RouteTable struct {
	// Runner runs route(8).
	Runner install.Runner
	// Utuns find the utun that holds the virtual address.
	Utuns Holder
}

// Holder finds the link that holds an address: Utuns on a Mac, and lo0 in tests/macos, as CI's
// runner has no tunnel.
type Holder interface {
	// Holding returns the name of the link that holds addr, and whether one does.
	Holding(addr netip.Addr) (name string, ok bool, err error)
}

// lo0Gateway is a floor's gateway, which puts its reject route on lo0, so that it outlives the
// utun.
const lo0Gateway = "127.0.0.1"

// SetFloor makes dst a reject route, and leaves one that is there, of ikeward's or another's. It
// fails where another route goes to dst.
func (r RouteTable) SetFloor(dst netip.Prefix) error {
	dst = dst.Masked()
	route, ok, err := r.get(dst)
	switch {
	case err != nil:
		return err
	case !ok:
		return r.add(dst, lo0Gateway, "-reject")
	case route.reject():
		return nil
	}
	return fmt.Errorf("%s holds %s, which is no floor: ikeward leaves it", dst, route)
}

// RemoveFloor removes dst's reject route, and returns whether it did. It leaves any other route.
func (r RouteTable) RemoveFloor(dst netip.Prefix) (bool, error) {
	dst = dst.Masked()
	route, ok, err := r.get(dst)
	if err != nil || !ok || !route.reject() {
		return false, err
	}
	return true, r.remove(dst)
}

// SetRoute routes dst through the utun that holds src, the virtual address. Over a floor at dst, it
// routes dst's halves.
func (r RouteTable) SetRoute(dst netip.Prefix, src netip.Addr) error {
	link, held, err := r.utun(src)
	if err != nil {
		return err
	}
	if !held {
		return fmt.Errorf("no utun holds %s, the virtual address", src)
	}
	return r.over(dst.Masked(), link)
}

// over routes p through link where p has no route, and its halves where p is a floor. A route
// through link is there already. It fails on any other route.
func (r RouteTable) over(p netip.Prefix, link string) error {
	route, ok, err := r.get(p)
	switch {
	case err != nil:
		return err
	case !ok:
		return r.add(p, "-interface", link)
	case route.reject():
		low, high, halved := routing.Halves(p)
		if !halved {
			return fmt.Errorf("%s is a floor, and a /%d has no halves to route over it", p,
				p.Bits())
		}
		if err := r.over(low, link); err != nil {
			return err
		}
		return r.over(high, link)
	case route.link == link:
		return nil
	}
	return fmt.Errorf("%s holds %s, another's route: ikeward routes nothing over it", p, route)
}

// MoveRoute moves the route to dst from the utun that holds from to the one that holds to. A
// reauthentication gives the new SA its own utun, and ends the old one. The old route goes first,
// as a prefix holds one route: dst's floor lies under both.
func (r RouteTable) MoveRoute(dst netip.Prefix, from, to netip.Addr) error {
	if err := r.RemoveRoute(dst, from); err != nil {
		return err
	}
	return r.SetRoute(dst, to)
}

// RemoveRoute removes the route to dst through the utun that holds src, or its halves' over a
// floor at dst, which stays. Where no utun holds src, XNU dropped its routes with it.
func (r RouteTable) RemoveRoute(dst netip.Prefix, src netip.Addr) error {
	link, held, err := r.utun(src)
	if err != nil || !held {
		return err
	}
	return r.off(dst.Masked(), link, true)
}

// off removes p's route through link, or its halves' where p is a floor, and leaves any other. As
// top, p is the grant itself, and no route at it may mean that its floor went: its halves go.
func (r RouteTable) off(p netip.Prefix, link string, top bool) error {
	route, ok, err := r.get(p)
	switch {
	case err != nil || !ok && !top:
		return err
	case !ok || route.reject():
		low, high, halved := routing.Halves(p)
		if !halved {
			return nil
		}
		return errors.Join(r.off(low, link, false), r.off(high, link, false))
	case route.link == link:
		return r.remove(p)
	}
	return nil
}

// utun is the name of the utun that holds src, and whether one does.
func (r RouteTable) utun(src netip.Addr) (string, bool, error) {
	if !src.IsValid() {
		return "", false, errors.New("strongSwan names no virtual address, by which ikeward " +
			"finds the tunnel's utun")
	}
	return r.Utuns.Holding(src)
}

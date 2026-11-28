package host

import (
	"fmt"
	"net/netip"

	"github.com/zadykian/ikeward/internal/install"
)

// RouteTable is macOS's one routing table, through route(8): one route to a prefix at most. A
// floor is a reject route on lo0, and a range's route lies over it by length, through the utun.
// route get reads a prefix's route before each add or delete, so that another's stays.
type RouteTable struct {
	// Runner runs route(8).
	Runner install.Runner
	// Utuns find the utun that holds the virtual address.
	Utuns Utuns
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

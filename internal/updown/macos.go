package updown

import (
	"context"
	"fmt"
	"net/netip"

	"github.com/zadykian/ikeward/internal/files"
	"github.com/zadykian/ikeward/internal/routing"
)

// macOS routes dst, a grant, where it lies inside a floor of the settings, those of install. A
// route outside every floor would lie over nothing in macOS's one table, and go in the clear once
// the tunnel goes down. macOS refuses it, as routing.Refusal does.
func (s System) macOS(ctx context.Context, verb string, dst netip.Prefix) error {
	settings, err := routing.ReadMacOSSettings(s.Files)
	if err != nil {
		return err
	}
	floor, ok := inside(settings.Floors, dst)
	switch {
	case !ok:
		return s.printf("Refused %s, which the server granted: it lies inside no floor of %s\n",
			dst, files.MacOSSettings)
	case verb == Down:
		return s.down(ctx, dst)
	}
	if err := s.Route.SetRoute(dst, s.source()); err != nil {
		return fmt.Errorf("cannot route %s%s: %w", dst, s.in(), err)
	}
	return s.printf("Routed %s%s, inside the floor %s\n", dst, s.in(), floor)
}

// inside is the first of floors that holds dst whole, and whether one does.
func inside(floors []netip.Prefix, dst netip.Prefix) (netip.Prefix, bool) {
	for _, f := range floors {
		if f.Bits() <= dst.Bits() && f.Contains(dst.Addr()) {
			return f, true
		}
	}
	return netip.Prefix{}, false
}

// in names where a grant's route goes, for the line that sets it: through files.Link in
// files.Table, or on macOS through the tunnel's utun.
func (s System) in() string {
	if s.MacOS {
		return " through the tunnel's utun"
	}
	return fmt.Sprintf(" through %s in table %d", files.Link, files.Table)
}

// from says where a route to a grant went, as a line that removes it names it.
func (s System) from() string {
	if s.MacOS {
		return " through the tunnel's utun"
	}
	return fmt.Sprintf(" through %s from table %d", files.Link, files.Table)
}

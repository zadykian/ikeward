package status

import (
	"fmt"
	"net/netip"
	"strings"

	"github.com/zadykian/ikeward/internal/files"
)

// address is the address check: a utun holds the address the server assigned, which charon puts
// there. It returns that utun's name too, or "".
func (m MacOS) address(t tunnel) (Result, string) {
	r := Result{Name: "address"}
	if !t.vip.IsValid() {
		r.Detail = "no address from the server to look for on a utun: " + t.noAddress()
		return r, ""
	}
	link, held, err := m.Links.Holding(t.vip)
	switch {
	case err != nil:
		r.Detail = "cannot read the utuns' addresses: " + err.Error()
		return r, ""
	case !held:
		r.Detail = "no utun holds " + t.vip.String()
		return r, ""
	}
	r.OK = true
	r.Detail = fmt.Sprintf("%s is on %s", t.vip, link)
	return r, link
}

// floor is the floor check: each floor of the settings is a reject route, which keeps the remote
// network's traffic off the default route while the tunnel is down.
func (m MacOS) floor(settings files.Settings) Result {
	r := Result{Name: FloorCheck}
	if len(settings.Floors) == 0 {
		r.Detail = "the settings name no floor, which install needs on macOS"
		return r
	}
	var missing []netip.Prefix
	for _, p := range settings.Floors {
		floor, err := m.Table.IsFloor(p)
		if err != nil {
			r.Detail = fmt.Sprintf("cannot read the route to %s: %v", p, err)
			return r
		}
		if !floor {
			missing = append(missing, p)
		}
	}
	if len(missing) > 0 {
		r.Detail = fmt.Sprintf("no reject route at %s: while the tunnel is down, traffic there "+
			"takes the default route", join(missing))
		return r
	}
	r.OK = true
	r.Detail = fmt.Sprintf("the floors reject %s: while the tunnel is down, traffic there goes "+
		"nowhere", join(settings.Floors))
	return r
}

// route is the route check: link takes each range the CHILD SA grants, as updown routes it over
// its floor. updown routes a grant inside a floor of the settings alone, so one outside fails.
func (m MacOS) route(t tunnel, link string, settings files.Settings) Result {
	r := Result{Name: "route"}
	c := t.child()
	if c == nil {
		r.Detail = "no range of the server's to look for: " + t.noChild()
		return r
	}
	granted, refused := t.routed(Ranges(c.RemoteTS))
	if len(granted) == 0 {
		named := c.RemoteTS
		if len(refused) > 0 {
			named = refused
		}
		r.Detail = "the CHILD SA names no IPv4 range of the server's that ikeward routes: " +
			strings.Join(named, ", ")
		return r
	}
	var inside, outside []netip.Prefix
	for _, dst := range granted {
		if inFloor(settings.Floors, dst) {
			inside = append(inside, dst)
		} else {
			outside = append(outside, dst)
		}
	}
	var wrong []string
	if len(outside) > 0 {
		wrong = append(wrong, "outside every floor, updown routes not "+join(outside))
	}
	missing, err := m.unrouted(inside, link)
	switch {
	case err != nil:
		r.Detail = err.Error()
		return r
	case len(inside) > 0 && link == "":
		wrong = append(wrong, "no utun to take "+join(inside))
	case len(missing) > 0:
		wrong = append(wrong, link+" takes not "+join(missing))
	}
	if r.OK = len(wrong) == 0; r.OK {
		r.Detail = link + " takes " + join(inside) + ", inside a floor"
	} else {
		r.Detail = strings.Join(wrong, "; ")
	}
	if len(refused) > 0 {
		r.Detail += "; refused: " + strings.Join(refused, ", ")
	}
	return r
}

// unrouted are those of dsts that link does not take. Where link is "", no utun takes any.
func (m MacOS) unrouted(dsts []netip.Prefix, link string) ([]netip.Prefix, error) {
	if link == "" {
		return dsts, nil
	}
	var missing []netip.Prefix
	for _, dst := range dsts {
		routed, err := m.Table.Routes(dst, link)
		if err != nil {
			return nil, fmt.Errorf("cannot read the route to %s: %w", dst, err)
		}
		if !routed {
			missing = append(missing, dst)
		}
	}
	return missing, nil
}

// inFloor is whether one of floors holds dst whole.
func inFloor(floors []netip.Prefix, dst netip.Prefix) bool {
	for _, f := range floors {
		if f.Bits() <= dst.Bits() && f.Contains(dst.Addr()) {
			return true
		}
	}
	return false
}

// names is the names check: /etc/resolver sends lookups of names under each domain of the settings
// to their resolver, by a file of ikeward's or of another.
func (m MacOS) names(settings files.Settings) Result {
	r := Result{Name: NamesCheck}
	var missing []string
	for _, d := range settings.Domains {
		sends, _, err := m.Names.Sends(d, settings.DNS)
		if err != nil {
			r.Detail = fmt.Sprintf("cannot read /etc/resolver's file of %s: %v", d, err)
			return r
		}
		if !sends {
			missing = append(missing, d)
		}
	}
	if len(missing) > 0 {
		r.Detail = fmt.Sprintf("/etc/resolver sends no lookup under %s to %s",
			strings.Join(missing, ", "), settings.DNS)
		return r
	}
	r.OK = true
	r.Detail = fmt.Sprintf("/etc/resolver sends lookups under %s to %s",
		strings.Join(settings.Domains, ", "), settings.DNS)
	return r
}

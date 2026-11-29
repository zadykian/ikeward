package host

import (
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strings"
)

// routeProgram is route(8) by its path, so that the PATH of the user whose sudo runs ikeward as
// root picks no other. The updown hook that launchd runs has no Homebrew PATH either.
const routeProgram = "/sbin/route"

// notInTable is what route(8) says where the table holds no route to a prefix.
const notInTable = "not in table"

// get reads the route to p alone, and whether there is one. A route to a wider prefix that
// holds p is not p's.
func (r RouteTable) get(p netip.Prefix) (tableRoute, bool, error) {
	args := routeArgs("get", p)
	out, err := r.Runner.Run(routeProgram, args...)
	if err != nil && strings.Contains(err.Error(), notInTable) {
		return tableRoute{}, false, nil
	}
	if err != nil {
		return tableRoute{}, false, fmt.Errorf("route %s: %w", strings.Join(args, " "), err)
	}
	route, ok, err := parseRoute(out)
	if err != nil {
		return tableRoute{}, false, fmt.Errorf("route %s: %w", strings.Join(args, " "), err)
	}
	return route, ok && route.dst == p, nil
}

// add adds the route to p that more gives.
func (r RouteTable) add(p netip.Prefix, more ...string) error {
	args := routeArgs("add", p, more...)
	if _, err := r.Runner.Run(routeProgram, args...); err != nil {
		return fmt.Errorf("route %s: %w", strings.Join(args, " "), err)
	}
	return nil
}

// remove deletes the route to p.
func (r RouteTable) remove(p netip.Prefix) error {
	args := routeArgs("delete", p)
	if _, err := r.Runner.Run(routeProgram, args...); err != nil {
		return fmt.Errorf("route %s: %w", strings.Join(args, " "), err)
	}
	return nil
}

// routeArgs are route(8)'s arguments for verb on the IPv4 prefix p, with numbers alone: -host for
// a /32, which has no mask, and -net for any other.
func routeArgs(verb string, p netip.Prefix, more ...string) []string {
	dst := []string{"-net", p.String()}
	if p.IsSingleIP() {
		dst = []string{"-host", p.Addr().String()}
	}
	return append(append([]string{"-n", verb, "-inet"}, dst...), more...)
}

// tableRoute is a route of macOS's table as route get prints it.
type tableRoute struct {
	// dst is the route's prefix.
	dst netip.Prefix
	// gateway is its gateway, empty where it has none.
	gateway string
	// link is the interface it goes out of.
	link string
	// flags are its flags, as UP and REJECT.
	flags []string
}

// reject is whether the route is a reject route, as a floor is.
func (t tableRoute) reject() bool { return slices.Contains(t.flags, "REJECT") }

// String names the route as route get gives it, so that an error names another's.
func (t tableRoute) String() string {
	by := ""
	if t.gateway != "" {
		by = " by " + t.gateway
	}
	return fmt.Sprintf("a route%s on %s, flags <%s>", by, t.link, strings.Join(t.flags, ","))
}

// parseRoute reads route get's output, and whether it names a route. A host route has no mask
// line, and the default route's destination and mask are "default".
func parseRoute(out string) (tableRoute, bool, error) {
	fields := map[string]string{}
	for line := range strings.Lines(out) {
		if key, value, ok := strings.Cut(line, ":"); ok {
			fields[strings.TrimSpace(key)] = strings.TrimSpace(value)
		}
	}
	dst, ok := fields["destination"]
	if !ok {
		return tableRoute{}, false, nil
	}
	addr, err := routeAddr(dst)
	if err != nil {
		return tableRoute{}, false, fmt.Errorf("destination %q is no IPv4 address", dst)
	}
	bits, err := maskBits(fields["mask"])
	if err != nil {
		return tableRoute{}, false, err
	}
	route := tableRoute{dst: netip.PrefixFrom(addr, bits).Masked(), gateway: fields["gateway"],
		link: fields["interface"]}
	if flags := strings.Trim(fields["flags"], "<>"); flags != "" {
		route.flags = strings.Split(flags, ",")
	}
	return route, true, nil
}

// routeAddr is route get's IPv4 destination, where "default" is 0.0.0.0.
func routeAddr(s string) (netip.Addr, error) {
	if s == "default" {
		return netip.IPv4Unspecified(), nil
	}
	addr, err := netip.ParseAddr(s)
	if err == nil && !addr.Is4() {
		err = fmt.Errorf("%s is IPv6", s)
	}
	return addr, err
}

// maskBits is the length of route get's mask: 32 where there is none, as for a host route, and 0
// for "default".
func maskBits(mask string) (int, error) {
	switch mask {
	case "":
		return 32, nil
	case "default":
		return 0, nil
	}
	addr, err := netip.ParseAddr(mask)
	if err == nil && addr.Is4() {
		raw := addr.As4()
		if ones, bits := net.IPMask(raw[:]).Size(); bits == 32 {
			return ones, nil
		}
	}
	return 0, fmt.Errorf("mask %q is no IPv4 netmask", mask)
}

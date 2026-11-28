package status

import (
	"errors"
	"net/netip"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ikeward/internal/files"
)

// macChanges change the fakes of onMac, and the lines they name, by check, differ from macLines.
var macChanges = []struct {
	name  string
	setUp func(f *macFakes)
	want  map[string]string
}{
	{"no utun", func(f *macFakes) { f.links.holding = nil }, map[string]string{
		"address": "FAIL  address   no utun holds 203.0.113.130",
		"route":   "FAIL  route     no utun to take 10.88.0.0/16",
	}},
	{"utuns unread", func(f *macFakes) { f.links.err = errors.New("no permission") },
		map[string]string{
			"address": "FAIL  address   cannot read the utuns' addresses: no permission",
			"route":   "FAIL  route     no utun to take 10.88.0.0/16",
		}},
	{"no floor", func(f *macFakes) { f.table.floors = nil }, map[string]string{
		"floor": "FAIL  floor     no reject route at 10.88.0.0/16: while the tunnel is down, " +
			"traffic there takes the default route",
	}},
	{"no route", func(f *macFakes) { f.table.routes = nil }, map[string]string{
		"route": "FAIL  route     utun4 takes not 10.88.0.0/16",
	}},
	{"table unread", func(f *macFakes) { f.table.err = errors.New("exit status 2") },
		map[string]string{
			"floor": "FAIL  floor     cannot read the route to 10.88.0.0/16: exit status 2",
			"route": "FAIL  route     cannot read the route to 10.88.0.0/16: exit status 2",
		}},
	{"resolver", func(f *macFakes) { f.resolver.err = errors.New("i/o timeout") },
		map[string]string{"resolver": "FAIL  resolver  192.0.2.10 gives no address for " +
			"example.test: i/o timeout"}},
	{"another's file", func(f *macFakes) { f.names.files["example.test"] = nameFile{true, false} },
		nil},
	{"no file", func(f *macFakes) { f.names.files = nil }, map[string]string{
		"names": "FAIL  names     /etc/resolver sends no lookup under example.test to " +
			"192.0.2.10",
	}},
	{"files unread", func(f *macFakes) { f.names.err = errors.New("permission denied") },
		map[string]string{"names": "FAIL  names     cannot read /etc/resolver's file of " +
			"example.test: permission denied"}},
	{"no settings", func(f *macFakes) { f.files.files = nil }, map[string]string{
		"floor":    "FAIL  floor     " + noSettings,
		"route":    "FAIL  route     " + noSettings,
		"resolver": "FAIL  resolver  " + noSettings,
		"names":    "FAIL  names     " + noSettings,
	}},
}

// Each check fails on its own, says why, and the resolver is not asked where one before it failed.
func TestMacOSChecks(t *testing.T) {
	for _, test := range macChanges {
		t.Run(test.name, func(t *testing.T) {
			f := onMac()
			test.setUp(f)
			report, err := f.system().Check(t.Context())
			if err != nil || report.Off || report.Neither != "" {
				t.Fatalf("Check = %+v, %v; want the VPN on", report, err)
			}
			want, failed := macExpect(test.want)
			if got := lines(report.Results); !slices.Equal(got, want) {
				t.Errorf("printed:\n%s\nwant:\n%s", strings.Join(got, "\n"),
					strings.Join(want, "\n"))
			}
			if got := Failed(report.Results); got != failed {
				t.Errorf("Failed is %d, want %d", got, failed)
			}
			wantAsked := want[5] != notAsked && test.name != "no settings"
			if asked := len(f.resolver.asked) > 0; asked != wantAsked {
				t.Errorf("asked the resolver: %v, want %v", asked, wantAsked)
			}
		})
	}
}

// noSettings is the checks' line where macOS's settings are missing.
const noSettings = "cannot read " + files.MacOSSettings + ", which install writes: file does not " +
	"exist"

// macExpect is macLines but for the lines changed names, by check, and how many fail. Where a line
// before the resolver's fails, the resolver's is notAsked, unless changed names it.
func macExpect(changed map[string]string) ([]string, int) {
	var want []string
	failed := 0
	for _, line := range macLines {
		name := strings.TrimSpace(line[6:16])
		if c, ok := changed[name]; ok {
			line = c
		} else if name == ResolverCheck && failed > 0 {
			line = notAsked
		}
		if strings.HasPrefix(line, "FAIL") {
			failed++
		}
		want = append(want, line)
	}
	return want, failed
}

// A grant outside every floor fails the route check, as updown routes it not, beside one inside;
// one updown refuses, as the server's own address, is named and passes.
func TestMacOSGrantOutsideFloors(t *testing.T) {
	f := onMac()
	child := &f.tunnel.sas[0].Children[0]
	child.RemoteTS = []string{"10.88.4.0/24", "10.99.0.0/16", "198.51.100.10/32"}
	f.table.routes = map[netip.Prefix]string{netip.MustParsePrefix("10.88.4.0/24"): "utun4"}
	report, err := f.system().Check(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	want := "FAIL  route     outside every floor, updown routes not 10.99.0.0/16; refused: " +
		"198.51.100.10/32 (it holds 198.51.100.10, the VPN server's address)"
	if got := report.Results[4].String(); got != want {
		t.Errorf("route check:\n%s\nwant:\n%s", got, want)
	}
}

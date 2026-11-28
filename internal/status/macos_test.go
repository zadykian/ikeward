package status

import (
	"context"
	"errors"
	"net/netip"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ikeward/internal/files"
)

// fakeJob is launchd, which holds charon's job where loaded, or cannot say, with err.
type fakeJob struct {
	loaded bool
	err    error
	asked  string
}

func (f *fakeJob) Loaded(label string) (bool, error) {
	f.asked = label
	return f.loaded, f.err
}

// fakeCharon is charon on its VICI socket, which answers unless err.
type fakeCharon struct{ err error }

func (f *fakeCharon) Answers(context.Context) error { return f.err }

// fakeLinks are the utuns, each holding one address, or a list that fails with err.
type fakeLinks struct {
	holding map[netip.Addr]string
	err     error
}

func (f *fakeLinks) Holding(addr netip.Addr) (string, bool, error) {
	name, ok := f.holding[addr]
	return name, ok, f.err
}

// fakeTable is macOS's table: the floors, and the link each prefix routes through, over its floor
// or not. err fails each read.
type fakeTable struct {
	floors map[netip.Prefix]bool
	routes map[netip.Prefix]string
	err    error
}

func (f *fakeTable) IsFloor(dst netip.Prefix) (bool, error) { return f.floors[dst], f.err }

func (f *fakeTable) Routes(dst netip.Prefix, link string) (bool, error) {
	return f.routes[dst] == link, f.err
}

// nameFile is a domain's file in /etc/resolver: whether it names the resolver, and is ikeward's.
type nameFile struct{ sends, ours bool }

// fakeNameFiles are the files of /etc/resolver, by domain; err fails each read.
type fakeNameFiles struct {
	files map[string]nameFile
	err   error
}

func (f *fakeNameFiles) Sends(domain string, dns netip.Addr) (bool, bool, error) {
	file := f.files[domain]
	return file.sends && dns == testSettings.DNS, file.ours, f.err
}

// macFakes are the fakes of a Mac, and the links the resolver was asked out of.
type macFakes struct {
	tunnel   *fakeTunnel
	job      *fakeJob
	charon   *fakeCharon
	links    *fakeLinks
	table    *fakeTable
	resolver *fakeResolver
	names    *fakeNameFiles
	files    *fakeFiles
	asked    []string
}

// grant is the range the server grants, the settings' floor too, and vip the address it assigns.
var (
	grant = netip.MustParsePrefix("10.88.0.0/16")
	vip   = netip.MustParseAddr("203.0.113.130")
)

// onMac are the fakes of a Mac with the VPN on: the job loaded, and the tunnel up on utun4 with the
// healthy server's SAs. The grant goes over its floor, and the domain's file is ikeward's.
func onMac() *macFakes {
	f := &macFakes{
		tunnel: healthy().tunnel,
		job:    &fakeJob{loaded: true},
		charon: &fakeCharon{},
		links:  &fakeLinks{holding: map[netip.Addr]string{vip: "utun4"}},
		table: &fakeTable{floors: map[netip.Prefix]bool{grant: true},
			routes: map[netip.Prefix]string{grant: "utun4"}},
		resolver: &fakeResolver{},
		names:    &fakeNameFiles{files: map[string]nameFile{"example.test": {true, true}}},
		files:    &fakeFiles{files: map[string]string{files.MacOSSettings: installedSettings}},
	}
	return f
}

// offMac are the fakes of a Mac with the VPN off: no job, no charon, and nothing of on's left.
func offMac() *macFakes {
	f := onMac()
	f.job.loaded, f.charon.err = false, errors.New("dial unix /var/run/ikeward.vici: no such file")
	f.tunnel.err = f.charon.err
	f.table = &fakeTable{}
	f.names.files = nil
	return f
}

// system is the Mac of f.
func (f *macFakes) system() MacOS {
	return MacOS{Tunnel: f.tunnel, Job: f.job, Charon: f.charon, Links: f.links, Table: f.table,
		Resolver: func(link string) Resolver {
			f.asked = append(f.asked, link)
			return f.resolver
		},
		Names: f.names, Files: f.files}
}

// macLines are what status prints on a Mac with the VPN on.
var macLines = []string{
	"ok    IKE SA    ikeward is ESTABLISHED, with 203.0.113.130 from the server",
	"ok    CHILD SA  ikeward is INSTALLED: 203.0.113.130/32 === 10.88.0.0/16",
	"ok    address   203.0.113.130 is on utun4",
	"ok    floor     the floors reject 10.88.0.0/16: while the tunnel is down, traffic there " +
		"goes nowhere",
	"ok    route     utun4 takes 10.88.0.0/16, inside a floor",
	"ok    resolver  192.0.2.10 answers for example.test through the tunnel",
	"ok    names     /etc/resolver sends lookups under example.test to 192.0.2.10",
}

// With the VPN on, each check passes, the resolver is asked out the tunnel's utun, and launchd is
// asked for ikeward's job.
func TestMacOSOn(t *testing.T) {
	f := onMac()
	report, err := f.system().Check(t.Context())
	if err != nil || report.Off || report.Neither != "" {
		t.Fatalf("Check = %+v, %v; want the VPN on", report, err)
	}
	if got := lines(report.Results); !slices.Equal(got, macLines) {
		t.Errorf("printed:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(macLines, "\n"))
	}
	if !slices.Equal(f.asked, []string{"utun4"}) || f.job.asked != files.MacOSLabel {
		t.Errorf("asked the resolver out of %q, and launchd for %q", f.asked, f.job.asked)
	}
	if !f.resolver.deadline || !f.tunnel.deadline {
		t.Error("asked charon or the resolver with no deadline")
	}
}

// Off is no job, no charon, and nothing of on's left: no reject route at a floor of the settings,
// and no file of ikeward's in /etc/resolver. Another's file is no leftover.
func TestMacOSOff(t *testing.T) {
	f := offMac()
	f.names.files = map[string]nameFile{"example.test": {true, false}}
	report, err := f.system().Check(t.Context())
	if err != nil || !report.Off || report.Neither != "" || len(report.Results) > 0 {
		t.Errorf("Check = %+v, %v; want the VPN off", report, err)
	}
}

// Neither on nor off, status says why and what to run, and checks nothing more.
func TestMacOSNeither(t *testing.T) {
	const label = files.MacOSLabel
	for _, test := range []struct {
		name    string
		setUp   func(f *macFakes)
		want    string
		results int
	}{
		{"charon dead", func(f *macFakes) {
			f.charon.err = errors.New("connection refused")
		}, "launchd holds the job " + label + ", but its charon does not answer on " +
			files.MacOSSocket + ": connection refused; run ikeward off, then ikeward on", 0},
		{"server deleted", func(f *macFakes) { f.tunnel.sas = nil },
			"charon holds no IKE SA of ikeward, as where the server deleted it: run ikeward off, " +
				"then ikeward on", 7},
		{"floor left", func(f *macFakes) {
			*f = *offMac()
			f.table.floors = map[netip.Prefix]bool{grant: true}
		}, "launchd holds no job " + label + ", but the reject route at the floor 10.88.0.0/16 " +
			"stands: run ikeward off, which removes what on's record names; route delete " +
			"removes another's reject route", 0},
		{"file left", func(f *macFakes) {
			*f = *offMac()
			f.names.files = map[string]nameFile{"example.test": {true, true}}
		}, "launchd holds no job " + label + ", but /etc/resolver's file of example.test " +
			"stands: run ikeward off, which removes what on's record names", 0},
		{"charon alone", func(f *macFakes) {
			*f = *offMac()
			f.charon.err = nil
		}, "a charon answers on " + files.MacOSSocket + ", though launchd holds no job " +
			label + ": stop it, then run ikeward on", 0},
		{"no settings", func(f *macFakes) {
			*f = *offMac()
			f.files.files = nil
		}, "launchd holds no job " + label + ", and " + noSettings + ": status cannot tell " +
			"what on left", 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := onMac()
			test.setUp(f)
			report, err := f.system().Check(t.Context())
			if err != nil || report.Off || report.Neither != test.want ||
				len(report.Results) != test.results {
				t.Errorf("Check = %+v, %v; want neither, %q, with %d results", report, err,
					test.want, test.results)
			}
		})
	}
}

// Where launchd or the table cannot say, Check fails, as it cannot tell where the VPN stands.
func TestMacOSUnknown(t *testing.T) {
	f := onMac()
	f.job.err = errors.New("exit status 5")
	if _, err := f.system().Check(t.Context()); err == nil ||
		err.Error() != "cannot ask launchd for "+files.MacOSLabel+": exit status 5" {
		t.Errorf("Check fails with %v", err)
	}
	f = offMac()
	f.table.err = errors.New("exit status 2")
	if _, err := f.system().Check(t.Context()); err == nil ||
		err.Error() != "cannot read the route to 10.88.0.0/16: exit status 2" {
		t.Errorf("Check fails with %v", err)
	}
}

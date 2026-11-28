package status

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"strings"

	"github.com/zadykian/ikeward/internal/files"
	"github.com/zadykian/ikeward/internal/routing"
)

// MacOS is what the checks read on macOS, where ikeward on starts charon as launchd's job
// files.MacOSLabel. There, charon's tunnel is a utun, and a floor a reject route in the one table.
// /etc/resolver's files send the remote network's names to its resolver.
type MacOS struct {
	Tunnel Tunnel
	// Job is launchd, which holds charon's job while the VPN is on, and Charon charon on
	// files.MacOSSocket.
	Job    Job
	Charon Answerer
	// Links find the utun that holds the server's address, Table reads the floors and the
	// grants' routes, and Names /etc/resolver's files.
	Links Links
	Table Table
	Names NameFiles
	// Resolver is the remote network's resolver, asked out the link alone.
	Resolver func(link string) Resolver
	// Files hold files.MacOSSettings.
	Files routing.Reader
}

// Job is launchd.
type Job interface {
	// Loaded is whether launchd holds the job label.
	Loaded(label string) (bool, error)
}

// Answerer is charon on its VICI socket.
type Answerer interface {
	// Answers fails where charon does not answer.
	Answers(ctx context.Context) error
}

// Links are the system's utuns.
type Links interface {
	// Holding returns the utun that holds addr, and whether one does.
	Holding(addr netip.Addr) (string, bool, error)
}

// Table is macOS's one routing table.
type Table interface {
	// IsFloor is whether dst's own route is a reject.
	IsFloor(dst netip.Prefix) (bool, error)
	// Routes is whether dst goes through link, by its own route or its halves' over a floor.
	Routes(dst netip.Prefix, link string) (bool, error)
}

// NameFiles are /etc/resolver's files, one for each domain.
type NameFiles interface {
	// Sends is whether domain's file sends its lookups to dns, and whether ikeward wrote it. No
	// file is neither.
	Sends(domain string, dns netip.Addr) (sends, ours bool, err error)
}

// Report is where the VPN stands, and what the checks found where it's on. Linux's holds the
// results alone, as its VPN is on from boot.
type Report struct {
	// Off is whether the VPN is off: launchd holds no job, and no charon answers. Nor did on leave
	// a floor of the settings or a file of ikeward's in /etc/resolver.
	Off bool
	// Neither says why the VPN is neither on nor off, and what to run, where it's so.
	Neither string
	// Results are the checks' results, where charon answers as launchd's job.
	Results []Result
}

// NamesCheck names the check of /etc/resolver's files.
const NamesCheck = "names"

// Check tells where the VPN stands. With the job loaded and charon answering, it runs the checks,
// each once. In order, they check the IKE SA, the CHILD SA, the address on a utun, the floors and
// the grants' routes, then the resolver and the names' files. It fails where launchd, the table
// or the files cannot say.
func (m MacOS) Check(ctx context.Context) (Report, error) {
	ctx, cancel := context.WithTimeout(ctx, askTimeout)
	defer cancel()
	loaded, err := m.Job.Loaded(files.MacOSLabel)
	if err != nil {
		return Report{}, fmt.Errorf("cannot ask launchd for %s: %w", files.MacOSLabel, err)
	}
	silent := m.Charon.Answers(ctx)
	settings, settingsErr := routing.ReadMacOSSettings(m.Files)
	switch {
	case !loaded && silent == nil:
		return Report{Neither: fmt.Sprintf("a charon answers on %s, though launchd holds no job "+
			"%s: stop it, then run ikeward on", files.MacOSSocket, files.MacOSLabel)}, nil
	case !loaded && settingsErr != nil:
		return Report{Neither: fmt.Sprintf("launchd holds no job %s, and %v: status cannot "+
			"tell what on left", files.MacOSLabel, settingsErr)}, nil
	case !loaded:
		return m.left(settings)
	case silent != nil:
		return Report{Neither: fmt.Sprintf("launchd holds the job %s, but its charon does not "+
			"answer on %s: %v; run ikeward off, then ikeward on", files.MacOSLabel,
			files.MacOSSocket, silent)}, nil
	}
	t := newTunnel(m.Tunnel.IKESAs(ctx, files.Connection))
	report := Report{Results: m.checks(ctx, t, settings, settingsErr)}
	if t.err == nil && len(t.sas) == 0 {
		report.Neither = "charon holds no IKE SA of " + files.Connection + ", as where the " +
			"server deleted it: run ikeward off, then ikeward on"
	}
	return report, nil
}

// left is the report with no job and no charon: off, unless a reject route stands at a floor of
// settings, or a file of ikeward's in /etc/resolver. The table names no route's owner, so a reject
// route is on's or another's. Another's file is none of on's.
func (m MacOS) left(settings files.Settings) (Report, error) {
	var left []string
	rejects := false
	for _, p := range settings.Floors {
		floor, err := m.Table.IsFloor(p)
		if err != nil {
			return Report{}, fmt.Errorf("cannot read the route to %s: %w", p, err)
		}
		if floor {
			left = append(left, "the reject route at the floor "+p.String())
			rejects = true
		}
	}
	for _, d := range settings.Domains {
		_, ours, err := m.Names.Sends(d, settings.DNS)
		if err != nil {
			return Report{}, fmt.Errorf("cannot read /etc/resolver's file of %s: %w", d, err)
		}
		if ours {
			left = append(left, "/etc/resolver's file of "+d)
		}
	}
	if len(left) == 0 {
		return Report{Off: true}, nil
	}
	mend := "run ikeward off, which removes what on's record names"
	if rejects {
		mend += "; route delete removes another's reject route"
	}
	return Report{Neither: fmt.Sprintf("launchd holds no job %s, but %s stands: %s", files.MacOSLabel,
		strings.Join(left, ", "), mend)}, nil
}

// checks are the checks' results. Those after the address read the settings, and fail with
// settingsErr where it isn't nil. The resolver is asked where none before it failed.
func (m MacOS) checks(ctx context.Context, t tunnel, settings files.Settings,
	settingsErr error) []Result {
	address, link := m.address(t)
	results := []Result{t.ikeSA(), t.childSA(), address}
	if settingsErr != nil {
		for _, name := range []string{FloorCheck, "route", ResolverCheck, NamesCheck} {
			results = append(results, Result{Name: name, Detail: settingsErr.Error(),
				Err: settingsErr})
		}
		return results
	}
	results = append(results, m.floor(settings), m.route(t, link, settings))
	var res Resolver = noLink{}
	if link != "" {
		res = m.Resolver(link)
	}
	return append(results, ask(ctx, res, settings, Failed(results)), m.names(settings))
}

// noLink is the resolver where no utun holds the server's address. ask never reaches it, as the
// address check failed.
type noLink struct{}

func (noLink) Lookup(context.Context, string, string) error {
	return errors.New("no utun to ask it out of")
}

// Package onoff is ikeward on and off on macOS, where nothing starts the VPN at boot. On records
// the floors and the names' files in Record, sets them, and loads charon into launchd. It then
// loads the connection and waits for status's checks to pass. Off stops charon, then removes the
// routes, and what Record names. A failed on ends as off with the floors kept, so that no range
// the server granted goes in the clear. Job is launchd, Charon charon and Table the table. Names
// is /etc/resolver, Stop off's mark, Runner swanctl and Checker status. Unit tests fake each.
package onoff

import (
	"context"
	"fmt"
	"io"
	"net/netip"
	"time"

	"github.com/zadykian/ikeward/internal/install"
	"github.com/zadykian/ikeward/internal/status"
)

// Job is launchd's system domain, which runs charon as ikeward's job.
type Job interface {
	// Bootstrap loads the job of the plist at plist, which starts charon.
	Bootstrap(plist string) error
	// Bootout removes the job labelled label, which stops its charon, and returns whether it
	// did. Where launchd holds no such job, it does nothing.
	Bootout(label string) (bool, error)
	// Loaded is whether launchd holds the job labelled label.
	Loaded(label string) (bool, error)
}

// Charon is charon on its VICI socket.
type Charon interface {
	// Answers fails where charon does not answer.
	Answers(ctx context.Context) error
	// HasConn is whether charon has loaded the connection named name.
	HasConn(ctx context.Context, name string) (bool, error)
	// IKESAs returns the IKE SAs of the connection named conn.
	IKESAs(ctx context.Context, conn string) ([]status.IKESA, error)
}

// Table is macOS's one routing table.
type Table interface {
	// SetFloor makes dst a reject route, and leaves one that is there.
	SetFloor(dst netip.Prefix) error
	// RemoveFloor removes dst's reject route, and returns whether it did.
	RemoveFloor(dst netip.Prefix) (bool, error)
	// RemoveRoute removes the route to dst through the utun that holds src, the virtual address.
	RemoveRoute(dst netip.Prefix, src netip.Addr) error
}

// Names are /etc/resolver's files, one for each domain.
type Names interface {
	// Set writes domain's file, which sends its lookups to dns, and returns true. It leaves
	// another's file, and returns false.
	Set(domain string, dns netip.Addr) (bool, error)
	// Remove removes domain's file where ikeward wrote it, and returns whether it did.
	Remove(domain string) (bool, error)
}

// Stop is off's mark, which updown reads as charon stops.
type Stop interface {
	// Mark writes the mark, and Clear removes it.
	Mark() error
	Clear() error
}

// Checker is status's checks on macOS.
type Checker interface {
	// Check tells where the VPN stands, and what the checks find.
	Check(ctx context.Context) (status.Report, error)
}

// Clock is the time, which on waits on.
type Clock interface {
	// Now is the time now.
	Now() time.Time
	// Sleep waits for d, or until ctx ends, and returns ctx's error where it ends first.
	Sleep(ctx context.Context, d time.Duration) error
}

// System is what on and off read and change.
type System struct {
	// Files hold the settings, Record and the plist.
	Files  install.Files
	Job    Job
	Charon Charon
	Table  Table
	Names  Names
	Stop   Stop
	// Runner runs swanctl.
	Runner install.Runner
	Status Checker
	Clock  Clock
	// Out is where on and off say what they do.
	Out io.Writer
}

// printf writes to Out. A failed write stops nothing half done: on and off return it at their end.
func (s System) printf(format string, args ...any) error {
	_, err := fmt.Fprintf(s.Out, format, args...)
	return err
}

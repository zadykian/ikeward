package onoff

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/netip"
	"strings"
	"time"

	"github.com/zadykian/ikeward/internal/files"
	"github.com/zadykian/ikeward/internal/status"
)

// How long off waits for an answer of charon's, and for a booted out charon to go silent and its
// job to go.
const (
	askTimeout  = 3 * time.Second
	silentAfter = 5 * time.Second
)

// Off stops the VPN, whether charon runs or not, so that it clears what a reboot or a killed on
// left. It marks the stop, ends the IKE SA, boots charon out and removes the grants' routes. Then
// it removes what Record names: the names' files, and the floors that are still reject routes.
// With keepFloors, the floors stay, and Record names them for a later off.
func (s System) Off(ctx context.Context, keepFloors bool) error {
	// Record is read first, but charon stops whatever it holds.
	rec, recErr := s.readRecord()
	sas, err := s.stop(ctx)
	if err != nil {
		return err
	}
	if recErr != nil {
		return recErr
	}
	// The routes go first, then the floors under them.
	if err := s.unroute(sas); err != nil {
		return err
	}
	if err := s.unset(rec, keepFloors); err != nil {
		return err
	}
	var kept record
	if keepFloors {
		kept.floors = rec.floors
	}
	if err := s.writeRecord(kept); err != nil {
		return err
	}
	if len(kept.floors) > 0 {
		return s.printf("The VPN is off but for the floors %s, which ikeward off removes\n",
			join(kept.floors))
	}
	return s.printf("The VPN is off\n")
}

// stop marks the stop, ends the IKE SA and boots charon out, then clears the mark. It returns the
// SAs that charon held. It fails where a charon still answers on files.MacOSSocket, as one that
// launchd does not hold. The mark goes then too: a charon that runs on has updown keep its routes.
func (s System) stop(ctx context.Context) ([]status.IKESA, error) {
	if err := s.Stop.Mark(); err != nil {
		return nil, err
	}
	sas, err := s.halt(ctx)
	if err != nil {
		return nil, errors.Join(err, s.Stop.Clear())
	}
	return sas, s.Stop.Clear()
}

// halt ends the IKE SA, boots charon out, waits for it to go silent and for launchd to drop the
// job, then removes the socket that charon left.
func (s System) halt(ctx context.Context) ([]status.IKESA, error) {
	sas, err := s.end(ctx)
	if err != nil {
		return nil, err
	}
	booted, err := s.Job.Bootout(files.MacOSLabel)
	if err != nil {
		return nil, fmt.Errorf("cannot stop charon: %w", err)
	}
	said := "launchd holds no job " + files.MacOSLabel + "\n"
	if booted {
		said = "Stopped charon: launchd booted its job " + files.MacOSLabel + " out\n"
	}
	if err := s.printf("%s", said); err != nil {
		return nil, err
	}
	if err := s.silent(ctx); err != nil {
		return nil, err
	}
	if err := s.dropped(ctx); err != nil {
		return nil, err
	}
	if err := s.Files.Remove(files.MacOSSocket); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("cannot remove %s: %w", files.MacOSSocket, err)
	}
	return sas, nil
}

// end ends charon's IKE SA, where charon answers and holds one, and returns the SAs. Where swanctl
// fails, it says so and goes on: launchd's bootout ends the SA too.
func (s System) end(ctx context.Context) ([]status.IKESA, error) {
	ctx, cancel := context.WithTimeout(ctx, askTimeout)
	defer cancel()
	if !s.answers(ctx) {
		return nil, nil
	}
	sas, err := s.Charon.IKESAs(ctx, files.Connection)
	if err != nil {
		return nil, s.printf("Could not ask charon for its IKE SA, which the bootout ends: %v\n",
			err)
	}
	if len(sas) == 0 {
		return nil, nil
	}
	// --force ends the SA where the server does not answer its delete within the timeout.
	_, err = s.Runner.Run(Swanctl, "--terminate", "--ike", files.Connection, "--force",
		"--timeout", "3")
	if err != nil {
		return sas, s.printf("Could not end the IKE SA %s, which the bootout ends: "+
			"swanctl --terminate: %v\n", files.Connection, err)
	}
	return sas, s.printf("Ended the IKE SA %s\n", files.Connection)
}

// answers is whether charon answers on files.MacOSSocket within askTimeout: a charon that hangs
// answers no off.
func (s System) answers(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, askTimeout)
	defer cancel()
	return s.Charon.Answers(ctx) == nil
}

// silent waits until no charon answers on files.MacOSSocket, for silentAfter at most.
func (s System) silent(ctx context.Context) error {
	until := s.Clock.Now().Add(silentAfter)
	for {
		if !s.answers(ctx) {
			return nil
		}
		if !s.Clock.Now().Before(until) {
			return fmt.Errorf("a charon answers on %s, though launchd holds no job %s: stop it, "+
				"then run ikeward off again", files.MacOSSocket, files.MacOSLabel)
		}
		if err := s.Clock.Sleep(ctx, charonPoll); err != nil {
			return err
		}
	}
}

// dropped waits until launchd holds no job files.MacOSLabel, for silentAfter at most: bootout
// can return while the job is still there.
func (s System) dropped(ctx context.Context) error {
	until := s.Clock.Now().Add(silentAfter)
	for {
		loaded, err := s.Job.Loaded(files.MacOSLabel)
		if err != nil {
			return fmt.Errorf("cannot ask launchd for the job %s: %w", files.MacOSLabel, err)
		}
		if !loaded {
			return nil
		}
		if !s.Clock.Now().Before(until) {
			return fmt.Errorf("launchd still holds the job %s, though its bootout returned: "+
				"run ikeward off again", files.MacOSLabel)
		}
		if err := s.Clock.Sleep(ctx, charonPoll); err != nil {
			return err
		}
	}
}

// unroute removes the route to each range that sas granted, through the utun of the address each
// held. A utun goes with charon and takes its routes along, so this clears any that outlived it.
func (s System) unroute(sas []status.IKESA) error {
	var errs []error
	for _, sa := range sas {
		vip := firstVIP(sa)
		for _, c := range sa.Children {
			for _, p := range status.Ranges(c.RemoteTS) {
				if err := s.Table.RemoveRoute(p, vip); err != nil {
					errs = append(errs, fmt.Errorf("cannot remove the route to %s: %w", p, err))
				}
			}
		}
	}
	return errors.Join(errs...)
}

// firstVIP is the first IPv4 address that the server assigned sa, or the zero address.
func firstVIP(sa status.IKESA) netip.Addr {
	for _, v := range sa.VIPs {
		if a, err := netip.ParseAddr(v); err == nil && a.Unmap().Is4() {
			return a.Unmap()
		}
	}
	return netip.Addr{}
}

// unset removes what r names: each domain's file where ikeward wrote it, then each floor that is
// still a reject route, but with keepFloors. It goes on past a failure, and returns them all.
func (s System) unset(r record, keepFloors bool) error {
	var errs []error
	for _, d := range r.domains {
		removed, err := s.Names.Remove(d)
		if err != nil {
			errs = append(errs, fmt.Errorf("cannot remove /etc/resolver/%s: %w", d, err))
		} else if removed {
			errs = append(errs, s.printf("Removed /etc/resolver/%s\n", d))
		}
	}
	for _, p := range r.floors {
		if keepFloors {
			break
		}
		removed, err := s.Table.RemoveFloor(p)
		if err != nil {
			errs = append(errs, fmt.Errorf("cannot remove the floor %s: %w", p, err))
		} else if removed {
			errs = append(errs, s.printf("Removed the floor %s\n", p))
		}
	}
	return errors.Join(errs...)
}

// join is ps, joined by commas.
func join(ps []netip.Prefix) string {
	s := make([]string, len(ps))
	for i, p := range ps {
		s[i] = p.String()
	}
	return strings.Join(s, ", ")
}

package onoff

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/zadykian/ikeward/internal/files"
	"github.com/zadykian/ikeward/internal/routing"
	"github.com/zadykian/ikeward/internal/status"
)

// DefaultTimeout is how long on waits for status's checks to pass, where its caller gives no other.
const DefaultTimeout = 30 * time.Second

// Swanctl is Homebrew's swanctl, by the opt link that an upgrade of strongSwan keeps, as
// files.MacOSCharon is charon. root runs it with ikeward's files, which host.Commands names.
const Swanctl = "/opt/homebrew/opt/strongswan/bin/swanctl"

// How often on asks charon whether it answers, and status whether its checks pass.
const (
	charonPoll = 200 * time.Millisecond
	statusPoll = time.Second
)

// wait is how long on waits: until deadline, timeout from its start.
type wait struct {
	deadline time.Time
	timeout  time.Duration
}

// On starts the VPN. It records the floors and the names' files and sets them, and starts charon
// as launchd's job. It loads the connection, and waits up to timeout for status's checks to pass.
// Where they pass already, it changes nothing. A failed on ends as Off with the floors kept, and
// its error says to run off.
func (s System) On(ctx context.Context, timeout time.Duration) error {
	settings, err := routing.ReadMacOSSettings(s.Files)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	w := wait{deadline: s.Clock.Now().Add(timeout), timeout: timeout}
	loaded, err := s.Job.Loaded(files.MacOSLabel)
	if err != nil {
		return fmt.Errorf("cannot ask launchd for %s: %w", files.MacOSLabel, err)
	}
	answers := loaded && s.answers(ctx)
	if answers {
		report, err := s.Status.Check(ctx)
		if err != nil {
			return err
		}
		if passes(report) {
			// A mark that a killed off left would have updown drop the route of a new SA.
			if err := s.Stop.Clear(); err != nil {
				return err
			}
			return s.on(report, "The VPN is on already: every check passes\n")
		}
	}
	if err := s.start(ctx, settings, loaded, answers, w); err != nil {
		return s.failed(cause(ctx, err))
	}
	return nil
}

// start takes on's steps but those of a charon that answers already. A job whose charon is dead
// goes first, as launchd keeps no charon alive: a new one replaces it.
func (s System) start(ctx context.Context, settings files.Settings, loaded, answers bool,
	w wait) error {
	if loaded && !answers {
		if err := s.printf("launchd holds the job %s, but its charon does not answer: it "+
			"starts again\n", files.MacOSLabel); err != nil {
			return err
		}
		if _, err := s.Job.Bootout(files.MacOSLabel); err != nil {
			return err
		}
	}
	// updown reads the mark as charon stops, which off writes: a mark that an off left would have
	// updown remove a route that another SA keeps.
	if err := s.Stop.Clear(); err != nil {
		return err
	}
	if err := s.apply(settings); err != nil {
		return err
	}
	if !answers {
		if err := s.Job.Bootstrap(files.MacOSPlist); err != nil {
			return err
		}
		if err := s.printf("Started charon as launchd's job %s\n", files.MacOSLabel); err != nil {
			return err
		}
		if err := s.answer(ctx, w); err != nil {
			return err
		}
	}
	if err := s.load(ctx); err != nil {
		return err
	}
	return s.passed(ctx, w)
}

// apply sets the floors and the names' files of settings, and removes those that Record names
// and settings lack. Record names both first, so that off finds each wherever apply stops, then
// settings' alone.
func (s System) apply(settings files.Settings) error {
	old, err := s.readRecord()
	if err != nil {
		return err
	}
	want := of(settings)
	if err := s.writeRecord(old.with(want)); err != nil {
		return err
	}
	for _, p := range want.floors {
		if err := s.Table.SetFloor(p); err != nil {
			return fmt.Errorf("cannot make the floor %s: %w", p, err)
		}
		if err := s.printf("Set the floor %s, a reject route\n", p); err != nil {
			return err
		}
	}
	for _, d := range want.domains {
		ours, err := s.Names.Set(d, settings.DNS)
		if err != nil {
			return fmt.Errorf("cannot write /etc/resolver's file of %s: %w", d, err)
		}
		said := fmt.Sprintf("Wrote /etc/resolver/%s, which sends its names to %s\n", d,
			settings.DNS)
		if !ours {
			said = fmt.Sprintf("Left /etc/resolver/%s, which ikeward did not write\n", d)
		}
		if err := s.printf("%s", said); err != nil {
			return err
		}
	}
	gone := old.without(want)
	if gone.empty() {
		return nil
	}
	if err := s.unset(gone, false); err != nil {
		return err
	}
	return s.writeRecord(want)
}

// answer waits until charon answers on files.MacOSSocket, or w's deadline passes.
func (s System) answer(ctx context.Context, w wait) error {
	for {
		err := s.Charon.Answers(ctx)
		if err == nil {
			return s.printf("charon answers on %s\n", files.MacOSSocket)
		}
		late := fmt.Errorf("charon did not answer on %s within %v: %w", files.MacOSSocket,
			w.timeout, err)
		if !s.Clock.Now().Before(w.deadline) {
			return late
		}
		// on's timeout ends ctx, and so the sleep, just before w's deadline.
		if err := s.Clock.Sleep(ctx, charonPoll); errors.Is(err, context.DeadlineExceeded) {
			return late
		} else if err != nil {
			return err
		}
	}
}

// load has swanctl load the connection, which starts the tunnel. It fails at once where charon
// then holds no connection files.Connection, as where swanctl read no file of ikeward's.
func (s System) load(ctx context.Context) error {
	if _, err := s.Runner.Run(Swanctl, "--load-all", "--noprompt"); err != nil {
		return fmt.Errorf("swanctl --load-all: %w", err)
	}
	has, err := s.Charon.HasConn(ctx, files.Connection)
	switch {
	case err != nil:
		return fmt.Errorf("cannot ask charon for the connection %s: %w", files.Connection, err)
	case !has:
		return fmt.Errorf("swanctl --load-all loaded no connection %s from %s", files.Connection,
			files.MacOSSwanctl)
	}
	return s.printf("Loaded the connection %s\n", files.Connection)
}

// passed waits until status's checks pass, or w's deadline does. It fails at once where launchd
// holds no job, or its charon stops answering: none starts again.
func (s System) passed(ctx context.Context, w wait) error {
	for {
		report, err := s.Status.Check(ctx)
		switch {
		case err != nil:
			return err
		case passes(report):
			return s.on(report, "The VPN is on\n")
		case report.Off:
			return fmt.Errorf("the VPN is neither on nor off: %s", why(report))
		case errors.Is(ctx.Err(), context.DeadlineExceeded):
			// on's timeout ended ctx inside the checks, which then found no answer.
			return s.unpassed(report, w)
		case report.Neither != "" && len(report.Results) == 0:
			return fmt.Errorf("the VPN is neither on nor off: %s", why(report))
		case !s.Clock.Now().Before(w.deadline):
			return s.unpassed(report, w)
		}
		// on's timeout ends ctx, and so the last sleep, just before w's deadline.
		if err := s.Clock.Sleep(ctx, statusPoll); errors.Is(err, context.DeadlineExceeded) {
			return s.unpassed(report, w)
		} else if err != nil {
			return err
		}
	}
}

// unpassed prints report's results, and says that status did not pass within w's timeout.
func (s System) unpassed(report status.Report, w wait) error {
	if err := s.results(report); err != nil {
		return err
	}
	return fmt.Errorf("status did not pass within %v: %s", w.timeout, why(report))
}

// passes is whether report finds the VPN on, with every check passing.
func passes(r status.Report) bool {
	return !r.Off && r.Neither == "" && len(r.Results) > 0 && status.Failed(r.Results) == 0
}

// why says why report does not pass.
func why(r status.Report) string {
	switch {
	case r.Off:
		return "launchd holds no job " + files.MacOSLabel + ", and no charon answers"
	case r.Neither != "":
		return r.Neither
	}
	var failed []string
	for _, res := range r.Results {
		if !res.OK {
			failed = append(failed, res.Name)
		}
	}
	return fmt.Sprintf("%d of %d checks failed: %s", len(failed), len(r.Results),
		strings.Join(failed, ", "))
}

// on prints report's results, then said.
func (s System) on(report status.Report, said string) error {
	if err := s.results(report); err != nil {
		return err
	}
	return s.printf("%s", said)
}

// results prints report's results, a line for each, as status does.
func (s System) results(report status.Report) error {
	for _, r := range report.Results {
		if err := s.printf("%s\n", r); err != nil {
			return err
		}
	}
	return nil
}

// cause is err, or where on's own timeout ended ctx first, that it did.
func cause(ctx context.Context, err error) error {
	if errors.Is(err, context.DeadlineExceeded) && ctx.Err() != nil {
		return fmt.Errorf("on's timeout passed: %w", err)
	}
	return err
}

// failed ends a failed on as off with the floors kept, so that no range the server granted goes
// in the clear, and returns err with what to run.
func (s System) failed(err error) error {
	if printErr := s.printf("ikeward on failed, so it stops as ikeward off --keep-floors " +
		"does\n"); printErr != nil {
		err = errors.Join(err, printErr)
	}
	// Off asks charon with its own time: on's may have run out.
	if offErr := s.Off(context.Background(), true); offErr != nil {
		return fmt.Errorf("%w; nor could it stop as off does: %w", err, offErr)
	}
	return fmt.Errorf("%w; charon is stopped, and the floors hold: ikeward off removes them", err)
}

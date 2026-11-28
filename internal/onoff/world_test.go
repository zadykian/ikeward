package onoff

import (
	"context"
	"fmt"
	"net/netip"
	"strings"
	"time"

	"github.com/zadykian/ikeward/internal/files"
	"github.com/zadykian/ikeward/internal/routing"
	"github.com/zadykian/ikeward/internal/status"
)

// The fake Mac's table, /etc/resolver, off's mark, swanctl, status and clock.

type macTable struct{ *mac }

func (t macTable) SetFloor(dst netip.Prefix) error {
	if t.floors[dst] {
		return nil
	}
	if err := t.step("floor " + dst.String()); err != nil {
		return err
	}
	t.floors[dst] = true
	return nil
}

func (t macTable) RemoveFloor(dst netip.Prefix) (bool, error) {
	if !t.floors[dst] {
		return false, nil
	}
	if err := t.step("unfloor " + dst.String()); err != nil {
		return false, err
	}
	delete(t.floors, dst)
	return true, nil
}

func (t macTable) RemoveRoute(dst netip.Prefix, src netip.Addr) error {
	if !t.routes[dst] || !t.running || src != vip {
		return nil
	}
	if err := t.step("unroute " + dst.String()); err != nil {
		return err
	}
	delete(t.routes, dst)
	return nil
}

type macNames struct{ *mac }

func (n macNames) Set(domain string, _ netip.Addr) (bool, error) {
	if ours, ok := n.names[domain]; ok {
		return ours, nil
	}
	if err := n.step("names " + domain); err != nil {
		return false, err
	}
	n.names[domain] = true
	return true, nil
}

func (n macNames) Remove(domain string) (bool, error) {
	if !n.names[domain] {
		return false, nil
	}
	if err := n.step("unnames " + domain); err != nil {
		return false, err
	}
	delete(n.names, domain)
	return true, nil
}

type macStop struct{ *mac }

func (s macStop) Mark() error {
	if err := s.step("mark"); err != nil {
		return err
	}
	s.marked = true
	return nil
}

func (s macStop) Clear() error {
	if !s.marked {
		return nil
	}
	if err := s.step("unmark"); err != nil {
		return err
	}
	s.marked = false
	return nil
}

// macRunner is swanctl. --load-all loads the connection, and where the server answers, brings up
// the SA, whose updown routes each grant inside a floor. Asked to end the SA, it does, and updown
// removes the routes.
type macRunner struct{ *mac }

func (r macRunner) Run(name string, args ...string) (string, error) {
	command := strings.Join(append([]string{name}, args...), " ")
	if err := r.step(strings.Join(args[:1], " ")); err != nil {
		return "", fmt.Errorf("%s: %w", command, err)
	}
	if !r.running {
		return "", fmt.Errorf("%s: exit status 1", command)
	}
	switch args[0] {
	case "--load-all":
		r.conn = !r.noConn
		if r.conn && r.server {
			r.up()
		}
	case "--terminate":
		r.sas = nil
		clear(r.routes)
	}
	return "", nil
}

// up brings the SA up with the server's grants, and routes those inside a floor.
func (r macRunner) up() {
	var ts []string
	for _, g := range r.grants {
		ts = append(ts, g.String())
		for f := range r.floors {
			if f.Bits() <= g.Bits() && f.Contains(g.Addr()) {
				r.routes[g] = true
			}
		}
	}
	r.sas = []status.IKESA{{State: "ESTABLISHED", VIPs: []string{vip.String()},
		Children: []status.ChildSA{{Name: files.Connection, State: "INSTALLED", RemoteTS: ts}}}}
}

// macStatus is status: on where the job's charon holds the SA, and each floor of the settings is
// a reject route.
type macStatus struct{ *mac }

func (s macStatus) Check(ctx context.Context) (status.Report, error) {
	if err := s.fail["check"]; err != nil {
		return status.Report{}, err
	}
	if s.hang {
		<-ctx.Done()
		return status.Report{Neither: "its charon does not answer: " + ctx.Err().Error()}, nil
	}
	switch {
	case !s.loaded && !s.running:
		return status.Report{Off: true}, nil
	case !s.running:
		return status.Report{Neither: "its charon does not answer"}, nil
	case len(s.sas) == 0:
		return status.Report{Neither: "no IKE SA",
			Results: []status.Result{{Name: "IKE SA", Detail: "no IKE SA"}}}, nil
	}
	settings, err := routing.ReadMacOSSettings(macFiles(s))
	if err != nil {
		return status.Report{}, err
	}
	floor := status.Result{Name: "floor", OK: true, Detail: "the floors reject"}
	for _, p := range settings.Floors {
		if !s.floors[p] {
			floor = status.Result{Name: "floor", Detail: "no reject route at " + p.String()}
		}
	}
	return status.Report{Results: []status.Result{
		{Name: "IKE SA", OK: true, Detail: "ikeward is ESTABLISHED"}, floor}}, nil
}

type macClock struct{ *mac }

func (c macClock) Now() time.Time { return c.now }

func (c macClock) Sleep(ctx context.Context, d time.Duration) error {
	if !c.expires.IsZero() && !c.now.Add(d).Before(c.expires) {
		c.now = c.expires
		return context.DeadlineExceeded
	}
	c.now = c.now.Add(d)
	return ctx.Err()
}

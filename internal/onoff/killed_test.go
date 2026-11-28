package onoff

import (
	"testing"
)

// kill runs f on m, killed at its step at. It returns whether the kill came before f ended, and
// f's error where it did not.
func kill(m *mac, at int, f func() error) (stopped bool, err error) {
	m.killAt, m.steps = at, nil
	defer func() {
		if r := recover(); r != nil {
			if _, ok := r.(killed); !ok {
				panic(r)
			}
			stopped = true
		}
		m.killAt = 0
	}()
	return false, f()
}

// granted says which range the server granted has neither a route nor a floor, where the SA is up,
// or "".
func (m *mac) granted() string {
	if len(m.sas) == 0 {
		return ""
	}
	for _, g := range m.grants {
		floored := false
		for f := range m.floors {
			floored = floored || f.Bits() <= g.Bits() && f.Contains(g.Addr())
		}
		if !m.routes[g] && !floored {
			return g.String()
		}
	}
	return ""
}

// cleared says what is amiss with m, where a run stopped at step. A granted range may have neither
// a route nor a floor, or the off that follows fails, or leaves part of on's.
func (m *mac) cleared(step string) []string {
	var amiss []string
	if g := m.granted(); g != "" {
		amiss = append(amiss, step+": "+g+" has neither a route nor a floor")
	}
	if _, err := m.off(false); err != nil {
		amiss = append(amiss, step+": off: "+err.Error())
	}
	if left := m.clean(); left != "" {
		amiss = append(amiss, step+": off left "+left)
	}
	return amiss
}

// An on killed at any of its steps leaves each granted range a route or a floor. off then leaves
// nothing of on's.
func TestOnKilled(t *testing.T) {
	for at := 1; ; at++ {
		m := newMac()
		stopped, err := kill(m, at, func() error { _, err := m.on(); return err })
		if !stopped {
			if err != nil || at <= len(onSteps) {
				t.Errorf("on ended before its step %d: %v", at, err)
			}
			return
		}
		for _, amiss := range m.cleared("on killed at " + m.steps[at-1]) {
			t.Error(amiss)
		}
	}
}

// An off killed at any of its steps, with or without --keep-floors, leaves each granted range a
// route or a floor. A second off then leaves nothing of on's.
func TestOffKilled(t *testing.T) {
	for _, keep := range []bool{false, true} {
		for at := 1; ; at++ {
			m, err := running()
			if err != nil {
				t.Fatal(err)
			}
			stopped, err := kill(m, at, func() error { _, err := m.off(keep); return err })
			if !stopped {
				if err != nil {
					t.Errorf("off ended at its step %d: %v", at, err)
				}
				break
			}
			for _, amiss := range m.cleared("off killed at " + m.steps[at-1]) {
				t.Error(amiss)
			}
		}
	}
}

// An on that fails at any of its steps ends as off --keep-floors: no charon, no names' file, and
// the floors Record names. A later off leaves nothing of on's.
func TestOnFailed(t *testing.T) {
	for _, step := range onSteps {
		m := newMac()
		m.fail[firstWord(step)] = errFailed
		if _, err := m.on(); err == nil {
			t.Errorf("on failed at %q, and returns no error", step)
		}
		if m.loaded || m.running || m.names["example.test"] || m.marked {
			t.Errorf("on failed at %q: left %s", step, m.clean())
		}
		for _, amiss := range m.cleared("on failed at " + step) {
			t.Error(amiss)
		}
	}
}

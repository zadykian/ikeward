package host

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// exitStatus is the error of a program that exits with that status, as Commands returns it.
type exitStatus int

func (e exitStatus) Error() string { return fmt.Sprintf("exit status %d", int(e)) }
func (e exitStatus) ExitCode() int { return int(e) }

// fakeLaunchctl is launchctl, which fails each command that errs names with its error, and
// records the commands it runs.
type fakeLaunchctl struct {
	errs map[string]error
	ran  []string
}

func (f *fakeLaunchctl) Run(name string, args ...string) (string, error) {
	command := strings.Join(append([]string{name}, args...), " ")
	f.ran = append(f.ran, command)
	return "", f.errs[command]
}

// fakeAnswerer is charon on VICI, which answers unless err.
type fakeAnswerer struct{ err error }

func (f fakeAnswerer) Answers(context.Context) error { return f.err }

// The label of ikeward's job, and the commands of it that Launchd runs. They name launchctl by its
// path, as the PATH of the user whose sudo runs ikeward may hold another.
const (
	jobLabel     = "com.github.zadykian.ikeward"
	printJob     = "/bin/launchctl print system/" + jobLabel
	bootstrapJob = "/bin/launchctl bootstrap system /etc/ikeward/charon.plist"
	bootoutJob   = "/bin/launchctl bootout system/" + jobLabel
)

// Bootstrap loads the plist's job into the system domain, and Bootout removes the job where the
// domain holds it. launchctl print's exit status tells: 0, or 113 for no such job.
func TestLaunchd(t *testing.T) {
	launchctl := &fakeLaunchctl{}
	launchd := Launchd{Runner: launchctl}
	if err := launchd.Bootstrap("/etc/ikeward/charon.plist"); err != nil {
		t.Errorf("Bootstrap: %v", err)
	}
	if out, err := launchd.Bootout(jobLabel); !out || err != nil {
		t.Errorf("Bootout: %v, %v; want it booted out", out, err)
	}
	launchctl.errs = map[string]error{printJob: exitStatus(113)}
	if out, err := launchd.Bootout(jobLabel); out || err != nil {
		t.Errorf("Bootout of no job: %v, %v; want nothing booted out", out, err)
	}
	want := []string{bootstrapJob, printJob, bootoutJob, printJob}
	if !slices.Equal(launchctl.ran, want) {
		t.Errorf("ran %q, want %q", launchctl.ran, want)
	}
}

// State is whether the job is loaded, by print's exit status, and whether charon answers VICI.
func TestLaunchdState(t *testing.T) {
	silent := errors.New("/var/run/ikeward.vici: connection refused")
	for _, test := range []struct {
		name     string
		printErr error
		vici     error
		want     JobState
	}{
		{"on", nil, nil, JobState{Loaded: true}},
		{"charon dead", nil, silent, JobState{Loaded: true, Silent: silent}},
		{"off", exitStatus(113), silent, JobState{Silent: silent}},
		{"charon of another", exitStatus(113), nil, JobState{}},
	} {
		launchd := Launchd{Runner: &fakeLaunchctl{errs: map[string]error{printJob: test.printErr}},
			VICI: fakeAnswerer{test.vici}}
		got, err := launchd.State(t.Context(), jobLabel)
		if got != test.want || err != nil {
			t.Errorf("%s: %+v, %v; want %+v", test.name, got, err, test.want)
		}
	}
}

// Where launchctl fails otherwise, each command fails and says how, and Bootout runs no bootout
// it cannot tell is due.
func TestLaunchdErrors(t *testing.T) {
	refused := fmt.Errorf("%w: Bootstrap failed: 5: Input/output error", exitStatus(5))
	launchctl := &fakeLaunchctl{errs: map[string]error{bootstrapJob: refused, printJob: exitStatus(64),
		bootoutJob: exitStatus(5)}}
	launchd := Launchd{Runner: launchctl, VICI: fakeAnswerer{}}
	want := "launchctl bootstrap system /etc/ikeward/charon.plist: exit status 5: Bootstrap " +
		"failed: 5: Input/output error"
	if err := launchd.Bootstrap("/etc/ikeward/charon.plist"); errorText(err) != want {
		t.Errorf("Bootstrap: %v, want %s", err, want)
	}
	want = "launchctl print system/" + jobLabel + ": exit status 64"
	if _, err := launchd.Bootout(jobLabel); errorText(err) != want {
		t.Errorf("Bootout: %v, want %s", err, want)
	}
	if _, err := launchd.State(t.Context(), jobLabel); errorText(err) != want {
		t.Errorf("State: %v, want %s", err, want)
	}
	launchctl.errs[printJob] = nil
	want = "launchctl bootout system/" + jobLabel + ": exit status 5"
	if _, err := launchd.Bootout(jobLabel); errorText(err) != want {
		t.Errorf("Bootout: %v, want %s", err, want)
	}
	ran := []string{bootstrapJob, printJob, printJob, printJob, bootoutJob}
	if !slices.Equal(launchctl.ran, ran) {
		t.Errorf("ran %q, want %q", launchctl.ran, ran)
	}
}

// Commands' error gives a program's exit status, as Launchd reads print's.
func TestCommandsExitStatus(t *testing.T) {
	_, err := Commands{}.Run("sh", "-c", "echo no such job >&2; exit 113")
	if status, ok := errors.AsType[exitCoder](err); !ok || status.ExitCode() != 113 {
		t.Errorf("Run: %v, want exit status 113", err)
	}
}

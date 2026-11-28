package host

import (
	"context"
	"errors"
	"fmt"

	"github.com/zadykian/ikeward/internal/install"
)

// Launchd is launchd's system domain on macOS, which runs charon as ikeward's job, through
// launchctl. A job's state is print's exit status and VICI's answer. print's text is no
// interface, as launchctl(1) says.
type Launchd struct {
	// Runner runs launchctl.
	Runner install.Runner
	// VICI is the job's charon, which State asks whether it answers.
	VICI Answerer
}

// Answerer is charon, as asked whether it answers on VICI's socket.
type Answerer interface {
	// Answers returns why charon does not answer, or nil where it does.
	Answers(ctx context.Context) error
}

// JobState is ikeward's job as launchd and VICI give it.
type JobState struct {
	// Loaded is whether the system domain holds the job.
	Loaded bool
	// Silent is why charon does not answer on VICI's socket, or nil where it answers. charon may
	// answer with no job loaded, as one started by hand.
	Silent error
}

// launchctlProgram is launchctl by its path, so that the PATH of the user whose sudo runs ikeward
// as root, which Homebrew's may head, picks no other.
const launchctlProgram = "/bin/launchctl"

// noSuchJob is launchctl's exit status where the domain holds no job of the label: "Could not
// find service".
const noSuchJob = 113

// exitCoder is the error of a program that ran and exited with a status other than 0, as
// *exec.ExitError is.
type exitCoder interface {
	error
	ExitCode() int
}

// Bootstrap loads the job of the plist at plist into the system domain. Its RunAtLoad starts
// charon.
func (l Launchd) Bootstrap(plist string) error {
	if _, err := l.Runner.Run(launchctlProgram, "bootstrap", "system", plist); err != nil {
		return fmt.Errorf("launchctl bootstrap system %s: %w", plist, err)
	}
	return nil
}

// Bootout removes the job labelled label from the system domain, which stops its charon, and
// returns whether it did. Where no such job is loaded, it does nothing.
func (l Launchd) Bootout(label string) (bool, error) {
	loaded, err := l.Loaded(label)
	if err != nil || !loaded {
		return false, err
	}
	if _, err := l.Runner.Run(launchctlProgram, "bootout", "system/"+label); err != nil {
		return false, fmt.Errorf("launchctl bootout system/%s: %w", label, err)
	}
	return true, nil
}

// Loaded is whether the system domain holds the job labelled label: whether print exits 0, or
// noSuchJob. Any other failure is an error.
func (l Launchd) Loaded(label string) (bool, error) {
	_, err := l.Runner.Run(launchctlProgram, "print", "system/"+label)
	if err == nil {
		return true, nil
	}
	if status, ok := errors.AsType[exitCoder](err); ok && status.ExitCode() == noSuchJob {
		return false, nil
	}
	return false, fmt.Errorf("launchctl print system/%s: %w", label, err)
}

// State reads the state of the job labelled label: whether the domain holds it, and whether
// charon answers.
func (l Launchd) State(ctx context.Context, label string) (JobState, error) {
	loaded, err := l.Loaded(label)
	if err != nil {
		return JobState{}, err
	}
	return JobState{Loaded: loaded, Silent: l.VICI.Answers(ctx)}, nil
}

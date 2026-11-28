// Command ikeward keeps a Linux server on an IKEv2 VPN, from the client profile that hwdsl2's
// ikev2setup.sh makes. It sets up strongSwan, the remote network's DNS, the routing and a watchdog.
// Every packet goes to the server's own networks first, then to the remote network through the
// tunnel, then by the default route. While the tunnel is down, nothing for the remote network
// leaves. The command line is here, on cobra.
package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

// version is what --version prints; make build sets it with -ldflags.
var version = "dev"

// main is the only place ikeward exits: every error comes back here, and main prints its message.
func main() {
	if err := run(os.Args[1:], live()); err != nil {
		fmt.Fprint(os.Stderr, message(err))
		os.Exit(exitStatus(err))
	}
}

// usageError is a mistake on ikeward's command line, in command, whose help it points to.
type usageError struct {
	error
	command *cobra.Command
}

func (e usageError) Error() string {
	return e.error.Error() + " (see " + e.command.CommandPath() + " --help)"
}

// watchdogError is a failure of the watchdog's own, not a check's: its service counts exit
// status 1 as success, which this must not be.
type watchdogError struct{ error }

// changedError says that install changed the system, or in a dry run would, which --exit-code has
// it tell by its exit status alone. That marks no failure, and main prints nothing of it.
type changedError struct{}

func (changedError) Error() string { return "install changed the system, or would" }

// offError says that status found the VPN off on macOS, which it tells by its exit status, having
// printed so. That marks no failure, and main prints nothing of it.
type offError struct{}

func (offError) Error() string { return "the VPN is off" }

// exitStatus is 2 for a mistake on the command line, and 3 for a failure of the watchdog's own. It
// is 4 for a changedError, 5 for an offError, and 1 for any other error.
func exitStatus(err error) int {
	switch {
	case errors.As(err, &usageError{}):
		return 2
	case errors.As(err, &watchdogError{}):
		return 3
	case errors.As(err, &changedError{}):
		return 4
	case errors.As(err, &offError{}):
		return 5
	}
	return 1
}

// message is what main prints of err: nothing for a changedError or an offError, which are no
// failures.
func message(err error) string {
	if errors.As(err, &changedError{}) || errors.As(err, &offError{}) {
		return ""
	}
	return "ikeward: " + err.Error() + "\n"
}

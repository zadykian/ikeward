package host

import (
	"errors"
	"syscall"
)

// bindTo refuses to bind a socket to link: macOS has no SO_BINDTODEVICE. A query that may not
// leave by link fails, rather than leave by the default route.
func bindTo(link string) func(network, address string, c syscall.RawConn) error {
	return func(string, string, syscall.RawConn) error {
		return errors.New("cannot bind to " + link + " on macOS")
	}
}

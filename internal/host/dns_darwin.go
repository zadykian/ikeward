package host

import (
	"fmt"
	"net"
	"syscall"

	"golang.org/x/sys/unix"
)

// bindTo binds a socket to link before it connects, with IP_BOUND_IF and link's index: macOS has
// no SO_BINDTODEVICE. What the socket sends then leaves by link alone, whatever the routes say.
func bindTo(link string) func(network, address string, c syscall.RawConn) error {
	return func(_, _ string, c syscall.RawConn) error {
		iface, err := net.InterfaceByName(link)
		if err != nil {
			return fmt.Errorf("cannot bind to %s: %w", link, reason(err))
		}
		if controlErr := c.Control(func(fd uintptr) {
			err = unix.SetsockoptInt(int(fd), unix.IPPROTO_IP, unix.IP_BOUND_IF, iface.Index)
		}); controlErr != nil {
			return controlErr
		}
		if err != nil {
			return fmt.Errorf("cannot bind to %s: %w", link, err)
		}
		return nil
	}
}

package host

import (
	"fmt"
	"syscall"

	"golang.org/x/sys/unix"
)

// bindTo binds a socket to link before it connects, with SO_BINDTODEVICE, which Linux allows
// without CAP_NET_RAW from 5.7 on. What the socket sends then leaves by link alone. With no route
// there, the kernel takes the address for one on link, rather than send it by the default route.
func bindTo(link string) func(network, address string, c syscall.RawConn) error {
	return func(_, _ string, c syscall.RawConn) error {
		var err error
		if controlErr := c.Control(func(fd uintptr) {
			err = unix.SetsockoptString(int(fd), unix.SOL_SOCKET, unix.SO_BINDTODEVICE, link)
		}); controlErr != nil {
			return controlErr
		}
		if err != nil {
			return fmt.Errorf("cannot bind to %s: %w", link, err)
		}
		return nil
	}
}

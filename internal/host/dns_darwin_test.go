package host

import (
	"net"
	"testing"
)

// bindTo binds a socket to a link the system has, and fails, saying why, for one it lacks. A UDP
// socket on the loopback takes IP_BOUND_IF, and reaches no network.
func TestBindTo(t *testing.T) {
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close() //nolint:errcheck // the test is over
	raw, err := conn.SyscallConn()
	if err != nil {
		t.Fatal(err)
	}
	for link, want := range map[string]string{"lo0": "",
		"ikeward-none0": "cannot bind to ikeward-none0: no such network interface"} {
		if got := errorText(bindTo(link)("udp4", "", raw)); got != want {
			t.Errorf("%s: %q, want %q", link, got, want)
		}
	}
}

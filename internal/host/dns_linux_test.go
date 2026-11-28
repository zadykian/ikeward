package host

import (
	"net"
	"path/filepath"
	"testing"
)

// bindTo binds a socket to a link the kernel has, and fails, saying why, for one it lacks. A
// unixgram socket takes SO_BINDTODEVICE as a UDP one does, and reaches no network.
func TestBindTo(t *testing.T) {
	conn, err := net.ListenUnixgram("unixgram", &net.UnixAddr{Name: filepath.Join(t.TempDir(),
		"socket"), Net: "unixgram"})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close() //nolint:errcheck // the test is over
	raw, err := conn.SyscallConn()
	if err != nil {
		t.Fatal(err)
	}
	for link, want := range map[string]string{"lo": "",
		"ikeward-none0": "cannot bind to ikeward-none0: no such device"} {
		if got := errorText(bindTo(link)("unixgram", "", raw)); got != want {
			t.Errorf("%s: %q, want %q", link, got, want)
		}
	}
}

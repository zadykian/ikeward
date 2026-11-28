package host

import (
	"net/netip"
	"testing"
)

// Holding reads the system's utuns, and finds none that holds the loopback's address.
func TestUtunsHoldingSystem(t *testing.T) {
	name, ok, err := Utuns{}.Holding(netip.MustParseAddr("127.0.0.1"))
	if name != "" || ok || err != nil {
		t.Errorf("Holding: %q, %v, %v; want none", name, ok, err)
	}
}

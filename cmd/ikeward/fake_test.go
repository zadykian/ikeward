package main

import (
	"context"
	"errors"
	"net/netip"

	"github.com/zadykian/ikeward/internal/profile/profiletest"
)

// fakeTerminal is a terminal on which the user types password, or standard input that is none.
type fakeTerminal struct {
	terminal bool
	password string
	err      error
	reads    int
}

func (f *fakeTerminal) IsTerminal() bool { return f.terminal }

func (f *fakeTerminal) ReadPassword() ([]byte, error) {
	f.reads++
	return []byte(f.password), f.err
}

// fakeNames is the system's resolver. It gives profiletest.Server, the VPN server, the address
// 198.51.100.10, unless down, and fails for any other name. It records each name asked.
type fakeNames struct {
	asked []string
	down  bool
}

func (f *fakeNames) IPv4(_ context.Context, name string) ([]netip.Addr, error) {
	f.asked = append(f.asked, name)
	if name != profiletest.Server || f.down {
		return nil, errors.New("lookup " + name + ": no such host")
	}
	return []netip.Addr{netip.MustParseAddr("198.51.100.10")}, nil
}

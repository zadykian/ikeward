package main

import (
	"bytes"
	"context"
	"errors"
	"net/netip"
	"strings"

	"github.com/zadykian/ikeward/internal/files"
	"github.com/zadykian/ikeward/internal/host"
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

// commandLog runs no command: it records each.
type commandLog struct{ commands []string }

func (c *commandLog) Run(name string, args ...string) (string, error) {
	c.commands = append(c.commands, strings.Join(append([]string{name}, args...), " "))
	return "", nil
}

// macSystem is macOS as root, whose files are under a directory, root, with Homebrew's charon. Its
// standard input, not a terminal, holds stdin, and ikeward runs as files.Binary.
type macSystem struct {
	system
	root        string
	out, errOut bytes.Buffer
	term        fakeTerminal
	ran         commandLog
	names       fakeNames
}

// newMacSystem is a macSystem under root, a directory of the test's.
func newMacSystem(root, stdin string) (*macSystem, error) {
	f := &macSystem{root: root}
	f.system = system{
		os: files.MacOS, stdin: strings.NewReader(stdin), stdout: &f.out, stderr: &f.errOut,
		terminal: &f.term, files: host.Root(root), runner: &f.ran, names: &f.names,
		euid:   func() int { return 0 },
		runsAs: func(path string) (string, bool, error) { return path, true, nil },
	}
	return f, f.files.Write(files.MacOSCharon, []byte("charon\n"), 0o755)
}

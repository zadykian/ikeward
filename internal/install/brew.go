package install

import (
	"errors"
	"fmt"
	"io/fs"
)

// needStrongSwan fails where the system lacks the program of strongSwan's that its layout needs:
// Homebrew's charon on macOS, which install cannot install, as Homebrew refuses root. A system
// whose packages install strongSwan needs none.
func (s System) needStrongSwan() error {
	program := s.layout().strongSwan
	if program == "" {
		return nil
	}
	_, _, err := s.Files.Read(program)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("no charon at %s: install Homebrew's strongSwan as your user, not root, "+
			"by brew install strongswan", program)
	case err != nil:
		return fmt.Errorf("cannot read %s, Homebrew's charon: %w", program, err)
	}
	return nil
}

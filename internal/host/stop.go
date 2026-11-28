package host

import (
	"errors"
	"fmt"
	"io/fs"

	"github.com/zadykian/ikeward/internal/install"
)

// StopMark is the file that off writes on macOS before it ends the IKE SA, and removes once launchd
// has booted charon out. charon runs updown for each SA it closes as it stops, but no longer
// answers VICI then, so updown reads the mark rather than ask.
const StopMark = "/var/run/ikeward.stopping"

// Stop is off's mark, StopMark, in Files.
type Stop struct {
	Files install.Files
}

// Mark writes the mark.
func (s Stop) Mark() error {
	if err := s.Files.Write(StopMark, []byte("ikeward off stops charon\n"), 0o644); err != nil {
		return fmt.Errorf("%s: %w", StopMark, err)
	}
	return nil
}

// Clear removes the mark, and passes over a mark already gone.
func (s Stop) Clear() error {
	if err := s.Files.Remove(StopMark); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%s: %w", StopMark, err)
	}
	return nil
}

// Stopping is whether the mark is there: whether off stops charon.
func (s Stop) Stopping() (bool, error) {
	_, _, err := s.Files.Read(StopMark)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return false, nil
	case err != nil:
		return false, fmt.Errorf("%s: %w", StopMark, err)
	}
	return true, nil
}

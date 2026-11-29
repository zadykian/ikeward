package install

import (
	"errors"
	"fmt"
	"io/fs"
)

// dirChange is a directory that install makes, or whose mode it sets.
type dirChange struct {
	dir
	// exists is whether the system has the directory, and old its mode.
	exists bool
	old    fs.FileMode
}

// dirsDue returns the directories of s's layout that the system lacks or has with another mode.
func (s System) dirsDue() ([]dirChange, error) {
	var due []dirChange
	for _, d := range s.layout().dirs {
		mode, err := s.Files.Dir(d.path)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			due = append(due, dirChange{dir: d})
		case err != nil:
			return nil, fmt.Errorf("cannot read %s: %w", d.path, err)
		case mode != d.mode:
			due = append(due, dirChange{dir: d, exists: true, old: mode})
		}
	}
	return due, nil
}

// makeDirs makes each directory of due, or sets its mode, before install writes a file there. A
// dry run says what it would do, and does nothing.
func (s System) makeDirs(out *printer, due []dirChange) error {
	for _, d := range due {
		what := fmt.Sprintf("directory %s, mode %04o", d.path, d.mode)
		if d.exists {
			what = fmt.Sprintf("the mode of %s, from %04o to %04o", d.path, d.old, d.mode)
		}
		verb := "Created"
		switch {
		case d.exists && s.DryRun:
			verb = "Would set"
		case d.exists:
			verb = "Set"
		case s.DryRun:
			verb = "Would create"
		}
		if !s.DryRun {
			if err := s.Files.Mkdir(d.path, d.mode); err != nil {
				return fmt.Errorf("cannot make %s: %w", d.path, err)
			}
		}
		out.printf("%s %s\n", verb, what)
	}
	return nil
}

// removeDirs removes the directories of s's layout with what they hold, or in a dry run says it
// would. It leaves one that the system lacks.
func (s System) removeDirs(out *printer) error {
	for _, d := range s.layout().dirs {
		if _, err := s.Files.Dir(d.path); errors.Is(err, fs.ErrNotExist) {
			continue
		} else if err != nil {
			return fmt.Errorf("cannot read %s: %w", d.path, err)
		}
		if s.DryRun {
			out.printf("Would remove directory %s\n", d.path)
			continue
		}
		if err := s.Files.RemoveDir(d.path); err != nil {
			return fmt.Errorf("cannot remove directory %s: %w", d.path, err)
		}
		out.printf("Removed directory %s\n", d.path)
	}
	return nil
}

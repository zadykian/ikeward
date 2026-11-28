package host

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"syscall"
)

// geteuid is the user that a directory must belong to: install runs as root alone. A test swaps it.
var geteuid = os.Geteuid

// Dir returns the permission bits of the directory at path. Where there is none, the error wraps
// fs.ErrNotExist. It refuses a symbolic link, which a chmod and a write would follow, and a
// directory that another user owns, in which that user could swap what root writes.
func (r Root) Dir(path string) (fs.FileMode, error) {
	name, err := r.name(path)
	if err != nil {
		return 0, err
	}
	info, err := os.Lstat(name)
	switch {
	case err != nil:
	case info.Mode()&fs.ModeSymlink != 0:
		err = errors.New("a symbolic link")
	case !info.IsDir():
		err = errors.New("not a directory")
	case !ownedBy(info, geteuid()):
		err = errors.New("owned by another user")
	}
	if err != nil {
		return 0, reason(err)
	}
	return info.Mode().Perm(), nil
}

// Mkdir makes the directory at path with mode, and its missing parents 0755. It sets the mode of a
// directory that exists, so that a file Write puts in it, whatever its own mode, leaves it as is.
// Modes are exact, whatever the umask.
func (r Root) Mkdir(path string, mode fs.FileMode) error {
	name, err := r.name(path)
	if err != nil {
		return err
	}
	if _, err := r.Dir(path); err == nil {
		return reason(os.Chmod(name, mode))
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return reason(mkdirs(name, mode))
}

// RemoveDir removes the directory at path with all it holds. Where there is none, it does nothing.
// It refuses a path that is no directory, and the root directory.
func (r Root) RemoveDir(path string) error {
	name, err := r.name(path)
	if err != nil {
		return err
	}
	if path == "/" {
		return fmt.Errorf("%q is the root directory", path)
	}
	if _, err := r.Dir(path); errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	return reason(os.RemoveAll(name))
}

// ownedBy is whether the user with uid owns the file that info describes.
func ownedBy(info fs.FileInfo, uid int) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	return !ok || int(st.Uid) == uid
}

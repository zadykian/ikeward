package routing

import (
	"errors"
	"fmt"

	"github.com/zadykian/ikeward/internal/files"
)

// ErrSettings starts ReadSettings' error. install writes files.SettingsFile, and nothing else mends
// it: a restart of strongSwan does not, as the watchdog's unchanged says.
var ErrSettings = errors.New("cannot read " + files.SettingsFile)

// ErrMacOSSettings starts ReadMacOSSettings' error, as ErrSettings does ReadSettings'.
var ErrMacOSSettings = errors.New("cannot read " + files.MacOSSettings)

// ReadSettings returns what files.SettingsFile holds. A file that is missing, or that
// files.ParseSettings refuses, fails it with an error that wraps ErrSettings.
func ReadSettings(f Reader) (files.Settings, error) {
	return readSettings(f, files.SettingsFile, ErrSettings)
}

// ReadMacOSSettings returns what files.MacOSSettings holds, macOS's settings, and fails as
// ReadSettings does, with an error that wraps ErrMacOSSettings.
func ReadMacOSSettings(f Reader) (files.Settings, error) {
	return readSettings(f, files.MacOSSettings, ErrMacOSSettings)
}

// readSettings returns what the file at path holds, or an error that wraps failed.
func readSettings(f Reader, path string, failed error) (files.Settings, error) {
	data, _, err := f.Read(path)
	if err != nil {
		return files.Settings{}, fmt.Errorf("%w, which install writes: %w", failed, err)
	}
	s, err := files.ParseSettings(data)
	if err != nil {
		return files.Settings{}, fmt.Errorf("%w: %w", failed, err)
	}
	return s, nil
}

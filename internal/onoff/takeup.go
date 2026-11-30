package onoff

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/zadykian/ikeward/internal/files"
	"github.com/zadykian/ikeward/internal/install"
)

// System is install's Running on macOS.
var _ install.Running = System{}

// TakeUp takes up changed, the paths that install wrote or removed, where the VPN is on: launchd
// holds charon's job, as install.Running on macOS. Where off, it does nothing, as on takes them up
// as it starts.
//
// Where strongswan.conf, openssl.cnf, the plist or the settings changed, charon starts again as off
// then on would, but the floors both keep stay. A floor the settings drop goes once charon
// stopped, as a grant routed over it would go in the clear as the tunnel goes down. Where a file of
// swanctl's changed alone, swanctl loads them again. A failed start ends as off --keep-floors.
func (s System) TakeUp(ctx context.Context, changed []string, settings files.Settings,
	dryRun bool) error {
	loaded, err := s.Job.Loaded(files.MacOSLabel)
	switch {
	case err != nil:
		return fmt.Errorf("cannot ask launchd for %s: %w", files.MacOSLabel, err)
	case !loaded:
		return nil
	}
	restart := slices.IndexFunc(changed, func(p string) bool {
		return p == files.MacOSConf || p == files.MacOSOpenSSL || p == files.MacOSPlist ||
			p == files.MacOSSettings
	})
	reload := slices.IndexFunc(changed, func(p string) bool {
		return strings.HasPrefix(p, files.MacOSSwanctl+"/")
	})
	switch {
	case restart >= 0 && dryRun:
		return s.printf("Would start charon again, as ikeward on runs, to take up %s\n",
			changed[restart])
	case restart >= 0:
		return s.restart(ctx, changed[restart], settings)
	case reload >= 0 && dryRun:
		return s.printf("Would have swanctl load %s again, as ikeward on runs\n", changed[reload])
	case reload >= 0:
		if err := s.printf("ikeward on runs, so swanctl loads %s again\n",
			changed[reload]); err != nil {
			return err
		}
		return s.load(ctx)
	}
	return nil
}

// restart stops charon as off does, but for the floors, then starts it as on does, to take up
// path. Where charon does not stop, it fails, and what Record names stays.
func (s System) restart(ctx context.Context, path string, settings files.Settings) error {
	if err := s.printf("ikeward on runs, so charon starts again to take up %s\n", path); err != nil {
		return err
	}
	sas, err := s.stop(ctx)
	if err != nil {
		return err
	}
	if err := s.unroute(sas); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, DefaultTimeout)
	defer cancel()
	w := wait{deadline: s.Clock.Now().Add(DefaultTimeout), timeout: DefaultTimeout}
	if err := s.start(ctx, settings, false, false, w); err != nil {
		return s.failed(cause(ctx, err))
	}
	return nil
}

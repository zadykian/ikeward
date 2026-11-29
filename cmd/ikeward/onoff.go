package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/spf13/cobra"

	"github.com/zadykian/ikeward/internal/onoff"
)

// switcher is ikeward on and off's VPN, onoff.System on macOS, saying what it does on out.
type switcher interface {
	On(ctx context.Context, timeout time.Duration) error
	Off(ctx context.Context, keepFloors bool) error
}

// switches is what starts and stops the VPN, which says what it does on out: macOS's alone.
type switches func(out io.Writer) switcher

// newOn is ikeward on, which starts the VPN through vpn.
func newOn(sys system, vpn switches) *cobra.Command {
	var timeout time.Duration
	command := &cobra.Command{
		Use:                   "on [--timeout DURATION]",
		Short:                 "Start the VPN",
		Long:                  macOSOnLong,
		Args:                  noArgs,
		DisableFlagsInUseLine: true,
		RunE: func(command *cobra.Command, _ []string) error {
			if timeout <= 0 {
				return usageError{errors.New("--timeout must be above 0"), command}
			}
			if err := sys.asRoot("on", changesSettings); err != nil {
				return err
			}
			return vpn(command.OutOrStdout()).On(command.Context(), timeout)
		},
	}
	command.Flags().DurationVar(&timeout, "timeout", onoff.DefaultTimeout,
		"how long to wait for status's checks to pass")
	return command
}

// newOff is ikeward off, which stops the VPN through vpn.
func newOff(sys system, vpn switches) *cobra.Command {
	var keepFloors bool
	command := &cobra.Command{
		Use:                   "off [--keep-floors]",
		Short:                 "Stop the VPN",
		Long:                  macOSOffLong,
		Args:                  noArgs,
		DisableFlagsInUseLine: true,
		RunE: func(command *cobra.Command, _ []string) error {
			if err := sys.asRoot("off", changesSettings); err != nil {
				return err
			}
			return vpn(command.OutOrStdout()).Off(command.Context(), keepFloors)
		},
	}
	command.Flags().BoolVar(&keepFloors, "keep-floors", false,
		"leave the floors, which a later off removes")
	return command
}

// uninstallMacOS stops the VPN as off does through vpn, and stops there where that fails. Then it
// removes what install wrote, by remove. A dry run says it would stop the VPN, and only removes
// by remove, which says what it would remove.
func uninstallMacOS(ctx context.Context, out io.Writer, dryRun bool, vpn switcher,
	remove func() error) error {
	if dryRun {
		if _, err := fmt.Fprintln(out, "Would stop the VPN as ikeward off does"); err != nil {
			return err
		}
	} else if err := vpn.Off(ctx, false); err != nil {
		return fmt.Errorf("uninstall stops the VPN as off does, which failed: %w", err)
	}
	return remove()
}

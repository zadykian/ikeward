package install

import (
	"io/fs"

	"github.com/zadykian/ikeward/internal/files"
	"github.com/zadykian/ikeward/internal/routing"
)

const (
	// MacOSRecord is Record's place on macOS, under files.MacOSRecords.
	MacOSRecord = files.MacOSRecords + "/installed"
	// MacOSJournal is Journal's place on macOS. The watchdog and updown's ranges, and v0.2.0's
	// Pending, are Linux's: macOS has no other record.
	MacOSJournal = files.MacOSRecords + "/pending-steps"
)

// dir is a directory that install makes before it writes, with the mode that it keeps, and that
// uninstall removes. Write would give it the mode of the first file it holds.
type dir struct {
	path string
	mode fs.FileMode
}

// layout is where a system keeps install's records, and the directories ikeward owns. It holds
// the packages that install installs there, and the steps it takes.
type layout struct {
	// record and journal are Record and Journal, and pending is Pending: empty where the system
	// has none.
	record, journal, pending string
	// records are the records that uninstall removes, but for record.
	records []string
	// dirs are the directories of ikeward's own, which uninstall removes with what they hold.
	dirs []dir
	// packages are those install has apt-get install where missing, and steps its steps.
	packages []string
	steps    []step
	// strongSwan is the program of strongSwan's that install needs and cannot install, or empty.
	strongSwan string
	// systemd is whether systemd runs strongSwan and networkd makes the link, whose units,
	// routing and link uninstall removes.
	systemd bool
}

// layouts are the systems' layouts. Linux's directories are the system's, which uninstall leaves.
var layouts = map[files.OS]layout{
	files.Linux: {
		record: Record, journal: Journal, pending: Pending,
		records:  []string{LastRestart, Journal, Pending, routing.Learned},
		packages: Packages, steps: linuxSteps, systemd: true,
	},
	// The key lies under files.MacOSDir, and the records are root's alone. install takes no
	// step there: ikeward on starts charon.
	files.MacOS: {
		record: MacOSRecord, journal: MacOSJournal, records: []string{MacOSJournal},
		dirs:       []dir{{files.MacOSDir, 0o700}, {files.MacOSRecords, 0o700}},
		strongSwan: files.MacOSCharon,
	},
}

// layout is the layout of s's system, empty where there is no such system.
func (s System) layout() layout { return layouts[s.OS] }

package install

import (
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

// layout is where a system keeps install's records, and the directories ikeward owns.
type layout struct {
	// record and journal are Record and Journal, and pending is Pending: empty where the system
	// has none.
	record, journal, pending string
	// records are the records that uninstall removes, but for record.
	records []string
}

// layouts are the systems' layouts.
var layouts = map[files.OS]layout{
	files.Linux: {
		record: Record, journal: Journal, pending: Pending,
		records: []string{LastRestart, Journal, Pending, routing.Learned},
	},
	files.MacOS: {record: MacOSRecord, journal: MacOSJournal, records: []string{MacOSJournal}},
}

// layout is the layout of s's system, empty where there is no such system.
func (s System) layout() layout { return layouts[s.OS] }

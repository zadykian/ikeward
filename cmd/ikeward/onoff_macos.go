package main

import (
	"github.com/zadykian/ikeward/internal/files"
	"github.com/zadykian/ikeward/internal/host"
	"github.com/zadykian/ikeward/internal/install"
	"github.com/zadykian/ikeward/internal/onoff"
)

// macOSOnLong is on's help, a variable, as it shows the record's path.
var macOSOnLong = `Start the VPN, as root: nothing starts it at boot on macOS. on sets each
floor of ` + files.MacOSSettings + `, a reject route, and writes the
file of /etc/resolver for each domain. It first names each in
` + onoff.Record + `, so that ikeward off finds it wherever on stops.

It then loads charon into launchd as the job ` + files.MacOSLabel + `,
waits for it to answer on ` + files.MacOSSocket + `, and has swanctl load the
connection. It fails at once where charon then holds no connection. Last, it
waits up to --timeout for status's checks to pass, and prints them.

Where they pass already, on changes nothing. Where launchd holds the job, but
its charon does not answer, on boots the job out and starts it again: launchd
keeps no charon alive.

A failed on stops as ikeward off --keep-floors does, and exits 1. The floors
stay, so that no range the server granted goes in the clear, and ikeward off
removes them.`

// macOSOffLong is off's help, a variable, as it shows the record's path.
var macOSOffLong = `Stop the VPN, as root, whether charon runs or not. off writes its mark,
` + host.StopMark + `, so that updown removes each grant's route at once.
It ends the IKE SA, boots charon's job, ` + files.MacOSLabel + `,
out of launchd, and waits for launchd to drop the job. It removes the socket
charon left and the routes that outlive it. Then it removes what
` + onoff.Record + ` names: the files of /etc/resolver that ikeward
wrote, and each floor that is still a reject route.

--keep-floors leaves the floors, which keep the remote network's ranges off the
uplink, and a later off removes them. off keeps them too, and exits 1, where a
charon still answers on ` + files.MacOSSocket + ` once launchd booted the job
out, where launchd still holds the job 5 s after, or where off cannot remove the
socket.`

// macOSUninstallLong is uninstall's help on macOS, a variable, as it shows the records' paths.
var macOSUninstallLong = `Remove what install wrote, as root. uninstall first stops the VPN as
ikeward off does, and stops there where off fails. It then removes the files
that ` + install.MacOSRecord + ` lists, and
` + install.MacOSJournal + ` where an install left it. Last, it
removes the directories ` + files.MacOSDir + ` and ` + files.MacOSRecords + `.
Homebrew's strongSwan stays.

--dry-run prints what uninstall would remove, and changes nothing.`

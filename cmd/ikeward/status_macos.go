package main

import (
	"github.com/zadykian/ikeward/internal/files"
	"github.com/zadykian/ikeward/internal/host"
)

// macOSStatusLong is status's help on macOS.
const macOSStatusLong = `Tell where the VPN stands, check it, and change nothing. As root, status
asks launchd for charon's job, ` + files.MacOSLabel + `, and charon for
an answer on its VICI socket, ` + files.MacOSSocket + `. The VPN is:

  - on, where launchd holds the job and its charon answers;
  - off, where launchd holds no job, no charon answers, and ikeward on left
    nothing: no reject route at a --floor, which the table does not tell from
    another's, and no file of ikeward's in ` + host.ResolverDir + ` for a --domain.
    Another's file is none of on's;
  - neither, otherwise: a job whose charon is dead, a charon with no job, a
    reject route or a names' file left with no job, or a tunnel the server
    deleted. status says what to run.

Where the VPN is on, status prints a line per check, ok or FAIL, with what it
found:

  - IKE SA: strongSwan's IKE SA ` + files.Connection + ` is ESTABLISHED;
  - CHILD SA: that SA's CHILD SA ` + files.Connection + ` is INSTALLED;
  - address: a utun holds the address the server assigned, the tunnel's;
  - floor: each --floor is a reject route in macOS's one table, which keeps
    the remote network's traffic off the default route while the tunnel is
    down;
  - route: that utun takes each range the CHILD SA grants, by its own route
    or its halves' over a floor. A grant outside every floor fails, as updown
    routes a grant inside a floor alone. The line names those updown refuses;
  - resolver: the remote network's resolver, install's --dns, answers a query
    for --probe's name within 5 seconds, out that utun alone, through the
    tunnel; it is not asked where a check above fails;
  - names: ` + host.ResolverDir + ` sends lookups under each --domain to that resolver,
    by a file of ikeward's or of another.

The checks after address, and off's, read the remote network's values from
` + files.MacOSSettings + `, which install writes. Without it, each fails, and says
why.

status exits 0 where the VPN is on and every check passes, 5 where it is off,
and 1 otherwise.`

package main

import (
	"github.com/zadykian/ikeward/internal/files"
	"github.com/zadykian/ikeward/internal/host"
	"github.com/zadykian/ikeward/internal/updown"
)

// macOSUpdownLong is updown's help on macOS, a variable, as it shows the shortest prefix.
var macOSUpdownLong = `Route each range the VPN server grants through the tunnel, as root.
strongSwan runs ` + files.Binary + ` updown as the tunnel goes up or down, as
the connection's updown says, once for each range the server granted. It says
which in its environment: the verb in PLUTO_VERB, the range in
PLUTO_PEER_CLIENT, and the address the server assigned in PLUTO_MY_SOURCEIP.

macOS has one routing table, where each --floor is a reject route. updown
routes a range only where it lies inside a floor of
` + files.MacOSSettings + `, so that the floor keeps it off the uplink once the
tunnel goes down. It refuses any other range, says so and exits 0, so that
strongSwan keeps the SA up for the others. It refuses a range wider than
/` + minBits + ` too, or one that holds the VPN server's address. It makes no floor,
and records nothing: ikeward on makes the floors.

As the tunnel goes up, PLUTO_VERB=` + updown.Up + `, updown routes the range through the
utun that holds the address the server assigned. Over a floor at the range
itself, it routes the range's halves, which win by length. macOS removes the
routes as the utun goes.

As the tunnel goes down, PLUTO_VERB=` + updown.Down + `, updown removes the range's
route, unless strongSwan has another SA of the connection up that grants it,
as in a reauthentication: then it routes the range through that SA's utun.
It asks strongSwan through VICI, but not as ikeward off stops charon, as
` + host.StopMark + ` says: updown then removes the route at once.
Where strongSwan does not answer within 3 seconds otherwise, updown leaves the
route and exits 1.

The floors stay: the remote network's traffic goes nowhere while the tunnel is
down. updown passes over any other verb, as an IPv6 SA's.

To see a range's route: route -n get -inet -net CIDR`

# What ikeward adds

What ikeward adds to strongSwan's swanctl, which a server could run alone, and what swanctl does
that ikeward does not. The [README](../README.md) says how to install ikeward and run its commands.

## Beside swanctl

ikeward runs strongSwan's charon from swanctl's files, as a server set up by hand would, and asks
it for its SAs through VICI. What it adds lies around the connection:

- **The profile.** swanctl reads no `.sswan`, so each of its values goes into `swanctl.conf` by
  hand. `install` reads the `.sswan` and the `.p12` as they are, refuses a profile it cannot use,
  and writes the connection and the credentials, as [the profile](profile.md) says.
- **The routes.** charon routes no SA with an interface ID, as the tunnel's SAs on `ikeward0`
  have. `updown` routes each range the VPN server grants through `ikeward0`. It refuses one wider
  than `/8`, or one that holds the VPN server's address, as [the routes](nat.md#the-routes) says.
- **The order.** strongSwan's own rule, at priority 220, puts the remote network's ranges before
  the server's networks. A LAN inside a remote range would then go into the tunnel. ikeward's rules
  put the server's networks first, as [the order](nat.md#the-order) says.
- **Containers and forwarded networks.** The tunnel's SAs take only what leaves from the address
  the VPN server assigned. ikeward's NAT rule gives that address to all that leaves by `ikeward0`,
  as [the NAT rule](nat.md#the-nat-rule) says.
- **The names.** strongSwan's resolve plugin hands the VPN server's resolvers to the whole system,
  with no domains. ikeward sends the names under each `--domain` alone to `--dns`, by `ikeward0`,
  the tunnel up or down, as
  [Status and the watchdog](status.md#the-remote-networks-names-while-the-tunnel-is-down) says.
- **The floors.** With no SA, swanctl's defaults send the remote network's traffic by the default
  route, in the clear. ikeward's floors fail it at once, from boot on, as
  [the floors](nat.md#the-floors) say.
- **The checks.** `swanctl --list-sas` lists the SAs. `ikeward status` checks the routing, the NAT
  rule and the names too, and asks the remote network's resolver for a name through the tunnel.
- **The repairs.** charon tries again as its settings say, and dead-peer detection can restart the
  SA. ikeward's watchdog also makes a missing rule, floor or NAT rule again. It restarts strongSwan
  where that mends a check, as [the watchdog](status.md#the-watchdog) says.
- **Install and uninstall.** `install` installs strongSwan's packages and takes up only what
  changed, with `--dry-run` to show it first. `uninstall` removes what `install` wrote, the routing
  among it.

swanctl does what ikeward leaves out:

- IPv6, more than one connection or CHILD SA, and logins other than by certificate, as
  [the limits](../README.md#limits) say.
- Any setting charon takes. ikeward writes its own, and `install` rewrites a file changed by hand.

# ikeward on a Mac

On macOS on arm64, ikeward runs Homebrew's strongSwan from the same client profile as on a server,
and `on` and `off` switch the VPN by hand. Nothing starts it at boot, and no watchdog mends it. The
[README](../README.md#on-a-mac) says how to install it and run it. No part of it has run on a real
Mac yet: macOS is untried until [the trials on a Mac](macos-trial.md) pass.

## Root and Homebrew's files

strongSwan is Homebrew's, which a user installs, as Homebrew refuses root: `brew install
strongswan`. ikeward installs no package. Root runs Homebrew's `charon` and `swanctl`, with their
libraries, at `install`, `on` and `off`, and so at `uninstall`, which runs `off`. They are files of
the user's, so whoever may write under `/opt/homebrew` may run a program as root. Keep the Mac's
Homebrew to an account you trust as root.

ikeward's own files are root's:

- `/usr/local/sbin/ikeward`, which `install.sh` puts there, and which charon's `updown` and the
  user's `sudo` run as root. `install.sh` refuses a `/usr/local/sbin` that root does not own or that
  its group or others may write, as Homebrew on an Intel Mac leaves it. It runs the system's tools
  alone, not the user's `PATH`, which puts Homebrew's first.
- `/etc/ikeward`, mode 0700: `strongswan.conf`, an empty `openssl.cnf`, the connection under
  `swanctl`, the certificate, the CA and the key, each 0600, and launchd's `charon.plist`. Not
  Homebrew's `/opt/homebrew/etc`, where the key would lie in a directory of the user's.
- `/var/db/ikeward`, mode 0700: the settings, from `install`'s flags, and the records of `install`
  and `on`.
- `/etc/resolver/DOMAIN` for each `--domain`, which `on` writes and `off` removes, and
  `/var/run/ikeward.vici`, charon's socket.

charon takes any free port, as macOS's own IKE client may hold 500 and 4500. The plist lies
outside `/Library/LaunchDaemons`, so launchd loads it only as `on` asks. `uninstall` removes both
directories, and leaves Homebrew's strongSwan.

## The floors and the grants

Each `--floor` is a reject route, which `on` sets and `off` removes. A range the VPN server grants
goes through the tunnel's utun where it lies inside a floor, and wins over the floor by length.
`updown` refuses a grant outside every floor, and `status`'s route check fails on it: give a
`--floor` for each range the server grants. `install` refuses a `/32` floor, which has no halves to
route over it, and names its `/31` in its place.

A longer route to part of a floor wins over it and the grant alike, as a LAN's subnet or a route
that DHCP gives does. That part leaves by its own route.

## What stays until off

`on` sets the floors and the names' files, and they stay until `off` removes them, whatever stops
the tunnel:

- **The VPN server deletes the tunnel:** charon runs on, but does not connect again. The floors
  keep the remote network's traffic off the uplink, and it fails at once. `status` says so: run
  `off`, then `on`.
- **charon dies:** launchd keeps the job but starts no charon again. The floors and the names'
  files stay. `on` starts charon again, or `off` removes them.
- **The Mac reboots:** nothing starts the VPN. The routes go, the floors among them, but the files
  of `/etc/resolver` stay. So the remote network's names still go to its resolver, now by the
  uplink. Run `off`, or `on`.

`off` runs whether charon runs or not, and removes what `on`'s record names. Where `off` fails, the
floors stay, and a later `off` removes them. `status` exits 5 where the VPN is off, and says what
to run where the VPN is neither on nor off.

## A move to another network

The VPN server offers no MOBIKE, so charon cannot move the tunnel to a new network. It waits out
its retransmits, then starts a new IKE SA, as the connection's `dpd_action = restart` has it.
strongSwan's defaults take about 165 seconds. On a Mac, `strongswan.conf` sets
`retransmit_timeout = 2`, `retransmit_base = 1.4` and `retransmit_tries = 4`, which give a dead
path up in about 22 seconds. The tunnel is down until then, and `keyingtries = 0` keeps charon
trying. ikeward runs no process on a Mac that watches for a change of network.

## One certificate on two machines

Two machines that log in with one certificate, from behind one router, get one address from the
VPN server. The last to connect takes the traffic, and the other's tunnel carries nothing. Give the
Mac a profile of its own where a server behind the same router runs ikeward too.

## The menu bar's switch

macOS's VPN switch, in the menu bar and in System Settings, is its own IKEv2 client's. It neither
shows nor switches ikeward's tunnel: `on` and `off` do. ikeward is not macOS's own client, whose
profile takes an approval by hand.

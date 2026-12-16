package main

import (
	"github.com/zadykian/ikeward/internal/files"
	"github.com/zadykian/ikeward/internal/install"
)

// macOSInstallUse is install's usage on macOS, where a --floor is due.
const macOSInstallUse = "install --sswan FILE [--p12 FILE] [--mobileconfig FILE] --dns ADDR\n" +
	"      --domain NAME... [--probe NAME] --floor CIDR... [--dry-run]\n" +
	"      [--all-steps] [--exit-code]"

// macOSInstallLong is install's help on macOS, a variable, as it shows routing.MinBits.
var macOSInstallLong = `Install the VPN from the client profile's files, with the remote network's
values, as root. install writes the files that differ from what the profile
gives, naming each, and starts nothing: ikeward on starts the VPN, and nothing
starts it at boot.

strongSwan is Homebrew's, which install needs and cannot install, as Homebrew
refuses root. Install it as your user first: brew install strongswan.

The files are root's, under ` + files.MacOSDir + ` and ` + files.MacOSRecords + `, each
directory mode 0700: strongSwan's settings, swanctl's, the connection, the
certificate, the CA, the key, which only root may read, and launchd's job of
charon, ` + files.MacOSPlist + `. ` + files.MacOSSettings + ` holds the
remote network's values, and ` + install.MacOSRecord + ` lists the files
for uninstall. install removes those it listed but no longer writes.

The profile's files are those ikev2setup.sh writes, named alike, each given
by its path:

  - --sswan FILE: NAME.sswan, which names the VPN server and the proposals, and
    holds the client's key and certificate. NAME names the files install
    writes;
  - --p12 FILE: NAME.p12, the client's key and certificate. Optional: the
    .sswan holds the same file in local.p12. Where both are given, this one is
    read;
  - --mobileconfig FILE: NAME.mobileconfig, read only where neither the .p12
    nor the .sswan holds the CA. Leave it out otherwise.

The remote network's values come from the flags:

  - --dns ADDR: the remote network's resolver, an IPv4 address, to which
    macOS sends the names of each --domain;
  - --domain NAME: a domain of the remote network's, whose names go to ADDR
    alone. Give it once for each domain;
  - --probe NAME: a name ADDR answers, which status asks for through the
    tunnel. It is the first --domain where not given;
  - --floor CIDR: a range kept off the uplink while the VPN is on, as a reject
    route. Give it once for each range, at least once: macOS has one routing
    table, and ikeward routes a range the VPN server grants only inside a
    floor. install refuses a /32, which has no halves to route over it, and
    names its /31. It refuses one wider than /` + minBits + `, or one that holds the VPN
    server's address, as the profile gives it or its name resolves now.

strongSwan runs ` + files.Binary + ` updown as the tunnel goes up or
down, and install refuses to run as any other program.

Where the profile's .p12 has a password, install reads it from standard input
when that is not a terminal, and asks for it otherwise.

--dry-run prints what install would change, the files as unified diffs but
for those only root may read, and changes nothing. --all-steps has no step to
take on macOS.

--exit-code has install exit 4 where it wrote or removed a file, or in a dry
run would, and 0 where it changed nothing. Without it, install exits 0 where
it succeeds. Either way, it exits 1 where it fails, and 2 for a mistake on the
command line.`

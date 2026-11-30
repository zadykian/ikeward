---
paths:
  - "**/*_darwin.go"
  - "**/*_darwin_test.go"
  - "**/*_linux.go"
  - "**/*_linux_test.go"
  - "internal/files/macos*.go"
  - "internal/files/testdata/macos/**"
  - "internal/host/dirs.go"
  - "internal/install/dirs.go"
  - "internal/install/layout.go"
  - "internal/onoff/**"
  - "tests/macos/**"
  - "Makefile"
  - ".github/workflows/ci.yml"
---

# macOS

ikeward builds for linux/amd64, linux/arm64 and darwin/arm64, with cgo off. A file's name parts
what one system alone compiles from what both do.

## The files

- A file that Linux alone compiles takes a `_linux.go` name, and its tests `_linux_test.go`. They
  are `internal/host`'s netlink, nftables and `bindTo`, and `cmd/ikeward`'s commands but
  `install`, `uninstall`, `on`, `off`, `status` and `updown`. A file that darwin alone compiles
  takes `_darwin.go`.
- `cmd/ikeward` wires each system in `system_linux.go` and `system_darwin.go`: its `system`,
  `live()`, `commands`, `installer`, `uninstall`, `checkStatus` and `updownSystem`. darwin's
  `system` holds those of Linux's fields that macOS has, so that the shared code reads either,
  `checks`, a `status.MacOS`, and `vpn`, an `onoff.System`. `root.go`, `main.go`, `main_test.go`,
  `system.go`, `install.go`, `uninstall.go`, `onoff.go`, `flags.go`, `status.go` and `updown.go`
  are shared. `system.os` picks macOS's help, in `install_macos.go`, `status_macos.go`,
  `updown_macos.go` and `onoff_macos.go`, which have no build tag, so that Linux's tests read it.
  darwin's `commands` alone hold `on` and `off`, and Linux's tests add them to the command line.
- Logic that needs no system call goes in a file with no build tag, tested on Linux with fakes. A
  `_darwin.go` file holds the calls that darwin alone compiles.
- A name that one system's files alone use lives in that system's files: golangci-lint's `unused`
  reads darwin's build too.

## internal/host on macOS

- `system_linux.go` and `system_darwin.go` give each system's `VICISocket` and the variables that
  `Commands` adds. On macOS they are `/var/run/ikeward.vici`, `STRONGSWAN_CONF`, `SWANCTL_DIR` and
  `OPENSSL_CONF`, ikeward's files under `/etc/ikeward`, as charon reads them.
- No link name is fixed: `Utuns.Holding` finds the utun that holds the virtual address. darwin's
  `bindTo` binds the probe to that link by `IP_BOUND_IF`.
- `ResolverFiles` writes `/etc/resolver/DOMAIN`, mode 0644, whose first line names ikeward. It
  leaves a file without that line, which passes status where it names the resolver.
- `Launchd` runs charon as ikeward's job by `launchctl bootstrap system PLIST` and
  `bootout system/LABEL`. Its state is `print system/LABEL`'s exit status, 0 or 113, and VICI's
  answer. print's text is no interface, as launchctl(1) says. It runs `/bin/launchctl`: root's PATH
  under `sudo` is the user's.
- `Stop` is `/var/run/ikeward.stopping`, which off writes before it ends the SA and removes after
  the bootout. updown's `Stops` reads it where set, in systemctl's place. Tests fake `Stops`.
- `RouteTable` is macOS's one table, through `route(8)`, which holds one route to a prefix at most.
  A floor is a reject route by `127.0.0.1`, on `lo0`, so that it outlives the utun.
- A grant's route goes through the utun that holds `PLUTO_MY_SOURCEIP`, which updown passes to
  `Route`. That route is the grant inside a wider floor, and the grant's halves over a floor at
  the grant. Either wins by length, and XNU drops it with the utun.
- Before an add or a delete, `route -n get` reads the prefix's own route. `RouteTable` adds where
  there is none, and fails on another's route, which it names. It removes its own reject or a
  route through its utun, and leaves any other. Any reject at a prefix is a floor.
- A reauthentication gives the new SA a utun of its own, and ends the old one with its routes.
  Where the other SA holds another virtual address, updown's keep calls `MoveRoute`. It removes
  the route through the old utun, and sets it through the new. The floor holds between.
- The floor and the grant hold by length in the one table. No rule comes before it, as table 220's
  does on Linux. A longer route to part of a range wins over both, as a DHCP option 121 route or a
  LAN subnet is. A socket bound to an uplink skips a gateway route, a floor too, by XNU's source,
  untried. A pf rule would close both. None is here.
- `route(8)` runs by `/sbin/route`: root's PATH under `sudo` is the user's.
- Not `route change`, which kept a floor's reject flag on the runner (`-interface lo0` left a
  reject route, `tests/macos` logs it), and not a routing socket, so that a person can run
  `route(8)` again.
- A /32 has no halves, so `routing.MacOSFloorRefusal` refuses a /32 floor, and names its /31, for
  macOS's `install`.
- `Utuns`, `ResolverFiles`, `Launchd`, `Stop` and `RouteTable` have no build tag: their tests run
  on Linux, on fakes and a temporary directory.

## install and status on macOS

- `install` takes Linux's flags, needs Homebrew's charon, `files.MacOSCharon`, and at least one
  `--floor`. It installs no package and takes no step: it makes the directories and writes the
  files and records. `ikeward on` starts charon.
- `status` on macOS runs as root, and refuses another user. `status.MacOS.Check` asks launchd for
  the job and charon for an answer first. Off is no job and no charon. Nothing of on's may be
  left: no reject route at a floor of the settings, whose owner the table does not tell, and no
  file of ikeward's in `/etc/resolver`. Then `status` exits 5. A leftover, a dead charon, a
  charon with no job or no IKE SA is neither, and says what to run.
- On, the checks are the IKE SA, the CHILD SA, the address on a utun, the floors, the grants'
  routes, the resolver out of that utun, and `/etc/resolver`'s files. A grant outside every floor
  of the settings fails, as updown routes a grant inside a floor alone.
- `updown`, with `updown.System.MacOS` set, reads the settings each time. It routes a grant
  inside a floor alone, through the utun, and refuses any other, up and down. It makes no floor
  and records nothing: `ikeward on` makes the floors. It reads off's mark in systemctl's place.
- `watchdog` and `routing` are Linux's.

## on and off

- `internal/onoff` is `on` and `off`, with fakes of launchd, charon, the table, `/etc/resolver`,
  off's mark, swanctl, status and the clock. Nothing starts the VPN at boot.
- `on` names each floor and domain of the settings in `onoff.Record`, `/var/db/ikeward/on`, before
  it sets them, so that `off` finds each wherever `on` stops. It then bootstraps the job, waits
  for VICI, runs `swanctl --load-all --noprompt` and waits for status up to `--timeout`.
- `on` while status passes changes nothing but a mark that a killed `off` left. Over a job whose
  charon is silent, it boots the job out and starts again. A failed `on` ends as
  `off --keep-floors` and exits 1.
- `off` marks the stop, ends the IKE SA, boots the job out, waits for VICI to go silent and for
  launchd to drop the job. It removes the socket and the routes. Then it removes the names' files
  and each floor still a reject, and the record. Where a charon still answers, launchd still holds
  the job, or the bootout fails, the floors and the record stay. The mark goes, so that updown
  keeps the routes of a charon that runs on.
- swanctl is Homebrew's, by `onoff.Swanctl`, its `opt` link, untried on a Mac.
- `install` hands `onoff.System`, its `Running`, the paths it changed. Where the job runs, a changed
  `strongswan.conf`, plist or settings restarts charon, and a file of swanctl's alone reloads it.
  An install killed before that leaves charon on the old files until `off` and `on`.
- `uninstall` runs `off` first, and stops where it fails. `install.Uninstall` leaves systemd, the
  routing and the link to Linux's layout.

## The checks

- `make vet` and `make golangci-lint` read the module for the host, then with
  `GOOS=darwin GOARCH=arm64`. That stands on the `go vet` and `golangci-lint run` lines alone,
  never on `make` or `go run`. `make lint-file` lints darwin too. `PLATFORMS` holds darwin/arm64,
  which `make build` and `govulncheck` take, and `licenses` and `notices` read darwin's modules.
- `GOOS=darwin GOARCH=arm64 go vet ./...` compiles darwin's files and their tests on Linux, and
  runs none. CI's `macos` job, on macOS on arm64, is the one place where they run.
- `tests/macos` runs `route(8)`, launchd, charon and swanctl on that runner, as root: the one test
  that changes its host ([the test on macOS](../../docs/development.md#the-test-on-macos)). There,
  `RouteTable`'s `Holder` gives `lo0` in the utun's place.
- `tests/installer` runs on macOS too, where `install.sh` takes the checksum by `shasum`. Its
  temporary directory is a path with no link, as macOS's `TMPDIR` lies under `/var`, a link.
- macOS caps a Unix socket's path at 104 bytes, which a path under its `TMPDIR` can pass. A test's
  socket goes under a short directory of `/tmp`, as the fake charon's does.

## macOS's files

- `internal/files` gives macOS its own set: `Generate` and `Credentials` take `files.MacOS`. The
  files are root's, under `files.MacOSDir`, `/etc/ikeward`, never in `/opt/homebrew/etc`, the
  user's. They are the whole `strongswan.conf`, an empty `openssl.cnf`, `swanctl/swanctl.conf`,
  Linux's connection without `if_id`, the credentials, each `0600`, and launchd's `charon.plist`.
- charon reads them by `STRONGSWAN_CONF`, and swanctl by it and `SWANCTL_DIR`. Both read OpenSSL's
  settings from `OPENSSL_CONF`, `openssl.cnf` under `/etc/ikeward`, which holds a comment alone,
  not Homebrew's, which the user owns. Both dial VICI at `files.MacOSSocket`, which
  `strongswan.conf` sets for each. The job, `files.MacOSLabel`, runs Homebrew's charon by its
  `opt` link, starts as launchd loads it, and is never kept alive. Its plist lies outside
  `/Library/LaunchDaemons`, so nothing loads it at boot.
- `strongswan.conf` sets `charon.load` to `files.macOSPlugins`: the plugins of Homebrew's build,
  kernel-pfkey and kernel-pfroute among them, without stroke and osx-attr. A `load = no` per
  plugin does nothing without `load_modular`: charon would take Homebrew's list. Without
  kernel-pfkey, charon stops at start, and its VICI socket is left with no listener.
- The records, `settings` among them, lie under `files.MacOSRecords`, `/var/db/ikeward`, in place
  of Linux's `/var/lib/ikeward`, which macOS lacks. `files.MacOSSettings` is `settings`' place.
  `install.System`'s `OS` picks the records: macOS keeps `installed` and `pending-steps` alone.
  `last-restart`, `pending-restarts` and `learned-ranges` are Linux's: macOS has no watchdog, and
  routes a grant inside a floor alone.
- `/etc/ikeward` and `/var/db/ikeward` are 0700, as the key lies under the first. `Write` takes a
  new directory's mode from its file, so `install` makes each by `Files.Mkdir` before it writes,
  and sets the mode of one that exists. `uninstall` removes both with what they hold.

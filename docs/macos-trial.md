# Trying ikeward on a Mac

Each fact of ikeward on macOS comes from strongSwan's source and docs, Homebrew's formula and the
manual pages of launchd, `route(8)` and the kernel. CI's macOS runner tries the commands against no
server. This page says how a person tries the rest, on a Mac with the profile. With ikeward 0.4.1,
the trials passed at macOS 27 on arm64. Run them again on another macOS, or after a change of what
ikeward writes or runs on a Mac. The [README](../README.md) says how to install ikeward and run it.

[tests/macos/trial.sh](../tests/macos/trial.sh) runs seven trials. It prints `ok` or `FAIL` for
each fact, with what it read beneath, and pauses where a person acts. No test and no CI job runs
it: it starts and stops the VPN of the Mac it runs on.

## Before

- A Mac on arm64, which nothing else needs while the script runs. Sit at its keyboard: do not run
  it over a session through the VPN, which the trials cut.
- Homebrew's strongSwan, installed as your user: `brew install strongswan`.
- A release of ikeward for macOS, installed as `/usr/local/sbin/ikeward`, and the client profile
  that `ikev2setup.sh` wrote.
- `ikeward install` run as root with the profile, its `--dns`, each `--domain` and at least one
  `--floor`. Each range the VPN server may grant lies inside a floor: the trials try no other.
- The VPN off. `ikeward status` exits 5, and no `charon` runs.
- For trial 2, a WireGuard tunnel that you can bring up. For trial 5, System Settings' firewall.

## Running

```sh
sudo sh tests/macos/trial.sh        # every trial, 1 to 7
sudo sh tests/macos/trial.sh 3 4    # trials 3 and 4 alone
```

Trials 1 and 2 share one charon, so naming 2 runs 1 too. Where trial 1 fails, nothing else is
tried: the tunnel does not come up, and every later trial needs it. A trial that needs the VPN on
turns it on, and the script ends with it off.

The script finds the server's address and the granted ranges in swanctl's list of SAs. Where that
fails, name them by the environment: `SERVER=ADDR` and `GRANTS='CIDR CIDR'`. `IKEWARD`, `SWANCTL`
and `CHARON` name the programs, and `TIMEOUT` is the time `ikeward on` waits for status.

Each line is `ok NAME` or `FAIL NAME: REASON`. A line that starts with a bar is what the script
read: swanctl's SAs, a route, lsof's holders. Read those lines too, as they show what a pass rests
on. The script exits 0 where no trial failed.

The output holds the VPN server's address, the remote network's ranges and domains. Take them out
before you paste it into an issue: ikeward's repository is public.

## The trials

### 1. The tunnel comes up

The script runs Homebrew's charon by hand, as root with ikeward's files and no job of launchd's.
It loads the connection by swanctl, and waits a minute for an installed child SA.

It passes where the SA is installed. It prints the SAs, charon's loaded plugins and the kernel's
IPsec counters. They show which kernel plugin carried the SAs and policies, and whether the
`.sswan`'s proposals were accepted.

### 2. Free ports

With charon up, it lists what holds UDP 500 and 4500, as `lsof -nP -iUDP:500 -iUDP:4500` shows
it, and what charon holds. It passes where charon holds a socket of its own and none at 500 or
4500.

It prints the ports of the IKE SA, which show whether the two sides moved to NAT-T, and the value
of `net.inet.ipsec.esp_port`. Then it asks for a WireGuard tunnel: bring one up, and answer
whether it still passes traffic with the SA up. Answer `n` to skip that part.

### 3. Routes

With the VPN on, for each granted range, the script pings an address in the range, and reads two
captures of `tcpdump` and the CHILD SA's counter:

- on the uplink, packets from the Mac's address to the range, but not to the uplink's own subnet,
  which a longer route takes: none may leave in clear. A reply to a Mac whose LAN lies in the range
  has another source, and no count;
- on the uplink, ESP and UDP packets to the VPN server: some must leave encrypted;
- the outbound packets of the CHILD SA in `swanctl --list-sas`, before and after the ping: they
  must grow.

The kernel may encrypt a packet before the utun shows it, so the trial reads no capture of the
utun. It counts the lines that start with a time, as Apple's `tcpdump` ends with an empty line.

Then it kills charon, which launchd names by pid, with the VPN on. Charon's utun goes, and its
routes with it. The floors must hold: `route get` shows a reject route for each range, and no
packet to it leaves by the uplink. `ikeward status` exits 1 meanwhile, and the script ends the
trial by `ikeward off`.

### 4. Names

The script asks macOS's resolver, not `dig` or `nslookup`, which skip it. With the VPN on,
`scutil --dns` must list a resolver of each domain with the `--dns` address, and
`dscacheutil -q host -a name NAME` must resolve the probe name.

With the VPN off, after the script flushes the caches, neither may do. A name that the Mac
resolves without ikeward fails the second half, as the trial cannot tell whose answer that is. Pick
another `--probe` for the next run.

### 5. launchd

The script turns the VPN off, tells you to watch the screen, and runs `ikeward on`. You say
whether macOS showed a prompt, such as a background item or an incoming connection. It passes
where none showed.

It then checks that launchd holds the job `com.github.zadykian.ikeward` and that VICI answers at
`/var/run/ikeward.vici`. Last, you turn on Block all incoming connections in System Settings,
Network, Firewall, Options. The script runs `off` and `on` again: it passes where `on` and its
status pass. Then turn the setting back.

### 6. Sleep, wake and a change of network

With the VPN on, you sleep the Mac and wake it, and the script waits 150 seconds for status to
pass. Then you join another network, and it waits again. It passes where charon connects again,
with no help from you.

The script then runs `ikeward off`. It passes where nothing is left of the VPN:

- no job, no `charon`, no socket, no mark and no record;
- no file in `/etc/resolver`;
- no reject route at a floor, and no route through a utun;
- `status` exits 5.

### 7. Homebrew's config directory

`fs_usage -f filesys` watches charon and swanctl as the VPN goes on and off. The trial passes
where neither opens a file under `/opt/homebrew/etc`, which is the user's, and charon opens files
of `/etc/ikeward`. A run that saw none of the second kind proves nothing, so it fails.

## What the script changes

The script starts charon, sets floors and routes, writes `/etc/resolver` files, kills a process
by its pid and tells mDNSResponder to drop its cache. Every other change is ikeward's, and
`ikeward off` removes it. A script killed half way leaves what `ikeward status` names, and
`ikeward off` mends it. A kill in trial 1 or 2 may leave the charon that the script ran by hand.
Stop it by its pid first, as `ikeward off` refuses to run beside it.

It changes no setting of macOS's: you do, where trial 5 says so, and undo it.

## A trial that fails

A failed trial becomes an issue of its own, with what the script printed, the server's address and
the ranges taken out. The fix is a new tag of ikeward, which the trial runs again. Trial 1 comes
first again, as the trials after it wait for it.

#!/bin/sh
# Tries ikeward on a real Mac, which no test reaches: docs/macos-trial.md says how to run each
# trial and what passes. Each trial prints ok or FAIL, and the script pauses where a person acts.
# It starts and stops the VPN, sets routes and kills charon: run it on a Mac that nothing else
# needs, at its keyboard and not over a session through the VPN.
#
#   sudo sh tests/macos/trial.sh [N...]
#
# N names the trials to run, 1 to 7, and none runs them all. Trial 1 runs first, and where it
# fails, nothing else is tried. IKEWARD, SWANCTL and CHARON name the programs, GRANTS the granted
# ranges and SERVER the VPN server's address, where the script cannot find them. TIMEOUT is on's.

set -u

: "${IKEWARD:=/usr/local/sbin/ikeward}"
: "${SWANCTL:=/opt/homebrew/opt/strongswan/bin/swanctl}"
: "${CHARON:=/opt/homebrew/opt/strongswan/libexec/ipsec/charon}"
: "${TIMEOUT:=90s}"
: "${TTY:=/dev/tty}"
: "${SETTINGS:=/var/db/ikeward/settings}"
LABEL=com.github.zadykian.ikeward
STRONGSWAN_CONF=/etc/ikeward/strongswan.conf
SWANCTL_DIR=/etc/ikeward/swanctl
OPENSSL_CONF=/etc/ikeward/openssl.cnf
export STRONGSWAN_CONF SWANCTL_DIR OPENSSL_CONF
PATH=$PATH:/usr/sbin:/sbin:/opt/homebrew/bin
FAILED=0
CHARON_PID=
PIDS=
WORK=

say() {
    printf '%s\n' "$*"
}

# note prints the evidence of a trial, the lines of stdin.
note() {
    sed 's/^/    | /'
}

pass() {
    say "ok   $1"
}

fail() {
    say "FAIL $1: $2"
    FAILED=$((FAILED + 1))
}

die() {
    say "trial.sh: $*" >&2
    exit 2
}

# pause waits for a person, who has done what $1 says.
pause() {
    printf '\n>> %s\n   Press Enter when it is done. ' "$1" >&2
    read -r _ <&3
}

# ask succeeds where a person answers y to $1.
ask() {
    printf '\n>> %s [y/n] ' "$1" >&2
    read -r reply <&3 || return 1
    [ "$reply" = y ]
}

# within succeeds where the command, from the second argument on, succeeds within $1 seconds.
within() {
    left=$1
    shift
    while [ "$left" -gt 0 ]; do
        "$@" && return 0
        sleep 1
        left=$((left - 1))
    done
    return 1
}

# setting prints the values of a key of ikeward's settings, one a line.
setting() {
    awk -v key="$1" '$1 == key { print $2 }' "$SETTINGS"
}

# status_code prints the exit status of ikeward status: 0 on, 5 off, any other neither.
status_code() {
    "$IKEWARD" status >/dev/null 2>&1
    echo $?
}

vpn_on() {
    [ "$(status_code)" = 0 ] && return 0
    "$IKEWARD" on --timeout "$TIMEOUT" >"$WORK/on" 2>&1 && return 0
    tail -n 12 "$WORK/on" | note
    return 1
}

# vpn_off turns the VPN off, and succeeds where ikeward off does.
vpn_off() {
    "$IKEWARD" off >"$WORK/off" 2>&1 && return 0
    tail -n 12 "$WORK/off" | note
    return 1
}

# granted prints the ranges the server granted, GRANTS' or those of the child SA.
granted() {
    if [ -n "${GRANTS:-}" ]; then
        printf '%s\n' "$GRANTS" | tr ' ' '\n'
        return
    fi
    "$SWANCTL" --list-sas 2>/dev/null | awk '$1 == "remote" {
        for (i = 2; i <= NF; i++) if ($i ~ /^[0-9.]+\/[0-9]+$/) print $i }'
}

# address_in prints an address inside the range $1, its first host.
address_in() {
    echo "$1" | awk -F'[./]' '{ printf "%d.%d.%d.%d\n", $1, $2, $3, $4 + ($5 < 31) }'
}

# route_link prints the link that the route to $1 leaves by.
route_link() {
    route -n get "$1" 2>&1 | awk '$1 == "interface:" { print $2 }'
}

# server_address prints the VPN server's address, SERVER's or the IKE SA's.
server_address() {
    echo "${SERVER:-$("$SWANCTL" --list-sas 2>/dev/null |
        sed -n 's/^ *remote .*@ \([^[ ]*\)\[.*/\1/p' | head -n 1)}"
}

# watch captures the packets of the link $2 that the filter $3 selects, to the file $1.
watch() {
    tcpdump -nl -i "$2" "$3" >"$1" 2>/dev/null &
    PIDS="$PIDS $!"
}

# probe sends packets to $1, which the running captures read. stop_watch ends them.
probe() {
    sleep 1
    ping -c 2 -t 3 "$1" >/dev/null 2>&1
    sleep 1
}

stop_watch() {
    for pid in $PIDS; do
        kill "$pid" 2>/dev/null
        wait "$pid" 2>/dev/null
    done
    PIDS=
}

# packets prints the number of packets that the capture in the file $1 holds: the lines that
# start with a time. Apple's tcpdump writes an empty line as it ends.
packets() {
    grep -c '^[0-9][0-9]:[0-9][0-9]:[0-9][0-9]' "$1" || true
}

# uplink_clear prints the filter of the packets that the Mac itself sends in clear to the range $1.
# A reply to a Mac whose LAN lies in the range has another source, and the LAN's own subnet has
# a longer route than any floor.
uplink_clear() {
    echo "src host $UPLINK_ADDR and dst net $1 and not dst net $UPLINK_NET"
}

# uplink_net prints the subnet of the link $1 as tcpdump takes it: NETWORK mask NETMASK. libpcap
# refuses an address with host bits set, so the address is masked to its network.
uplink_net() {
    ifconfig "$1" | awk '
        function hex(c) { return index("0123456789abcdef", c) - 1 }
        $1 == "inet" && $3 == "netmask" {
            split($2, a, ".")
            h = substr($4, 3)
            for (i = 1; i <= 4; i++) {
                m = hex(substr(h, 2 * i - 1, 1)) * 16 + hex(substr(h, 2 * i, 1))
                n = a[i] - a[i] % (256 - m)
                net = net (i > 1 ? "." : "") n
                mask = mask (i > 1 ? "." : "") m
            }
            print net " mask " mask
            exit
        }'
}

# sa_out prints the packets that the CHILD SAs have sent, as swanctl counts them.
sa_out() {
    "$SWANCTL" --list-sas 2>/dev/null | awk '$1 == "out" {
        for (i = 2; i < NF; i++) if ($(i + 1) ~ /^packets/) n += $i }
        END { print n + 0 }'
}

# charon_pid prints the pid that launchd gives the job's charon.
charon_pid() {
    launchctl print "system/$LABEL" 2>/dev/null | awk '$1 == "pid" && $2 == "=" { print $3 }'
}

cleanup() {
    stop_watch
    if [ -n "$CHARON_PID" ]; then
        kill "$CHARON_PID" 2>/dev/null
    fi
    if [ -n "$WORK" ]; then
        rm -rf "$WORK"
    fi
}

preflight() {
    [ "$(uname -s)" = Darwin ] || die "ikeward is tried on a Mac, not on $(uname -s)"
    [ "$(id -u)" = 0 ] || die "run it as root: sudo sh $0"
    [ -x "$IKEWARD" ] || die "no ikeward at $IKEWARD"
    [ -x "$CHARON" ] && [ -x "$SWANCTL" ] || die "no Homebrew's strongSwan: brew install strongswan"
    [ -r "$SETTINGS" ] || die "no $SETTINGS: run ikeward install with the profile first"
    [ -r "$TTY" ] || die "no terminal to ask a person on: $TTY"
    exec 3<"$TTY"
    WORK=$(mktemp -d) || die "no temporary directory"
    trap cleanup EXIT
    [ "$(status_code)" = 5 ] || die "the VPN is not off: run ikeward off, and status exits 5"
    ! pgrep -x charon >/dev/null || die "a charon runs, which the trials would take for theirs"
    UPLINK=$(route_link default)
    [ -n "$UPLINK" ] || die "no default route: the Mac is on no network"
    UPLINK_ADDR=$(ipconfig getifaddr "$UPLINK")
    [ -n "$UPLINK_ADDR" ] || die "$UPLINK has no IPv4 address"
    UPLINK_NET=$(uplink_net "$UPLINK")
    say "Trying $("$IKEWARD" --version 2>&1 | head -n 1) on $(sw_vers -productVersion), uplink $UPLINK"
}

# picked succeeds where the trial $1 is among the arguments, or none was given.
picked() {
    case " $PICK " in
    *" $1 "*) return 0 ;;
    esac
    return 1
}

main() {
    PICK="$*"
    [ $# -gt 0 ] || PICK="1 2 3 4 5 6 7"
    preflight
    # shellcheck source=/dev/null # the trials' file lies beside this one
    . "$(dirname "$0")/trials.sh"
    if picked 1 || picked 2; then
        trial_hand || {
            say "Trial 1 failed: nothing else is tried."
            exit 1
        }
    fi
    picked 3 && trial_routes
    picked 4 && trial_names
    picked 5 && trial_launchd
    picked 6 && trial_network
    picked 7 && trial_files
    vpn_off || fail "off" "ikeward off failed after the trials"
    say "$FAILED trial(s) failed"
    [ "$FAILED" = 0 ]
}

main "$@"

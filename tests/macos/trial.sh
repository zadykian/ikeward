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
STRONGSWAN_CONF=/etc/ikeward/strongswan.conf
SWANCTL_DIR=/etc/ikeward/swanctl
export STRONGSWAN_CONF SWANCTL_DIR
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

# status_code prints the exit status of ikeward status: 0 on, 5 off, any other neither.
status_code() {
    "$IKEWARD" status >/dev/null 2>&1
    echo $?
}

# vpn_off turns the VPN off, and succeeds where ikeward off does.
vpn_off() {
    "$IKEWARD" off >"$WORK/off" 2>&1 && return 0
    tail -n 12 "$WORK/off" | note
    return 1
}

stop_watch() {
    for pid in $PIDS; do
        kill "$pid" 2>/dev/null
        wait "$pid" 2>/dev/null
    done
    PIDS=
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
    vpn_off || fail "off" "ikeward off failed after the trials"
    say "$FAILED trial(s) failed"
    [ "$FAILED" = 0 ]
}

main "$@"

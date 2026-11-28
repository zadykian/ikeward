# The seven trials of trial.sh, which sources this file: it has no shebang and runs alone nowhere.
# Each function prints an ok or a FAIL line for each fact it tries, and the evidence beneath it.

: "${SOCKET:=/var/run/ikeward.vici}"

sa_installed() {
    "$SWANCTL" --list-sas 2>/dev/null | grep -q INSTALLED
}

# load_all has swanctl load the connection, which works once charon answers: a socket file does
# not show that, as a charon that was killed leaves its own.
load_all() {
    "$SWANCTL" --load-all --noprompt >"$WORK/load.log" 2>&1
}

# hand_start runs Homebrew's charon by hand, with root's files and no job of launchd's, and
# loads the connection. It succeeds where the child SA is installed within a minute.
hand_start() {
    "$CHARON" >"$WORK/charon.log" 2>&1 &
    CHARON_PID=$!
    within 20 load_all || return 1
    within 60 sa_installed
}

# hand_stop ends the charon of hand_start, and has off clear the routes that updown set.
hand_stop() {
    kill "$CHARON_PID" 2>/dev/null
    wait "$CHARON_PID" 2>/dev/null
    CHARON_PID=
    vpn_off
}

# trial_hand runs trials 1 and 2, which share one charon.
trial_hand() {
    if ! hand_start; then
        fail "1 tunnel" "charon by hand installed no SA within a minute"
        cat "$WORK/charon.log" "$WORK/load.log" 2>/dev/null | tail -n 20 | note
        hand_stop
        return 1
    fi
    pass "1 tunnel: charon by hand, as root with root's files, installed its SAs"
    "$SWANCTL" --list-sas | note
    "$SWANCTL" --stats | grep -i plugins | note
    netstat -s -p ipsec 2>&1 | head -n 20 | note
    picked 2 && trial_ports
    hand_stop || fail "1 off" "ikeward off failed after charon by hand"
}

# trial_ports tries what holds the ports, with charon up.
trial_ports() {
    say "Holders of UDP 500 and 4500:"
    lsof -nP -iUDP:500 -iUDP:4500 2>&1 | note
    udp=$(lsof -nP -a -p "$CHARON_PID" -iUDP 2>/dev/null | tail -n +2)
    echo "$udp" | note
    if [ -n "$udp" ] && echo "$udp" | awk '{ n = $9; sub(/->.*/, "", n); sub(/.*:/, "", n)
        if (n == 500 || n == 4500) bad = 1 } END { exit bad }'; then
        pass "2 ports: charon holds ports of its own choice, and no 500 or 4500"
    else
        fail "2 ports" "charon holds no UDP socket, or holds 500 or 4500"
    fi
    "$SWANCTL" --list-sas | sed -En 's/^ *(local|remote) .*@ [0-9.]*\[([0-9]*)\].*/\1 port \2/p' | note
    say "net.inet.ipsec.esp_port is $(sysctl -n net.inet.ipsec.esp_port 2>&1)"
    ask "Is a WireGuard tunnel up on this Mac? Bring one up first, then answer y: n skips this." ||
        return 0
    sleep 5
    if sa_installed && ask "Does the WireGuard tunnel still pass traffic, with the SA up?"; then
        pass "2 esp_port: the tunnel and WireGuard's work together"
    else
        fail "2 esp_port" "the SA went, or WireGuard stopped passing traffic"
    fi
}

# The seven trials of trial.sh, which sources this file: it has no shebang and runs alone nowhere.
# Each function prints an ok or a FAIL line for each fact it tries, and the evidence beneath it.

: "${SOCKET:=/var/run/ikeward.vici}"
DNS=$(setting dns)
DOMAINS=$(setting domain)
PROBE=$(setting probe)
[ -n "$PROBE" ] || PROBE=$(echo "$DOMAINS" | head -n 1)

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

# trial_routes tries each granted range, then charon killed while the VPN is on.
trial_routes() {
    vpn_on || {
        fail "3 routes" "ikeward on failed"
        return
    }
    RANGES=$(granted)
    server=$(server_address)
    [ -n "$RANGES" ] && [ -n "$server" ] || {
        fail "3 routes" "no granted range or no server address: set GRANTS and SERVER"
        return
    }
    for range in $RANGES; do
        addr=$(address_in "$range")
        link=$(route_link "$addr")
        case $link in
        utun*) ;;
        *)
            fail "3 routes $range" "$addr leaves by ${link:-no link}, not a utun"
            continue
            ;;
        esac
        watch "$WORK/clear" "$UPLINK" "dst net $range"
        watch "$WORK/sealed" "$UPLINK" "host $server and (esp or udp)"
        watch "$WORK/inner" "$link" "dst host $addr"
        probe "$addr"
        stop_watch
        if [ "$(packets "$WORK/clear")" = 0 ] && [ "$(packets "$WORK/sealed")" -gt 0 ] &&
            [ "$(packets "$WORK/inner")" -gt 0 ]; then
            pass "3 routes $range: $addr leaves encrypted, and none in clear by $UPLINK"
        else
            fail "3 routes $range" "$(packets "$WORK/clear") in clear by $UPLINK, \
$(packets "$WORK/sealed") encrypted, $(packets "$WORK/inner") in $link"
        fi
    done
    pid=$(charon_pid)
    [ -n "$pid" ] || {
        fail "3 floors" "launchd names no pid for the job's charon"
        return
    }
    kill -9 "$pid"
    sleep 3
    say "status exits $(status_code) with charon killed: 1 is neither on nor off"
    for range in $RANGES; do
        addr=$(address_in "$range")
        watch "$WORK/clear" "$UPLINK" "dst net $range"
        probe "$addr"
        stop_watch
        route -n get "$addr" 2>&1 | note
        if route -n get "$addr" 2>&1 | grep -q REJECT && [ "$(packets "$WORK/clear")" = 0 ]; then
            pass "3 floors $range: charon killed, the floor holds and no packet leaves"
        else
            fail "3 floors $range" "no reject route for $addr, or $(packets "$WORK/clear") left in clear"
        fi
    done
    vpn_off
}

# flush_names drops what the system's resolver kept of a name.
flush_names() {
    dscacheutil -flushcache
    killall -HUP mDNSResponder 2>/dev/null
    sleep 2
}

# resolves succeeds where the system's resolver, which dig and nslookup skip, answers $1.
resolves() {
    dscacheutil -q host -a name "$1" | tee "$WORK/names" | grep -q '^ip_address'
}

# scoped succeeds where scutil lists the domain $1 with the resolver DNS.
scoped() {
    scutil --dns | awk -v d="$1" -v ns="$DNS" '/^resolver #/ { dom = "" }
        $1 == "domain" { dom = $3 }
        $1 ~ /^nameserver\[/ && dom == d && $3 == ns { found = 1 } END { exit !found }'
}

# trial_names tries the names with the VPN on, and off.
trial_names() {
    vpn_on || {
        fail "4 names" "ikeward on failed"
        return
    }
    flush_names
    for domain in $DOMAINS; do
        if scoped "$domain"; then
            pass "4 names on: scutil --dns sends $domain to $DNS"
        else
            fail "4 names on" "scutil --dns holds no resolver of $domain with $DNS"
        fi
    done
    if resolves "$PROBE"; then
        pass "4 names on: dscacheutil resolves $PROBE"
    else
        fail "4 names on" "dscacheutil resolves no $PROBE"
    fi
    vpn_off
    flush_names
    for domain in $DOMAINS; do
        ! scoped "$domain" || fail "4 names off" "scutil --dns still sends $domain to $DNS"
    done
    if resolves "$PROBE"; then
        fail "4 names off" "dscacheutil still resolves $PROBE"
        note <"$WORK/names"
    else
        pass "4 names off: $PROBE resolves no more"
    fi
}

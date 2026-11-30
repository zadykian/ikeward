# The seven trials of trial.sh, which sources this file: it has no shebang and runs alone nowhere.
# Each function prints an ok or a FAIL line for each fact it tries, and the evidence beneath it.

: "${SOCKET:=/var/run/ikeward.vici}"
DNS=$(setting dns)
DOMAINS=$(setting domain)
FLOORS=$(setting floor)
PROBE=$(setting probe)
[ -n "$PROBE" ] || PROBE=$(echo "$DOMAINS" | head -n 1)

sa_installed() {
    "$SWANCTL" --list-sas 2>/dev/null | grep -q INSTALLED
}

status_passes() {
    [ "$(status_code)" = 0 ]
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
        watch "$WORK/clear" "$UPLINK" "$(uplink_clear "$range")"
        watch "$WORK/sealed" "$UPLINK" "host $server and (esp or udp)"
        before=$(sa_out)
        probe "$addr"
        stop_watch
        after=$(sa_out)
        if [ "$(packets "$WORK/clear")" = 0 ] && [ "$(packets "$WORK/sealed")" -gt 0 ] &&
            [ "$after" -gt "$before" ]; then
            pass "3 routes $range: $addr leaves encrypted, and none in clear by $UPLINK"
        else
            fail "3 routes $range" "$(packets "$WORK/clear") in clear by $UPLINK, \
$(packets "$WORK/sealed") encrypted, the CHILD SA sent $((after - before))"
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
        watch "$WORK/clear" "$UPLINK" "$(uplink_clear "$range")"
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

# trial_launchd tries launchd's start of root's plist, the firewall's block-all and VICI.
trial_launchd() {
    vpn_off
    pause "Watch the screen: ikeward on runs next, and macOS may show a prompt."
    vpn_on || fail "5 launchd" "ikeward on failed"
    if ask "Did macOS show a prompt, as for a background item, an incoming connection or a network?"; then
        fail "5 launchd" "a prompt showed"
    else
        pass "5 launchd: no prompt showed"
    fi
    launchctl print "system/$LABEL" 2>&1 | head -n 12 | note
    if launchctl print "system/$LABEL" >/dev/null 2>&1 && [ -S "$SOCKET" ] &&
        "$SWANCTL" --stats >/dev/null 2>&1; then
        pass "5 launchd: root's plist is loaded, and VICI answers at $SOCKET"
    else
        fail "5 launchd" "no job $LABEL, or VICI is silent at $SOCKET"
    fi
    pause "System Settings, Network, Firewall, Options: turn on Block all incoming connections."
    /usr/libexec/ApplicationFirewall/socketfilterfw --getblockall 2>&1 | note
    vpn_off
    if ask "Does the line above say that all incoming connections are blocked?" && vpn_on &&
        status_passes; then
        pass "5 firewall: on and its status pass with block-all on"
    else
        fail "5 firewall" "block-all is not on, or on failed with it"
    fi
    pause "Turn Block all incoming connections off again, if it was off before."
}

# nothing_left prints what a VPN that is off leaves, and succeeds where it is nothing.
nothing_left() {
    left=
    launchctl print "system/$LABEL" >/dev/null 2>&1 && left="$left the job $LABEL;"
    pgrep -x charon >/dev/null && left="$left a charon process;"
    for path in "$SOCKET" /var/run/ikeward.stopping /var/db/ikeward/on; do
        [ ! -e "$path" ] || left="$left $path;"
    done
    for domain in $DOMAINS; do
        [ ! -e "/etc/resolver/$domain" ] || left="$left /etc/resolver/$domain;"
    done
    for floor in $FLOORS; do
        ! route -n get -inet -net "$floor" 2>&1 | grep -q REJECT || left="$left the floor $floor;"
    done
    for range in ${RANGES:-}; do
        case $(route_link "$(address_in "$range")") in
        utun*) left="$left a route to $range;" ;;
        esac
    done
    [ "$(status_code)" = 5 ] || left="$left status that does not exit 5;"
    [ -z "$left" ] || say "left:$left"
    [ -z "$left" ]
}

# reconnects waits for the tunnel to pass status, after a person did what $2 says.
reconnects() {
    pause "$2"
    if within 150 status_passes; then
        pass "6 $1: charon connects again"
    else
        fail "6 $1" "status does not pass within 150 seconds"
        "$IKEWARD" status 2>&1 | tail -n 12 | note
    fi
}

# trial_network tries sleep and wake and a change of network, then off.
trial_network() {
    vpn_on || {
        fail "6 network" "ikeward on failed"
        return
    }
    RANGES=$(granted)
    reconnects sleep "Sleep the Mac by pmset sleepnow, wait ten seconds, and wake it."
    reconnects "change of network" "Join another network, a hotspot or another Wi-Fi."
    vpn_off
    if nothing_left; then
        pass "6 off: no route, process or file is left"
    else
        fail "6 off" "it left what the line above names"
    fi
}

# trial_files tries that charon and swanctl open no file in Homebrew's config directory.
trial_files() {
    vpn_off
    fs_usage -w -f filesys charon swanctl >"$WORK/fs" 2>&1 &
    PIDS="$PIDS $!"
    sleep 3
    vpn_on || fail "7 files" "ikeward on failed"
    "$SWANCTL" --list-conns >/dev/null 2>&1
    "$SWANCTL" --list-sas >/dev/null 2>&1
    vpn_off
    sleep 2
    stop_watch
    ours=$(grep -c '/etc/ikeward' "$WORK/fs")
    theirs=$(grep -c '/opt/homebrew/etc' "$WORK/fs")
    grep '/opt/homebrew/etc' "$WORK/fs" | head -n 10 | note
    if [ "$theirs" = 0 ] && [ "$ours" -gt 0 ]; then
        pass "7 files: $ours opens of /etc/ikeward, none under /opt/homebrew/etc"
    else
        fail "7 files" "$theirs opens under /opt/homebrew/etc, $ours of /etc/ikeward"
    fi
}

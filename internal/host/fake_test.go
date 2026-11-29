package host

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/strongswan/govici/vici"
)

// VICI's packet types and message elements, as strongSwan's src/libcharon/plugins/vici/README.md
// gives them.
const (
	cmdRequest      = 0
	cmdResponse     = 1
	eventRegister   = 3
	eventUnregister = 4
	eventConfirm    = 5
	event           = 7

	sectionStart = 1
	sectionEnd   = 2
	keyValue     = 3
	listStart    = 4
	listItem     = 5
	listEnd      = 6
)

// encode is m as VICI encodes a message.
func encode(m *vici.Message) []byte {
	var b bytes.Buffer
	name := func(kind byte, s string) {
		b.WriteByte(kind)
		b.WriteByte(byte(len(s)))
		b.WriteString(s)
	}
	value := func(s string) {
		b.Write(binary.BigEndian.AppendUint16(nil, uint16(len(s))))
		b.WriteString(s)
	}
	for _, key := range m.Keys() {
		switch v := m.Get(key).(type) {
		case string:
			name(keyValue, key)
			value(v)
		case []string:
			name(listStart, key)
			for _, item := range v {
				b.WriteByte(listItem)
				value(item)
			}
			b.WriteByte(listEnd)
		case *vici.Message:
			name(sectionStart, key)
			b.Write(encode(v))
			b.WriteByte(sectionEnd)
		}
	}
	return b.Bytes()
}

// packet is a VICI packet of type kind, holding body, and named name where kind takes a name.
func packet(kind byte, name string, body []byte) []byte {
	p := []byte{kind}
	if name != "" {
		p = append(append(p, byte(len(name))), name...)
	}
	p = append(p, body...)
	return append(binary.BigEndian.AppendUint32(nil, uint32(len(p))), p...)
}

// fakeCharon is charon on a socket in a temporary directory, which it returns. It confirms every
// event's registration, and answers each command with events, named as the last event registered,
// then with response. requests gets the packet of each command.
func fakeCharon(t *testing.T, events []*vici.Message,
	response *vici.Message) (string, <-chan []byte) {
	t.Helper()
	// macOS caps a socket's path at 104 bytes, which a directory of t.TempDir passes under its
	// long TMPDIR. One under /tmp keeps the path short.
	dir, err := os.MkdirTemp("/tmp", "vici") //nolint:usetesting // its path fits a socket on macOS
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) }) //nolint:errcheck // the test is over
	socket := filepath.Join(dir, "charon.vici")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() }) //nolint:errcheck // the test is over
	requests := make(chan []byte, 10)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close() //nolint:errcheck // the fake is done
		var registered string
		for serve(conn, events, response, requests, &registered) {
		}
	}()
	return socket, requests
}

// serve reads a packet from conn and answers it, as fakeCharon does. It keeps the name of the
// last event registered in registered, and returns whether conn is still open.
func serve(conn net.Conn, events []*vici.Message, response *vici.Message,
	requests chan<- []byte, registered *string) bool {
	size := make([]byte, 4)
	if _, err := io.ReadFull(conn, size); err != nil {
		return false
	}
	p := make([]byte, binary.BigEndian.Uint32(size))
	if _, err := io.ReadFull(conn, p); err != nil {
		return false
	}
	var answer []byte
	switch p[0] {
	case eventRegister:
		*registered = string(p[2 : 2+p[1]])
		answer = packet(eventConfirm, "", nil)
	case eventUnregister:
		answer = packet(eventConfirm, "", nil)
	case cmdRequest:
		requests <- p
		for _, e := range events {
			answer = append(answer, packet(event, *registered, encode(e))...)
		}
		answer = append(answer, packet(cmdResponse, "", encode(response))...)
	}
	_, err := conn.Write(answer)
	return err == nil
}

// message is a VICI message of the keys and values in pairs, in their order.
func message(t *testing.T, pairs ...any) *vici.Message {
	t.Helper()
	m := vici.NewMessage()
	for i := 0; i < len(pairs); i += 2 {
		if err := m.Set(pairs[i].(string), pairs[i+1]); err != nil {
			t.Fatal(err)
		}
	}
	return m
}

// tableEntry is a route of fakeRouteCmd's table: through link, by gateway where it has one.
type tableEntry struct {
	gateway, link string
	reject        bool
}

// fakeRouteCmd is route(8) over one table, as XNU holds it: one route to a prefix at most, and the
// routes through a utun dropped as the utun ends. get with -net answers a prefix's own route
// alone, and with -host the longest that holds the address. Its links are a utun that holds vip,
// until it ends, and one that holds newVIP. It runs /sbin/route alone, records the commands that
// change the table as route, and fails each that errs names.
type fakeRouteCmd struct {
	table   map[netip.Prefix]tableEntry
	ended   bool
	errs    map[string]error
	changed []string
}

// vip is the virtual address that utun4 holds, and newVIP the one that utun5 holds.
var vip, newVIP = netip.MustParseAddr("203.0.113.130"), netip.MustParseAddr("203.0.113.132")

// errNotInTable is route(8)'s error where the table holds no such route, as Commands returns it.
var errNotInTable = errors.New("exit status 1: route: writing to routing socket: not in table")

// newRouteCmd is route(8) over a table that holds a default route by en0, and routes.
func newRouteCmd(routes map[string]tableEntry) *fakeRouteCmd {
	f := &fakeRouteCmd{table: map[netip.Prefix]tableEntry{
		netip.MustParsePrefix("0.0.0.0/0"): {gateway: "192.168.1.1", link: "en0"}}}
	for p, e := range routes {
		f.table[netip.MustParsePrefix(p)] = e
	}
	return f
}

// routeTable is a RouteTable on f, and on its links.
func (f *fakeRouteCmd) routeTable() RouteTable {
	return RouteTable{Runner: f, Utuns: Utuns{list: f.links}}
}

func (f *fakeRouteCmd) links() ([]linkAddrs, error) {
	links := []linkAddrs{{"utun5", []netip.Prefix{netip.PrefixFrom(newVIP, 32)}}}
	if !f.ended {
		links = append(links, linkAddrs{"utun4", []netip.Prefix{netip.PrefixFrom(vip, 32)}})
	}
	return links, nil
}

// end ends utun4, and XNU drops the routes through it.
func (f *fakeRouteCmd) end() {
	f.ended = true
	maps.DeleteFunc(f.table, func(_ netip.Prefix, e tableEntry) bool { return e.link == "utun4" })
}

func (f *fakeRouteCmd) Run(name string, args ...string) (string, error) {
	command := strings.Join(append([]string{"route"}, args...), " ")
	if err := f.errs[command]; err != nil {
		return "", err
	}
	if len(args) < 5 || name != routeProgram || args[0] != "-n" || args[2] != "-inet" {
		return "", fmt.Errorf("unknown command %s", command)
	}
	p, err := netip.ParsePrefix(args[4])
	if args[3] == "-host" {
		p, err = netip.ParsePrefix(args[4] + "/32")
	}
	if err != nil {
		return "", err
	}
	if args[1] == "get" {
		return f.get(p, args[3] == "-host")
	}
	f.changed = append(f.changed, command)
	_, exists := f.table[p]
	switch more := strings.Join(args[5:], " "); {
	case args[1] == "delete" && exists:
		delete(f.table, p)
	case args[1] == "delete":
		return "", errNotInTable
	case exists:
		return "", errors.New("exit status 1: route: writing to routing socket: File exists")
	case more == "127.0.0.1 -reject":
		f.table[p] = tableEntry{gateway: "127.0.0.1", link: "lo0", reject: true}
	case strings.HasPrefix(more, "-interface "):
		f.table[p] = tableEntry{link: strings.TrimPrefix(more, "-interface ")}
	default:
		return "", fmt.Errorf("unknown command %s", command)
	}
	return "", nil
}

// get prints the route to p as route get does, or fails as where there is none. With -host, it
// prints the longest that holds p's address.
func (f *fakeRouteCmd) get(p netip.Prefix, host bool) (string, error) {
	dst, ok := p, false
	if _, ok = f.table[p]; !ok && host {
		for q := range f.table {
			if q.Contains(p.Addr()) && (!ok || q.Bits() > dst.Bits()) {
				dst, ok = q, true
			}
		}
	}
	if !ok {
		return "", errNotInTable
	}
	return printRoute(p.Addr(), dst, f.table[dst]), nil
}

// printRoute is route get's output for to, whose route goes to dst as e says.
func printRoute(to netip.Addr, dst netip.Prefix, e tableEntry) string {
	var b strings.Builder
	fmt.Fprintf(&b, "   route to: %s\n", to)
	flags := "UP,DONE,STATIC"
	switch dst.Bits() {
	case 0:
		b.WriteString("destination: default\n       mask: default\n")
	case 32:
		fmt.Fprintf(&b, "destination: %s\n", dst.Addr())
		flags += ",HOST"
	default:
		fmt.Fprintf(&b, "destination: %s\n       mask: %s\n", dst.Addr(),
			net.IP(net.CIDRMask(dst.Bits(), 32)))
	}
	if e.gateway != "" {
		fmt.Fprintf(&b, "    gateway: %s\n", e.gateway)
		flags += ",GATEWAY"
	}
	if e.reject {
		flags += ",REJECT"
	}
	fmt.Fprintf(&b, "  interface: %s\n      flags: <%s>\n", e.link, flags)
	return b.String()
}

package host

import (
	"bytes"
	"encoding/binary"
	"io"
	"net"
	"os"
	"path/filepath"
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

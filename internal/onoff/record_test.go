package onoff

import (
	"errors"
	"net/netip"
	"reflect"
	"strings"
	"testing"
)

// Record reads back as written: its floors, then its domains. One that names nothing is removed.
func TestRecord(t *testing.T) {
	m := newMac()
	s := m.system(&strings.Builder{})
	want := record{floors: []netip.Prefix{floorA, floorB}, domains: []string{"example.test"}}
	if err := s.writeRecord(want); err != nil {
		t.Fatal(err)
	}
	got, err := s.readRecord()
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("read %+v, %v; want %+v", got, err, want)
	}
	if err := s.writeRecord(record{}); err != nil {
		t.Fatal(err)
	}
	if _, ok := m.files[Record]; ok {
		t.Errorf("an empty record stays")
	}
	if got, err := s.readRecord(); err != nil || !got.empty() {
		t.Errorf("no record reads as %+v, %v", got, err)
	}
}

// with adds what the other names once; without keeps what the other lacks.
func TestRecordSets(t *testing.T) {
	a := record{floors: []netip.Prefix{floorA}, domains: []string{"example.test"}}
	b := record{floors: []netip.Prefix{floorA, floorB}, domains: []string{"example.net"}}
	if got, want := a.with(b), (record{floors: []netip.Prefix{floorA, floorB},
		domains: []string{"example.test", "example.net"}}); !reflect.DeepEqual(got, want) {
		t.Errorf("with: %+v, want %+v", got, want)
	}
	got, want := a.without(b), record{domains: []string{"example.test"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("without: %+v, want %+v", got, want)
	}
}

// A line that is neither a floor nor a domain fails the read, with its number, as does a read
// that fails.
func TestRecordErrors(t *testing.T) {
	for _, test := range []struct{ line, want string }{
		{"floor 10.88.0.0", `line 2: "floor 10.88.0.0" is neither floor CIDR nor domain NAME`},
		{"floor fd00::/8", `line 2: "floor fd00::/8" is neither floor CIDR nor domain NAME`},
		{"domain ../etc", `line 2: "domain ../etc" is neither floor CIDR nor domain NAME`},
		{"domain", `line 2: "domain" is neither floor CIDR nor domain NAME`},
	} {
		m := newMac()
		m.files[Record] = recordHeader + test.line + "\n"
		_, err := m.system(&strings.Builder{}).readRecord()
		if want := Record + ": " + test.want; err == nil || err.Error() != want {
			t.Errorf("%q: %v, want %q", test.line, err, want)
		}
	}
	m := newMac()
	m.fail["read "+Record] = errors.New("permission denied")
	_, err := m.system(&strings.Builder{}).readRecord()
	if want := "cannot read " + Record + ": permission denied"; err == nil || err.Error() != want {
		t.Errorf("%v, want %q", err, want)
	}
}

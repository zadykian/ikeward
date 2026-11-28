package onoff

import (
	"errors"
	"fmt"
	"io/fs"
	"net/netip"
	"slices"
	"strings"

	"github.com/zadykian/ikeward/internal/files"
)

// Record is what on set, which off removes: the floors and the domains whose files in
// /etc/resolver it wrote. On writes it before it sets either, so that off finds each wherever on
// stops. Off removes it last.
const Record = files.MacOSRecords + "/on"

// recordHeader starts Record, and says whose file it holds.
const recordHeader = "# Written by ikeward on: what it set, which ikeward off removes.\n"

// record is what Record holds.
type record struct {
	floors  []netip.Prefix
	domains []string
}

// of is the record of settings: their floors and domains.
func of(settings files.Settings) record {
	return record{floors: settings.Floors, domains: settings.Domains}
}

// empty is whether r names nothing.
func (r record) empty() bool { return len(r.floors) == 0 && len(r.domains) == 0 }

// with is r, then what o names that r does not.
func (r record) with(o record) record {
	out := record{floors: slices.Clone(r.floors), domains: slices.Clone(r.domains)}
	for _, p := range o.floors {
		if !slices.Contains(out.floors, p) {
			out.floors = append(out.floors, p)
		}
	}
	for _, d := range o.domains {
		if !slices.Contains(out.domains, d) {
			out.domains = append(out.domains, d)
		}
	}
	return out
}

// without is what r names that o does not.
func (r record) without(o record) record {
	var out record
	for _, p := range r.floors {
		if !slices.Contains(o.floors, p) {
			out.floors = append(out.floors, p)
		}
	}
	for _, d := range r.domains {
		if !slices.Contains(o.domains, d) {
			out.domains = append(out.domains, d)
		}
	}
	return out
}

// readRecord reads Record. No file names nothing.
func (s System) readRecord() (record, error) {
	data, _, err := s.Files.Read(Record)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return record{}, nil
	case err != nil:
		return record{}, fmt.Errorf("cannot read %s: %w", Record, err)
	}
	var r record
	for i, line := range strings.Split(string(data), "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, _ := strings.Cut(line, " ")
		p, err := netip.ParsePrefix(value)
		switch {
		case key == "floor" && err == nil && p.Addr().Is4():
			r.floors = append(r.floors, p.Masked())
		case key == "domain" && value != "" && !strings.ContainsAny(value, " /"):
			r.domains = append(r.domains, value)
		default:
			return record{}, fmt.Errorf("%s: line %d: %q is neither floor CIDR nor domain NAME",
				Record, i+1, line)
		}
	}
	return r, nil
}

// writeRecord writes r as Record, or removes Record where r names nothing.
func (s System) writeRecord(r record) error {
	if r.empty() {
		if err := s.Files.Remove(Record); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("cannot remove %s: %w", Record, err)
		}
		return nil
	}
	var b strings.Builder
	b.WriteString(recordHeader)
	for _, p := range r.floors {
		b.WriteString("floor " + p.String() + "\n")
	}
	for _, d := range r.domains {
		b.WriteString("domain " + d + "\n")
	}
	if err := s.Files.Write(Record, []byte(b.String()), 0o644); err != nil {
		return fmt.Errorf("cannot write %s: %w", Record, err)
	}
	return nil
}

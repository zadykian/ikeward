package host

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"net/netip"
	"path"
	"slices"
	"strings"

	"github.com/zadykian/ikeward/internal/install"
)

// ResolverDir is macOS's resolvers by domain: a file named for a domain sends the lookups of names
// under it to the nameservers it names, as resolver(5) says.
const ResolverDir = "/etc/resolver"

// resolverMark is the first line of a file that ikeward writes in ResolverDir. It tells ikeward's
// files from another's, which it leaves.
const resolverMark = "# Written by ikeward, which removes it at off."

// ResolverFiles are the files of ResolverDir that send the remote network's names to its resolver
// on macOS, one for each domain.
type ResolverFiles struct {
	// Files hold ResolverDir's files.
	Files install.Files
}

// ResolverFile is what a file of ResolverDir holds, as ikeward reads it.
type ResolverFile struct {
	// Ours is whether ikeward wrote the file: whether its first line is resolverMark.
	Ours bool
	// Nameservers are the addresses that its nameserver lines give, in their order.
	Nameservers []netip.Addr
}

// Names is whether the file sends its domain's lookups to dns, whoever wrote it.
func (f ResolverFile) Names(dns netip.Addr) bool {
	return slices.Contains(f.Nameservers, dns)
}

// Read reads domain's file. Where there is none, the error wraps fs.ErrNotExist.
func (r ResolverFiles) Read(domain string) (ResolverFile, error) {
	file, err := resolverFile(domain)
	if err != nil {
		return ResolverFile{}, err
	}
	data, _, err := r.Files.Read(file)
	if err != nil {
		return ResolverFile{}, fmt.Errorf("%s: %w", file, err)
	}
	return parseResolver(data), nil
}

// Sends is whether domain's file sends its lookups to dns, whoever wrote it, and whether ikeward
// did. No file is neither. status reads them.
func (r ResolverFiles) Sends(domain string, dns netip.Addr) (sends, ours bool, err error) {
	f, err := r.Read(domain)
	if errors.Is(err, fs.ErrNotExist) {
		return false, false, nil
	}
	return f.Names(dns), f.Ours, err
}

// Set writes domain's file, mode 0644, which sends its lookups to dns alone, and returns true. It
// leaves a file that ikeward did not write unchanged, and returns false.
func (r ResolverFiles) Set(domain string, dns netip.Addr) (bool, error) {
	file, err := resolverFile(domain)
	if err != nil {
		return false, err
	}
	want := []byte(resolverMark + "\nnameserver " + dns.String() + "\n")
	data, mode, err := r.Files.Read(file)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return false, fmt.Errorf("%s: %w", file, err)
	case !parseResolver(data).Ours:
		return false, nil
	case bytes.Equal(data, want) && mode == 0o644:
		return true, nil
	}
	if err := r.Files.Write(file, want, 0o644); err != nil {
		return false, fmt.Errorf("%s: %w", file, err)
	}
	return true, nil
}

// Remove removes domain's file where ikeward wrote it, and returns whether it did. It leaves
// another's, and passes over a file that is not there.
func (r ResolverFiles) Remove(domain string) (bool, error) {
	f, err := r.Read(domain)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return false, nil
	case err != nil:
		return false, err
	case !f.Ours:
		return false, nil
	}
	file := path.Join(ResolverDir, domain)
	if err := r.Files.Remove(file); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, fmt.Errorf("%s: %w", file, err)
	}
	return true, nil
}

// resolverFile is domain's file in ResolverDir, where domain is a file's name there.
func resolverFile(domain string) (string, error) {
	if domain == "" || domain == "." || domain == ".." || strings.Contains(domain, "/") {
		return "", fmt.Errorf("the domain %q is no file's name in %s", domain, ResolverDir)
	}
	return path.Join(ResolverDir, domain), nil
}

// parseResolver reads a file of ResolverDir. A nameserver line whose address does not parse names
// none, as no lookup could go to it.
func parseResolver(data []byte) ResolverFile {
	var f ResolverFile
	lines := bufio.NewScanner(bytes.NewReader(data))
	for first := true; lines.Scan(); first = false {
		line := lines.Text()
		f.Ours = f.Ours || first && line == resolverMark
		fields := strings.Fields(line)
		if len(fields) < 2 || fields[0] != "nameserver" {
			continue
		}
		if addr, err := netip.ParseAddr(fields[1]); err == nil {
			f.Nameservers = append(f.Nameservers, addr)
		}
	}
	return f
}

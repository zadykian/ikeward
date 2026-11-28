package install

import (
	"context"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net/netip"
	"path"
	"slices"
	"strings"

	"github.com/zadykian/ikeward/internal/routing"
	"github.com/zadykian/ikeward/internal/status"
)

// file is a file of fakeFiles.
type file struct {
	data []byte
	mode fs.FileMode
}

// fakeFiles is a root directory in memory, which fails where told to.
type fakeFiles struct {
	files map[string]file
	// dirs are the directories, by path, with their modes.
	dirs map[string]fs.FileMode
	// writes lists the paths written, in order, and removes those removed. made lists the
	// directories made or set, and unmade those removed; ops lists each write, mkdir and rmdir in
	// order.
	writes, removes, made, unmade, ops []string
	// failRead, failWrite, failRemove and failMkdir fail the operation on a path.
	failRead, failWrite, failRemove, failMkdir map[string]error
}

func newFakeFiles() *fakeFiles {
	return &fakeFiles{files: map[string]file{}, dirs: map[string]fs.FileMode{},
		failRead: map[string]error{}, failWrite: map[string]error{},
		failRemove: map[string]error{}, failMkdir: map[string]error{}}
}

func (f *fakeFiles) Read(path string) ([]byte, fs.FileMode, error) {
	if err := f.failRead[path]; err != nil {
		return nil, 0, err
	}
	got, ok := f.files[path]
	if !ok {
		return nil, 0, fs.ErrNotExist
	}
	return slices.Clone(got.data), got.mode, nil
}

func (f *fakeFiles) Write(path string, data []byte, mode fs.FileMode) error {
	if err := f.failWrite[path]; err != nil {
		return err
	}
	f.writes = append(f.writes, path)
	f.ops = append(f.ops, "write "+path)
	f.files[path] = file{slices.Clone(data), mode}
	return nil
}

// paths are the paths of f's files, sorted.
func (f *fakeFiles) paths() []string {
	return slices.Sorted(maps.Keys(f.files))
}

// fakeRunner runs no command: it records each, answers dpkg-query from installed and systemctl
// list-unit-files from noUnit, and fails those that fail names. systemctl show says each unit is
// as install leaves it, but where states names a property, and resolvectl prints resolved.
type fakeRunner struct {
	commands []string
	// installed are the packages dpkg-query reports installed.
	installed map[string]bool
	// noUnit are the units systemd lacks.
	noUnit map[string]bool
	// states are properties of units, as "UNIT PROPERTY", and their values.
	states   map[string]string
	resolved string
	// fail fails the command whose line it names, and failOnce the first time it runs.
	fail, failOnce map[string]error
}

func newFakeRunner(installed ...string) *fakeRunner {
	r := &fakeRunner{installed: map[string]bool{}, noUnit: map[string]bool{},
		fail: map[string]error{}, failOnce: map[string]error{}, states: map[string]string{},
		resolved: resolved}
	for _, name := range installed {
		r.installed[name] = true
	}
	return r
}

func (r *fakeRunner) Run(name string, args ...string) (string, error) {
	line := strings.Join(append([]string{name}, args...), " ")
	r.commands = append(r.commands, line)
	if err := r.fail[line]; err != nil {
		return "", err
	}
	if err := r.failOnce[line]; err != nil {
		delete(r.failOnce, line)
		return "", err
	}
	if name == "systemctl" && args[0] == "list-unit-files" {
		unit := args[len(args)-1]
		if r.noUnit[unit] {
			return "", errors.New("exit status 1")
		}
		return unit + " enabled disabled\n", nil
	}
	if name == "systemctl" && args[0] == "show" {
		return r.show(args[len(args)-1]), nil
	}
	if name == "resolvectl" {
		return r.resolved, nil
	}
	if name == "dpkg-query" {
		pkg := args[len(args)-1]
		switch {
		case r.installed[pkg]:
			return "installed", nil
		case pkg == "libcharon-extra-plugins":
			// Removed, but not purged.
			return "config-files", nil
		}
		return "", fmt.Errorf("exit status 1: dpkg-query: no packages found matching %s", pkg)
	}
	return "", nil
}

// show is what systemctl show prints of unit: what states names, else the unit as install leaves
// it, and the watchdog's service as its timer leaves it between runs.
func (r *fakeRunner) show(unit string) string {
	values := []string{"LoadState=loaded", "ActiveState=active", "UnitFileState=enabled",
		"NeedDaemonReload=no"}
	if unit == Service {
		values[1], values[2] = "ActiveState=inactive", "UnitFileState=static"
	}
	var out strings.Builder
	for _, v := range values {
		key, _, _ := strings.Cut(v, "=")
		if state, ok := r.states[unit+" "+key]; ok {
			v = key + "=" + state
		}
		out.WriteString(v + "\n")
	}
	return out.String()
}

// ran is r's commands but the queries: dpkg-query's, systemctl list-unit-files' and show's, and
// resolvectl's.
func (r *fakeRunner) ran() []string {
	var ran []string
	for _, line := range r.commands {
		if !strings.HasPrefix(line, "dpkg-query ") &&
			!strings.HasPrefix(line, "systemctl list-unit-files ") &&
			!strings.HasPrefix(line, "systemctl show ") && !strings.HasPrefix(line, "resolvectl ") {
			ran = append(ran, line)
		}
	}
	return ran
}

// fakeTables are nftables' tables, with those that tables names, which records those removed.
// hasErr fails HasTable, and removeErr RemoveTable. The NAT table's rule has NATed no connection.
type fakeTables struct {
	tables            map[string]bool
	removed           []string
	hasErr, removeErr error
}

func (f *fakeTables) HasTable(name string) (bool, error) { return f.tables[name], f.hasErr }

func (f *fakeTables) Connections() (uint64, error) {
	if !f.tables[routing.NATTable] {
		return 0, routing.Missing{Err: errors.New("there is no table ip " + routing.NATTable)}
	}
	return 0, nil
}

func (f *fakeTables) RemoveTable(name string) error {
	if f.removeErr != nil {
		return f.removeErr
	}
	f.removed = append(f.removed, name)
	delete(f.tables, name)
	return nil
}

// fakeNetwork is a kernel with rules, and routes by table, which records the rules removed, and
// removes the routes of a table. It has the links that links names, with addrs' addresses, and
// records those removed. The errors fail HasLink, RemoveLink, Rules, RemoveRule and RemoveRoutes.
type fakeNetwork struct {
	rules              []routing.Rule
	routes             map[int][]status.Route
	links              map[string]bool
	addrs              map[string][]netip.Prefix
	removed, unruled   []string
	linkErr, removeErr error
	rulesErr, ruleErr  error
	routesErr          error
}

func (f *fakeNetwork) HasLink(name string) (bool, error) { return f.links[name], f.linkErr }

func (f *fakeNetwork) RemoveLink(name string) error {
	if f.removeErr != nil {
		return f.removeErr
	}
	f.removed = append(f.removed, name)
	delete(f.links, name)
	return nil
}

func (f *fakeNetwork) Addrs(link string) ([]netip.Prefix, error) { return f.addrs[link], nil }

func (f *fakeNetwork) Rules() ([]routing.Rule, error) { return slices.Clone(f.rules), f.rulesErr }

func (f *fakeNetwork) RemoveRule(rule routing.Rule) error {
	if f.ruleErr != nil {
		return f.ruleErr
	}
	f.unruled = append(f.unruled, rule.String())
	f.rules = slices.DeleteFunc(f.rules, func(r routing.Rule) bool { return r == rule })
	return nil
}

func (f *fakeNetwork) Routes(table int) ([]status.Route, error) { return f.routes[table], nil }

func (f *fakeNetwork) RemoveRoutes(table int) (int, error) {
	if f.routesErr != nil {
		return 0, f.routesErr
	}
	n := len(f.routes[table])
	delete(f.routes, table)
	return n, nil
}

// fakeCharon is charon as it loads the files on files. It has the connection where its file is
// there, and the certificates of /etc/swanctl/x509, with their key where /etc/swanctl/private
// holds one. It holds those of /etc/swanctl/x509ca as a CA's. Where err is set, it fails, and the
// no fields leave out what they name.
type fakeCharon struct {
	files                       *fakeFiles
	err                         error
	noConn, noCert, noKey, noCA bool
}

func (c *fakeCharon) HasConn(_ context.Context, name string) (bool, error) {
	_, ok := c.files.files["/etc/swanctl/conf.d/"+name+".conf"]
	return ok && !c.noConn, c.err
}

func (c *fakeCharon) Certs(context.Context) ([]Cert, error) {
	key := slices.ContainsFunc(c.files.paths(), func(p string) bool {
		return strings.HasPrefix(p, "/etc/swanctl/private/")
	})
	var certs []Cert
	for _, p := range c.files.paths() {
		dir, _ := path.Split(p)
		block, _ := pem.Decode(c.files.files[p].data)
		switch {
		case block == nil:
		case dir == "/etc/swanctl/x509/" && !c.noCert:
			certs = append(certs, Cert{DER: block.Bytes, Key: key && !c.noKey})
		case dir == "/etc/swanctl/x509ca/" && !c.noCA:
			certs = append(certs, Cert{DER: block.Bytes, CA: true})
		}
	}
	return certs, c.err
}

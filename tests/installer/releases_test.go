package installer

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// arches are those the releases publish ikeward for, as they name the binaries:
// ikeward-linux-ARCH.
var arches = []string{"amd64", "arm64"}

// fakeBinary is the script a release of version serves as ikeward for arch. It prints
// "ikeward version VERSION" for --version, as ikeward does, and fails for anything else.
func fakeBinary(version, arch string) string {
	return "#!/bin/sh\n# ikeward-linux-" + arch + "\n[ \"$*\" = --version ] || exit 2\n" +
		"echo 'ikeward version " + version + "'\n"
}

// publish makes a release of version at tag: a binary for each architecture, and ikeward.sha256
// listing them as make build does. At latest, it makes the release at vVERSION the latest one.
func (in *installer) publish(t *testing.T, tag, version string) {
	t.Helper()
	if tag == "latest" {
		tag = "v" + version
		in.makeLatest(t, tag)
	}
	var sums strings.Builder
	for _, arch := range arches {
		name, content := "ikeward-linux-"+arch, fakeBinary(version, arch)
		in.write(t, tag, name, content)
		fmt.Fprintf(&sums, "%x  %s\n", sha256.Sum256([]byte(content)), name)
	}
	in.write(t, tag, "ikeward.sha256", sums.String())
}

// makeLatest makes tag, whatever it holds, the latest release's, as GitHub's redirect names it.
func (in *installer) makeLatest(t *testing.T, tag string) {
	t.Helper()
	if err := os.MkdirAll(in.releases, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(in.releases, "latest"), []byte(tag), 0o644); err != nil {
		t.Fatal(err)
	}
}

// write writes the file name of the release at tag, or of the latest one at latest.
func (in *installer) write(t *testing.T, tag, name, content string) {
	t.Helper()
	dir := filepath.Join(in.releases, in.tag(t, tag))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// unpublish removes the file name from the release at tag, or from the latest one at latest.
func (in *installer) unpublish(t *testing.T, tag, name string) {
	t.Helper()
	if err := os.Remove(filepath.Join(in.releases, in.tag(t, tag), name)); err != nil {
		t.Fatal(err)
	}
}

// tag is tag, or the latest release's at latest.
func (in *installer) tag(t *testing.T, tag string) string {
	t.Helper()
	if tag != "latest" {
		return tag
	}
	data, err := os.ReadFile(filepath.Join(in.releases, "latest"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

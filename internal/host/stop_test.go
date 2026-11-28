package host

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Mark writes off's mark, Stopping finds it, and Clear removes it, and passes over none.
func TestStop(t *testing.T) {
	dir := t.TempDir()
	stop := Stop{Files: Root(dir)}
	if stopping, err := stop.Stopping(); stopping || err != nil {
		t.Errorf("Stopping before Mark: %v, %v; want no", stopping, err)
	}
	if err := stop.Mark(); err != nil {
		t.Fatalf("Mark: %v", err)
	}
	checkFile(t, filepath.Join(dir, "var", "run", "ikeward.stopping"), "ikeward off stops charon\n",
		0o644)
	if stopping, err := stop.Stopping(); !stopping || err != nil {
		t.Errorf("Stopping after Mark: %v, %v; want yes", stopping, err)
	}
	for range 2 {
		if err := stop.Clear(); err != nil {
			t.Errorf("Clear: %v", err)
		}
	}
	if stopping, err := stop.Stopping(); stopping || err != nil {
		t.Errorf("Stopping after Clear: %v, %v; want no", stopping, err)
	}
}

// Where the mark cannot be read, written or removed, each fails, and names the file.
func TestStopErrors(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "var", "run", "ikeward.stopping", "x"),
		0o755); err != nil {
		t.Fatal(err)
	}
	stop := Stop{Files: Root(dir)}
	if _, err := stop.Stopping(); errorText(err) != "/var/run/ikeward.stopping: not a regular file" {
		t.Errorf("Stopping: %v", err)
	}
	if err := stop.Mark(); !strings.HasPrefix(errorText(err), "/var/run/ikeward.stopping: ") {
		t.Errorf("Mark: %v, want it refused", err)
	}
	if err := stop.Clear(); !strings.HasPrefix(errorText(err), "/var/run/ikeward.stopping: ") {
		t.Errorf("Clear: %v, want it refused", err)
	}
}

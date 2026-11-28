package host

import "testing"

// Commands runs each program with DEBIAN_FRONTEND=noninteractive, so that apt-get asks nothing.
func TestCommandsEnv(t *testing.T) {
	out, err := Commands{}.Run("sh", "-c", `echo "$DEBIAN_FRONTEND"`)
	if err != nil || out != "noninteractive\n" {
		t.Errorf("Run: %q, %v; want %q", out, err, "noninteractive\n")
	}
}

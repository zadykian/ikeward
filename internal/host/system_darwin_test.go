package host

import "testing"

// Commands runs each program with ikeward's strongswan.conf and swanctl's directory, whatever the
// environment gives, so that swanctl reads no file of Homebrew's.
func TestCommandsEnv(t *testing.T) {
	t.Setenv("SWANCTL_DIR", "/opt/homebrew/etc/swanctl")
	out, err := Commands{}.Run("sh", "-c", `echo "$STRONGSWAN_CONF $SWANCTL_DIR"`)
	if want := "/etc/ikeward/strongswan.conf /etc/ikeward/swanctl\n"; err != nil || out != want {
		t.Errorf("Run: %q, %v; want %q", out, err, want)
	}
}

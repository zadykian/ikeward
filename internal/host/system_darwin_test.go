package host

import "testing"

// Commands runs each program with ikeward's strongswan.conf, swanctl's directory and openssl.cnf,
// whatever the environment gives, so that swanctl reads no file of Homebrew's.
func TestCommandsEnv(t *testing.T) {
	t.Setenv("SWANCTL_DIR", "/opt/homebrew/etc/swanctl")
	t.Setenv("OPENSSL_CONF", "/opt/homebrew/etc/openssl@4/openssl.cnf")
	out, err := Commands{}.Run("sh", "-c", `echo "$STRONGSWAN_CONF $SWANCTL_DIR $OPENSSL_CONF"`)
	want := "/etc/ikeward/strongswan.conf /etc/ikeward/swanctl /etc/ikeward/openssl.cnf\n"
	if err != nil || out != want {
		t.Errorf("Run: %q, %v; want %q", out, err, want)
	}
}

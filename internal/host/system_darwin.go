package host

import "github.com/zadykian/ikeward/internal/files"

// VICISocket is where charon takes VICI's commands on macOS, which only root may open: the socket
// that the strongswan.conf under /etc/ikeward gives charon and swanctl.
const VICISocket = files.MacOSSocket

// commandEnv is what Commands adds to a program's environment: ikeward's strongswan.conf and
// swanctl's directory, both under /etc/ikeward. Without them, swanctl reads the files of
// Homebrew's prefix, which are the user's.
var commandEnv = []string{"STRONGSWAN_CONF=" + files.MacOSConf,
	"SWANCTL_DIR=" + files.MacOSSwanctl}

package host

// VICISocket is where charon takes VICI's commands on macOS, which only root may open. The
// strongswan.conf under /etc/ikeward gives charon and swanctl this socket: the two are one value.
const VICISocket = "/var/run/ikeward.vici"

// commandEnv is what Commands adds to a program's environment: ikeward's strongswan.conf and
// swanctl's directory, both under /etc/ikeward. Without them, swanctl reads the files of
// Homebrew's prefix, which are the user's.
var commandEnv = []string{"STRONGSWAN_CONF=/etc/ikeward/strongswan.conf",
	"SWANCTL_DIR=/etc/ikeward/swanctl"}

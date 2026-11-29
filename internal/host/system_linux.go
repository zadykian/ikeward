package host

// VICISocket is where charon, strongSwan's daemon, takes VICI's commands: the socket the packaged
// vici.conf gives, which only root may open.
const VICISocket = "/run/charon.vici"

// commandEnv is what Commands adds to a program's environment: DEBIAN_FRONTEND=noninteractive, so
// that apt-get asks nothing.
var commandEnv = []string{"DEBIAN_FRONTEND=noninteractive"}

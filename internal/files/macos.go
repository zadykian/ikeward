package files

// macOS's paths and names. ikeward's files there are root's, under MacOSDir: not in
// /opt/homebrew/etc, Homebrew's directory and the user's, where the key would lie.
const (
	// MacOSDir holds ikeward's files of strongSwan and launchd on macOS.
	MacOSDir = "/etc/ikeward"
	// MacOSRecords holds ikeward's records on macOS, root's and mode 0700. macOS has no
	// /var/lib: its own daemons keep theirs under /var/db.
	MacOSRecords = "/var/db/ikeward"
	// MacOSSettings is SettingsFile's place on macOS.
	MacOSSettings = MacOSRecords + "/settings"
	// MacOSConf is the whole strongswan.conf that charon and swanctl read on macOS, as
	// STRONGSWAN_CONF names it, in place of Homebrew's.
	MacOSConf = MacOSDir + "/strongswan.conf"
	// MacOSOpenSSL is the OpenSSL configuration that OPENSSL_CONF names for charon and swanctl: an
	// empty file of root's, so that neither reads Homebrew's openssl.cnf, which the user owns.
	MacOSOpenSSL = MacOSDir + "/openssl.cnf"
	// MacOSSwanctl is swanctl's directory on macOS, as SWANCTL_DIR names it: its swanctl.conf, the
	// connection in conf.d, and the credentials.
	MacOSSwanctl = MacOSDir + "/swanctl"
	// MacOSPlist is launchd's job of charon. Outside /Library/LaunchDaemons, launchd loads it only
	// where ikeward asks, never at boot.
	MacOSPlist = MacOSDir + "/charon.plist"
	// MacOSLabel is the job's label in launchd.
	MacOSLabel = "com.github.zadykian.ikeward"
	// MacOSSocket is charon's VICI socket on macOS, which swanctl dials too.
	MacOSSocket = "/var/run/ikeward.vici"
	// MacOSCharon is Homebrew's charon, by the opt link that an upgrade of strongSwan keeps.
	MacOSCharon = "/opt/homebrew/opt/strongswan/libexec/ipsec/charon"
)

// macOSPlugins is charon's list. Without load_modular, charon ignores each plugin's load key and
// takes Homebrew's whole list, stroke and osx-attr too, so the list is explicit. It names the
// plugins that Homebrew's build has, which `--disable-defaults` leaves few: without
// kernel-pfkey, charon has no kernel interface and stops as it starts.
const macOSPlugins = "nonce x509 revocation constraints pubkey pkcs1 pkcs8 pem openssl " +
	"curve25519 kdf kernel-pfkey kernel-pfroute socket-default vici updown"

// macOSTemplates are macOS's files.
var macOSTemplates = parse([]source{
	{MacOSConf, macOSConfText},
	{MacOSOpenSSL, openSSLText},
	{MacOSSwanctl + "/swanctl.conf", swanctlText},
	{MacOSSwanctl + "/conf.d/" + Connection + ".conf", macOSConnectionText},
	{MacOSPlist, plistText},
	{MacOSSettings, settingsText},
})

// macOSConfText is strongswan.conf, whole: with STRONGSWAN_CONF set, charon and swanctl read no
// other file of strongSwan's settings, Homebrew's included.
const macOSConfText = `{{.Header}}
# charon and swanctl read this file alone, as STRONGSWAN_CONF names it.
charon {
    # Ports of charon's choice: macOS's own IKE may hold 500 and 4500.
    port = 0
    port_nat_t = 0
    # No route of charon's, past strongSwan's open issue 2963: ikeward updown
    # routes each range the server grants.
    install_routes = no
    # Where the server's name does not resolve, charon tries to connect again
    # every 30 seconds rather than give up for good.
    retry_initiate_interval = 30s
    # The server offers no MOBIKE, so after a move to another network charon
    # waits out its retransmits before it starts a new IKE SA. These give a dead
    # path up in about 22 seconds, not 165. keyingtries = 0 keeps it trying.
    retransmit_timeout = 2
    retransmit_base = 1.4
    retransmit_tries = 4

    # Homebrew's plugins but stroke, which would read ipsec.secrets and
    # ipsec.d in /opt/homebrew/etc, the user's, as root, and osx-attr: the
    # remote network's names go by /etc/resolver, not macOS's configuration.
    load = {{.Plugins}}

    plugins {
        vici {
            socket = unix://{{.Socket}}
        }
    }
}

swanctl {
    # swanctl reads none of charon's keys: without its own, it dials
    # charon.vici.
    socket = unix://{{.Socket}}
}
`

// openSSLText is an OpenSSL configuration with no setting. A file under /etc/ikeward says why it
// lies there, where /dev/null would not.
const openSSLText = `{{.Header}}
# charon and swanctl read this file as OPENSSL_CONF names it, in place of Homebrew's openssl.cnf in
# /opt/homebrew/etc, the user's. It sets nothing, as root's programs take no setting from the user.
`

// swanctlText is swanctl.conf. With SWANCTL_DIR set, swanctl reads that directory's alone, and
// loads the connection only through its include.
const swanctlText = `{{.Header}}
include conf.d/*.conf
`

// macOSConnectionText is Linux's connection without the interface ID, whose comments name what
// macOS has. The tunnel's address goes on a utun of charon's, and updown routes the ranges.
const macOSConnectionText = `{{.Header}}
connections {
    {{.Connection}} {
        remote_addrs = {{value .Server}}
{{- if ne .Port 500}}
        remote_port  = {{.Port}}
{{- end}}
        version      = 2
        proposals    = {{value .IKEProposals}}
        # An address from the server, which charon puts on a utun of its own.
        vips         = 0.0.0.0
        # A reconnect replaces the old SA rather than leave it beside the new.
        unique       = replace
        dpd_delay    = 30s
        # charon tries again each time the server leaves an attempt unanswered,
        # until the tunnel connects or an error ends it for good, as a refused
        # login. swanctl's default, 1, gives up after one: 165 s of retransmits.
        keyingtries  = 0

        local-1 {
            auth  = pubkey
            certs = {{value (print .Name "-cert.pem")}}
{{- if .LocalID}}
            id    = {{value .LocalID}}
{{- end}}
        }
        remote-1 {
            auth    = pubkey
            id      = {{value .RemoteID}}
            # Only the profile's CA may sign the server's certificate.
            cacerts = {{.CACert}}
        }

        children {
            {{.Connection}} {
                # Every address, which the VPN server narrows to the remote
                # network's ranges.
                remote_ts     = 0.0.0.0/0
                esp_proposals = {{value .ESPProposals}}
                # Routes each range the server grants through the tunnel as it
                # goes up, and removes the route as it goes down.
                updown        = {{.Binary}} updown
                # Up as swanctl --load-all loads the connection at ikeward on,
                # and again in a new IKE SA where the server stops answering
                # DPD's checks, or another exchange.
                start_action  = start
                dpd_action    = restart
                # Nothing where the server deletes the SA, as where a phone logs
                # in with the profile's identity: with start, the two would take
                # the SA from each other in a loop. Down until ikeward off and on.
                close_action  = none
            }
        }
    }
}
`

// plistText is launchd's job of charon. RunAtLoad starts charon as launchctl bootstrap loads the
// job. With no KeepAlive, a dead charon stays down, and the floors hold: one that launchd started
// again would hold no connection, as nothing would load one.
const plistText = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" ` +
	`"http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<!-- {{.Note}} -->
<plist version="1.0">
<dict>
    <key>Label</key>
    <string>{{.Label}}</string>
    <key>ProgramArguments</key>
    <array>
        <string>{{.Charon}}</string>
    </array>
    <key>EnvironmentVariables</key>
    <dict>
        <key>STRONGSWAN_CONF</key>
        <string>{{.Conf}}</string>
        <key>OPENSSL_CONF</key>
        <string>{{.OpenSSL}}</string>
    </dict>
    <key>RunAtLoad</key>
    <true/>
</dict>
</plist>
`

package files

import (
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"

	"github.com/zadykian/ikeward/internal/profile"
)

// The directories of swanctl's credentials under its own, from which swanctl --load-all loads
// them.
const (
	certDir = "x509/"
	caDir   = "x509ca/"
	keyDir  = "private/"
)

// Credentials returns the profile's credentials as the system sys's files, under the names the
// connection gives them. They are the client's certificate, NAME-cert.pem, the CA, and the
// client's key, NAME-key.pem, which only root may read. On macOS, root alone may read each. The key
// is PKCS #8 in PEM, which strongSwan reads for any kind of key.
func Credentials(sys OS, p *profile.Profile) ([]File, error) {
	var dir string
	var public fs.FileMode
	switch sys {
	case Linux:
		dir, public = "/etc/swanctl/", 0o644
	case MacOS:
		dir, public = MacOSSwanctl+"/", 0o600
	default:
		return nil, fmt.Errorf("cannot write the credentials: no system %d", int(sys))
	}
	if p == nil || p.Key == nil || p.Certificate == nil || p.CA == nil {
		return nil, errors.New("cannot write the credentials: the profile lacks them")
	}
	key, err := x509.MarshalPKCS8PrivateKey(p.Key)
	if err != nil {
		return nil, fmt.Errorf("cannot write the key of %s.p12: %w", p.Name, err)
	}
	return []File{
		{Path: dir + certDir + p.Name + "-cert.pem", Mode: public, Data: certificate(p.Certificate)},
		{Path: dir + caDir + CACert, Mode: public, Data: certificate(p.CA)},
		{Path: dir + keyDir + p.Name + "-key.pem", Mode: 0o600,
			Data: pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: key})},
	}, nil
}

// certificate is c in PEM.
func certificate(c *x509.Certificate) []byte {
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: c.Raw})
}

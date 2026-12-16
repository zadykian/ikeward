package profile

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestIssuedProfile reads a real profile where IKEWARD_PROFILE names its files' path without their
// extension, as /root/vpnclient, and logs its summary, which holds no secret. It reads the .sswan,
// a .p12 and a .mobileconfig where there is one, and the .p12's password from
// IKEWARD_PROFILE_PASSWORD_FILE's file. Where the .p12 and the .sswan both hold the key, they must
// give the same key, certificate and CA. Run with -v; CI sets neither, so the test skips.
func TestIssuedProfile(t *testing.T) {
	profile := os.Getenv("IKEWARD_PROFILE")
	if profile == "" {
		t.Skip("IKEWARD_PROFILE names no profile")
	}
	read := func(ext string, optional bool) File {
		data, err := os.ReadFile(profile + ext)
		if optional && errors.Is(err, fs.ErrNotExist) {
			return File{}
		}
		if err != nil {
			t.Fatal(err)
		}
		return File{filepath.Base(profile + ext), data}
	}
	files := Files{P12: read(".p12", true), SSwan: read(".sswan", false),
		Mobileconfig: read(".mobileconfig", true)}
	password := func() (string, error) {
		passwordFile := os.Getenv("IKEWARD_PROFILE_PASSWORD_FILE")
		if passwordFile == "" {
			return "", errors.New("IKEWARD_PROFILE_PASSWORD_FILE names no file")
		}
		password, err := os.ReadFile(passwordFile)
		return strings.TrimSuffix(string(password), "\n"), err
	}
	p, err := Parse(files, password)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range p.Summary() {
		t.Log(line)
	}

	if files.P12.Name == "" {
		return
	}
	files.P12 = File{}
	alone, err := Parse(files, password)
	if errors.Is(err, ErrNoP12) {
		return
	}
	if err != nil {
		t.Fatalf("the .sswan alone: %v", err)
	}
	if !matches(alone.Key, p.Certificate) || !alone.Certificate.Equal(p.Certificate) ||
		!alone.CA.Equal(p.CA) {
		t.Errorf("the .sswan alone gives the certificate %s and the CA %s, or a key, unlike the .p12's",
			alone.Certificate.Subject, alone.CA.Subject)
	}
}

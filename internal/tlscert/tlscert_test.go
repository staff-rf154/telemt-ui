package tlscert

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPaths(t *testing.T) {
	dir := "/data/tls"
	cert, key := Paths(dir, "selfsigned")
	if cert != filepath.Join(dir, "cert.pem") || key != filepath.Join(dir, "key.pem") {
		t.Fatalf("selfsigned paths = %q, %q", cert, key)
	}
	cert, key = Paths(dir, "custom")
	if cert != filepath.Join(dir, "custom-cert.pem") || key != filepath.Join(dir, "custom-key.pem") {
		t.Fatalf("custom paths = %q, %q", cert, key)
	}
	cert, key = Paths(dir, "none")
	if cert != "" || key != "" {
		t.Fatalf("none paths = %q, %q", cert, key)
	}
}

func TestGenerateSelfSignedDNS(t *testing.T) {
	dir := t.TempDir()
	certPath, keyPath := Paths(dir, "selfsigned")
	if err := GenerateSelfSigned(certPath, keyPath, "vpn.example.com"); err != nil {
		t.Fatalf("generate: %v", err)
	}
	info, err := ParseFile(certPath)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if !info.SelfSigned {
		t.Error("expected self-signed certificate")
	}
	if info.Expired {
		t.Error("fresh certificate must not be expired")
	}
	if len(info.DNSNames) != 1 || info.DNSNames[0] != "vpn.example.com" {
		t.Errorf("dns names = %v", info.DNSNames)
	}
	if info.FingerprintSHA256 == "" {
		t.Error("empty fingerprint")
	}
	if st, err := os.Stat(keyPath); err != nil {
		t.Fatalf("key stat: %v", err)
	} else if st.Mode().Perm() != 0o600 {
		t.Errorf("key mode = %o, want 600", st.Mode().Perm())
	}
}

func TestGenerateSelfSignedIP(t *testing.T) {
	dir := t.TempDir()
	certPath, keyPath := Paths(dir, "selfsigned")
	if err := GenerateSelfSigned(certPath, keyPath, "203.0.113.7"); err != nil {
		t.Fatalf("generate: %v", err)
	}
	info, err := ParseFile(certPath)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(info.IPAddresses) != 1 || info.IPAddresses[0] != "203.0.113.7" {
		t.Errorf("ip addresses = %v", info.IPAddresses)
	}
	if len(info.DNSNames) != 0 {
		t.Errorf("dns names = %v", info.DNSNames)
	}
}

func TestEnsureSelfSignedKeepsExisting(t *testing.T) {
	dir := t.TempDir()
	certPath, keyPath := Paths(dir, "selfsigned")
	if err := EnsureSelfSigned(certPath, keyPath, "a.example.com"); err != nil {
		t.Fatalf("first ensure: %v", err)
	}
	first, err := os.ReadFile(certPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := EnsureSelfSigned(certPath, keyPath, "b.example.com"); err != nil {
		t.Fatalf("second ensure: %v", err)
	}
	second, err := os.ReadFile(certPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(first) != string(second) {
		t.Error("existing certificate must be kept")
	}
}

func TestValidatePair(t *testing.T) {
	dirA := t.TempDir()
	certA, keyA := Paths(dirA, "custom")
	if err := GenerateSelfSigned(certA, keyA, "a.example.com"); err != nil {
		t.Fatalf("generate A: %v", err)
	}
	dirB := t.TempDir()
	certB, keyB := Paths(dirB, "custom")
	if err := GenerateSelfSigned(certB, keyB, "b.example.com"); err != nil {
		t.Fatalf("generate B: %v", err)
	}
	certPEM, _ := os.ReadFile(certA)
	keyPEM, _ := os.ReadFile(keyA)
	if _, err := ValidatePair(certPEM, keyPEM); err != nil {
		t.Fatalf("valid pair rejected: %v", err)
	}
	otherKey, _ := os.ReadFile(keyB)
	if _, err := ValidatePair(certPEM, otherKey); err == nil {
		t.Fatal("mismatched pair accepted")
	}
}

// Package tlscert generates, reads and validates TLS certificate pairs for
// the UI listener. Files are kept in the data dir so the container can
// rewrite them at runtime without a rebuild.
package tlscert

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Info is the public metadata of a certificate.
type Info struct {
	Subject           string   `json:"subject"`
	Issuer            string   `json:"issuer"`
	DNSNames          []string `json:"dns_names"`
	IPAddresses       []string `json:"ip_addresses"`
	NotBefore         string   `json:"not_before"`
	NotAfter          string   `json:"not_after"`
	FingerprintSHA256 string   `json:"fingerprint_sha256"`
	SelfSigned        bool     `json:"self_signed"`
	Expired           bool     `json:"expired"`
}

// Paths returns the certificate and key paths for a TLS mode inside dir.
func Paths(dir, mode string) (certPath, keyPath string) {
	switch mode {
	case "selfsigned":
		return filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem")
	case "custom":
		return filepath.Join(dir, "custom-cert.pem"), filepath.Join(dir, "custom-key.pem")
	default:
		return "", ""
	}
}

// EnsureSelfSigned generates a self-signed certificate when one of the files
// is missing. Existing files are left untouched.
func EnsureSelfSigned(certPath, keyPath, host string) error {
	if fileExists(certPath) && fileExists(keyPath) {
		return nil
	}
	return GenerateSelfSigned(certPath, keyPath, host)
}

// GenerateSelfSigned writes a fresh self-signed certificate and key.
func GenerateSelfSigned(certPath, keyPath, host string) error {
	if err := os.MkdirAll(filepath.Dir(certPath), 0o750); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(keyPath), 0o750); err != nil {
		return err
	}
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return err
	}
	cn := strings.TrimSpace(host)
	if cn == "" {
		cn = "localhost"
	}
	now := time.Now()
	tmpl := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: cn},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.Add(825 * 24 * time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
	}
	if ip := net.ParseIP(cn); ip != nil {
		tmpl.IPAddresses = []net.IP{ip}
	} else {
		tmpl.DNSNames = []string{cn}
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	if err != nil {
		return err
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(priv)})
	return WritePair(certPath, keyPath, certPEM, keyPEM)
}

// WritePair atomically writes the certificate (0644) and key (0600).
func WritePair(certPath, keyPath string, certPEM, keyPEM []byte) error {
	if err := writeFileAtomic(certPath, certPEM, 0o644); err != nil {
		return err
	}
	return writeFileAtomic(keyPath, keyPEM, 0o600)
}

// ParseFile reads the first certificate from a PEM file.
func ParseFile(certPath string) (Info, error) {
	raw, err := os.ReadFile(certPath)
	if err != nil {
		return Info{}, err
	}
	block, _ := pem.Decode(raw)
	if block == nil || block.Type != "CERTIFICATE" {
		return Info{}, errors.New("tlscert: no certificate PEM block")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return Info{}, err
	}
	return infoFrom(cert), nil
}

// ValidatePair checks that cert and key form a matching pair.
func ValidatePair(certPEM, keyPEM []byte) (Info, error) {
	pair, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return Info{}, err
	}
	if len(pair.Certificate) == 0 {
		return Info{}, errors.New("tlscert: empty certificate chain")
	}
	cert, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		return Info{}, err
	}
	return infoFrom(cert), nil
}

func infoFrom(cert *x509.Certificate) Info {
	sum := sha256.Sum256(cert.Raw)
	dns := append([]string(nil), cert.DNSNames...)
	ips := make([]string, 0, len(cert.IPAddresses))
	for _, ip := range cert.IPAddresses {
		ips = append(ips, ip.String())
	}
	selfSigned := false
	if cert.Subject.String() == cert.Issuer.String() {
		if err := cert.CheckSignature(cert.SignatureAlgorithm, cert.RawTBSCertificate, cert.Signature); err == nil {
			selfSigned = true
		}
	}
	return Info{
		Subject:           cert.Subject.String(),
		Issuer:            cert.Issuer.String(),
		DNSNames:          dns,
		IPAddresses:       ips,
		NotBefore:         cert.NotBefore.UTC().Format(time.RFC3339),
		NotAfter:          cert.NotAfter.UTC().Format(time.RFC3339),
		FingerprintSHA256: hex.EncodeToString(sum[:]),
		SelfSigned:        selfSigned,
		Expired:           time.Now().After(cert.NotAfter),
	}
}

func writeFileAtomic(path string, data []byte, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(name)
		}
	}()
	if err := tmp.Chmod(mode); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("tlscert: chmod temp: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(name, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir() && info.Size() > 0
}

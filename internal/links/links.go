// Package links builds and validates tg:// proxy links.
package links

import (
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strconv"
	"strings"
)

// Settings is an effective link address.
type Settings struct {
	Host   string
	Port   int
	Source string
}

// Build returns a tg://proxy link.
func Build(host string, port int, secret string) string {
	return fmt.Sprintf("tg://proxy?server=%s&port=%d&secret=%s", formatHost(host), port, secret)
}

// FakeTLSSecret builds the MTProto Fake-TLS link secret:
// "ee" + 32-hex client secret + hex(tls_domain).
func FakeTLSSecret(secret, domain string) string {
	secret = strings.TrimSpace(secret)
	d := strings.TrimSpace(domain)
	if secret == "" || d == "" {
		return secret
	}
	return "ee" + secret + hex.EncodeToString([]byte(d))
}

// Display returns host:port with IPv6 brackets.
func Display(host string, port int) string {
	return net.JoinHostPort(strings.Trim(host, "[]"), strconv.Itoa(port))
}

func formatHost(host string) string {
	h := strings.Trim(strings.TrimSpace(host), "[]")
	if ip, err := netip.ParseAddr(h); err == nil && ip.Is6() {
		return "[" + h + "]"
	}
	return h
}

// NormalizeHost validates a host and strips IPv6 brackets.
func NormalizeHost(host string) (string, error) {
	h := strings.TrimSpace(host)
	h = strings.TrimPrefix(h, "http://")
	h = strings.TrimPrefix(h, "https://")
	h = strings.TrimSuffix(h, "/")
	if h == "" {
		return "", nil
	}
	if strings.ContainsAny(h, "/?#@ \t") {
		return "", errors.New("адрес не должен содержать схему, путь, пробелы или @")
	}
	h = strings.Trim(h, "[]")
	if ip, err := netip.ParseAddr(h); err == nil {
		return ip.String(), nil
	}
	if strings.Contains(h, ":") {
		return "", errors.New("IPv6-адрес должен быть корректным; скобки необязательны")
	}
	if err := validateDomain(h); err != nil {
		return "", err
	}
	return strings.ToLower(h), nil
}

func validateDomain(h string) error {
	if len(h) > 253 {
		return errors.New("домен слишком длинный")
	}
	labels := strings.Split(h, ".")
	for _, label := range labels {
		if label == "" || len(label) > 63 {
			return errors.New("некорректный домен")
		}
		for i, r := range label {
			ok := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-'
			if !ok {
				return errors.New("домен может содержать только буквы, цифры и дефис")
			}
			if r == '-' && (i == 0 || i == len(label)-1) {
				return errors.New("метка домена не может начинаться или заканчиваться дефисом")
			}
		}
	}
	return nil
}

// ValidatePort checks the TCP port range.
func ValidatePort(port int) error {
	if port < 1 || port > 65535 {
		return errors.New("порт должен быть в диапазоне 1..65535")
	}
	return nil
}

// Effective chooses the first non-empty host/port by priority.
func Effective(uiHost string, uiPort int, envHost string, envPort int, telemtHost string, telemtPort int, autoHost string) Settings {
	switch {
	case uiHost != "":
		return Settings{Host: uiHost, Port: uiPort, Source: "ui"}
	case envHost != "":
		return Settings{Host: envHost, Port: envPort, Source: "env"}
	case telemtHost != "":
		return Settings{Host: telemtHost, Port: telemtPort, Source: "telemt"}
	default:
		return Settings{Host: autoHost, Port: telemtPort, Source: "auto"}
	}
}

// DetectHost returns the first non-loopback IPv4 address, or localhost.
func DetectHost() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return "localhost"
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			var ip net.IP
			switch v := addr.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			}
			if ip == nil || ip.IsLoopback() {
				continue
			}
			if v4 := ip.To4(); v4 != nil {
				return v4.String()
			}
		}
	}
	return "localhost"
}

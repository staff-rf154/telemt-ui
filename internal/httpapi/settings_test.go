package httpapi

import (
	"context"
	"testing"

	"github.com/staff-rf154/telemt-ui/internal/config"
)

func TestLinkSecretFallsBackToEnvDomain(t *testing.T) {
	s := &Server{cfg: &config.Config{TelemtTLSDomain: "staff-rf.ru"}}
	got := s.linkSecret(context.Background(), "eee27e8e40c6c2327bb163905bcb140a")
	want := "eeeee27e8e40c6c2327bb163905bcb140a73746166662d72662e7275"
	if got != want {
		t.Fatalf("linkSecret() = %q, want %q", got, want)
	}
}

func TestLinkSecretWithoutDomain(t *testing.T) {
	s := &Server{cfg: &config.Config{}}
	if got := s.linkSecret(context.Background(), "abc"); got != "abc" {
		t.Fatalf("linkSecret() = %q, want abc", got)
	}
	if got := s.linkSecret(context.Background(), ""); got != "" {
		t.Fatalf("linkSecret() empty = %q, want empty", got)
	}
}

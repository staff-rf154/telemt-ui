package links

import "testing"

func TestFakeTLSSecret(t *testing.T) {
	got := FakeTLSSecret("eee27e8e40c6c2327bb163905bcb140a", "staff-rf.ru")
	want := "eeeee27e8e40c6c2327bb163905bcb140a73746166662d72662e7275"
	if got != want {
		t.Fatalf("FakeTLSSecret() = %q, want %q", got, want)
	}
}

func TestFakeTLSSecretEmpty(t *testing.T) {
	if got := FakeTLSSecret("", "staff-rf.ru"); got != "" {
		t.Fatalf("empty secret: got %q, want empty", got)
	}
	if got := FakeTLSSecret("abc", ""); got != "abc" {
		t.Fatalf("empty domain: got %q, want abc", got)
	}
}

func TestBuildWithFakeTLSSecret(t *testing.T) {
	secret := FakeTLSSecret("eee27e8e40c6c2327bb163905bcb140a", "staff-rf.ru")
	got := Build("tmp.staff-rf.ru", 2443, secret)
	want := "tg://proxy?server=tmp.staff-rf.ru&port=2443&secret=eeeee27e8e40c6c2327bb163905bcb140a73746166662d72662e7275"
	if got != want {
		t.Fatalf("Build() = %q, want %q", got, want)
	}
}

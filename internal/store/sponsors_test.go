package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestSponsorCRUD(t *testing.T) {
	s := openTest(t, Options{})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	sp, err := s.CreateSponsor(ctx, Sponsor{Name: "Acme", ADTag: "0123456789abcdef0123456789abcdef", Channel: "@acme", Enabled: true})
	if err != nil {
		t.Fatalf("create sponsor: %v", err)
	}
	if sp.ID == "" || !sp.Enabled {
		t.Fatalf("unexpected sponsor: %+v", sp)
	}

	if _, err := s.CreateSponsor(ctx, Sponsor{Name: "Dup", ADTag: sp.ADTag}); !errors.Is(err, ErrDuplicateSponsor) {
		t.Fatalf("expected ErrDuplicateSponsor, got %v", err)
	}

	list, err := s.ListSponsors(ctx)
	if err != nil || len(list) != 1 {
		t.Fatalf("list sponsors: n=%d err=%v", len(list), err)
	}

	sp.Name = "Acme 2"
	sp.Enabled = false
	updated, err := s.UpdateSponsor(ctx, sp)
	if err != nil {
		t.Fatalf("update sponsor: %v", err)
	}
	if updated.Name != "Acme 2" || updated.Enabled {
		t.Fatalf("unexpected updated sponsor: %+v", updated)
	}

	if err := s.DeleteSponsor(ctx, sp.ID); err != nil {
		t.Fatalf("delete sponsor: %v", err)
	}
	if _, err := s.GetSponsor(ctx, sp.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestSponsorSettingsRoundTrip(t *testing.T) {
	s := openTest(t, Options{})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	cfg, err := s.GetSponsorSettings(ctx)
	if err != nil {
		t.Fatalf("get defaults: %v", err)
	}
	if cfg.IntervalSecs != 86400 || !cfg.ApplyToTelemt {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}

	want := SponsorSettings{
		Enabled: true, IntervalSecs: 3600,
		GlobalADTag:    "0123456789abcdef0123456789abcdef",
		UseMiddleProxy: true, ApplyToTelemt: false,
	}
	if err := s.SetSponsorSettings(ctx, want, "admin"); err != nil {
		t.Fatalf("set settings: %v", err)
	}
	got, err := s.GetSponsorSettings(ctx)
	if err != nil {
		t.Fatalf("get settings: %v", err)
	}
	if !got.Enabled || got.IntervalSecs != 3600 || !got.UseMiddleProxy || got.ApplyToTelemt || got.UpdatedBy != "admin" {
		t.Fatalf("unexpected settings: %+v", got)
	}

	at := time.Now().UTC().Truncate(time.Second)
	if err := s.SetSponsorLastRotated(ctx, at); err != nil {
		t.Fatalf("set last rotated: %v", err)
	}
	got, _ = s.GetSponsorSettings(ctx)
	if got.LastRotatedAt == nil || !got.LastRotatedAt.Equal(at) {
		t.Fatalf("unexpected last rotated: %+v", got.LastRotatedAt)
	}
}

func TestSponsorAssignmentsAndImpressions(t *testing.T) {
	s := openTest(t, Options{})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	sp, err := s.CreateSponsor(ctx, Sponsor{Name: "Acme", ADTag: "0123456789abcdef0123456789abcdef", Enabled: true})
	if err != nil {
		t.Fatalf("create sponsor: %v", err)
	}
	c1, err := s.CreateClient(ctx, Client{Username: "alice", Enabled: true})
	if err != nil {
		t.Fatalf("create client 1: %v", err)
	}
	c2, err := s.CreateClient(ctx, Client{Username: "bob", Enabled: true})
	if err != nil {
		t.Fatalf("create client 2: %v", err)
	}

	now := time.Now().UTC()
	until := now.Add(24 * time.Hour)
	err = s.ReplaceSponsorAssignments(ctx, []SponsorAssignment{
		{ClientID: c1.ID, SponsorID: sp.ID, AssignedAt: now, UntilAt: &until, Active: true},
		{ClientID: c2.ID, SponsorID: sp.ID, AssignedAt: now, UntilAt: &until, Active: true},
	})
	if err != nil {
		t.Fatalf("replace assignments: %v", err)
	}
	assignments, err := s.ListActiveSponsorAssignments(ctx)
	if err != nil || len(assignments) != 2 {
		t.Fatalf("list assignments: n=%d err=%v", len(assignments), err)
	}
	if assignments[0].Username == "" || assignments[0].SponsorName != "Acme" {
		t.Fatalf("unexpected assignment: %+v", assignments[0])
	}

	day := now.Format("2006-01-02")
	if err := s.IncrementSponsorImpression(ctx, day, sp.ID, c1.ID, now); err != nil {
		t.Fatalf("increment: %v", err)
	}
	if err := s.IncrementSponsorImpression(ctx, day, sp.ID, c1.ID, now); err != nil {
		t.Fatalf("increment 2: %v", err)
	}
	impressions, err := s.ListSponsorImpressions(ctx, day, 10)
	if err != nil || len(impressions) != 1 || impressions[0].Impressions != 2 {
		t.Fatalf("impressions: %+v err=%v", impressions, err)
	}

	stats, err := s.SponsorAggregate(ctx, day)
	if err != nil {
		t.Fatalf("aggregate: %v", err)
	}
	if stats.Today != 2 || stats.AllTime != 2 || stats.ActiveAssignments != 2 || stats.EnabledSponsors != 1 {
		t.Fatalf("unexpected stats: %+v", stats)
	}

	if err := s.ReplaceSponsorAssignments(ctx, nil); err != nil {
		t.Fatalf("clear assignments: %v", err)
	}
	assignments, _ = s.ListActiveSponsorAssignments(ctx)
	if len(assignments) != 0 {
		t.Fatalf("expected no assignments, got %d", len(assignments))
	}
}

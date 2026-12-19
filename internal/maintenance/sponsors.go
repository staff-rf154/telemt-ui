package maintenance

import (
	"context"
	"math/rand"
	"time"

	"github.com/staff-rf154/telemt-ui/internal/store"
)

// RotationResult describes the outcome of a sponsor rotation.
type RotationResult struct {
	Rotated       bool      `json:"rotated"`
	Assignments   int       `json:"assignments"`
	Applied       int       `json:"applied"`
	Warnings      []string  `json:"warnings,omitempty"`
	Errors        []string  `json:"errors,omitempty"`
	LastRotatedAt time.Time `json:"last_rotated_at"`
}

// ApplySponsor assigns one sponsor ad_tag to every client immediately. It is
// used when a sponsor is added or enabled from the web UI, so clients see the
// new channel without waiting for the scheduled rotation.
func (r *Runner) ApplySponsor(ctx context.Context, sp store.Sponsor) (RotationResult, error) {
	cfg, err := r.store.GetSponsorSettings(ctx)
	if err != nil {
		return RotationResult{}, err
	}
	clients, _, err := r.store.ListClients(ctx, store.ClientFilter{Limit: 10000})
	if err != nil {
		return RotationResult{}, err
	}
	now := time.Now().UTC()
	out := RotationResult{Rotated: true, LastRotatedAt: now}
	if len(clients) == 0 {
		out.Warnings = append(out.Warnings, "нет клиентов — назначения очищены")
		if err := r.store.ReplaceSponsorAssignments(ctx, nil); err != nil {
			return RotationResult{}, err
		}
		if err := r.store.SetSponsorLastRotated(ctx, now); err != nil {
			return RotationResult{}, err
		}
		return out, nil
	}

	until := now.Add(time.Duration(cfg.IntervalSecs) * time.Second)
	if cfg.IntervalSecs <= 0 {
		until = now.Add(24 * time.Hour)
	}
	telemtReady := r.telemt != nil && r.telemt.BaseURL() != "" && r.telemt.Token() != ""
	assignments := make([]store.SponsorAssignment, 0, len(clients))
	applied := 0
	for _, c := range clients {
		a := store.SponsorAssignment{
			ClientID:    c.ID,
			Username:    c.Username,
			SponsorID:   sp.ID,
			SponsorName: sp.Name,
			ADTag:       sp.ADTag,
			AssignedAt:  now,
			UntilAt:     &until,
			Active:      true,
		}
		if telemtReady {
			if _, err := r.telemt.PatchUser(ctx, c.Username, map[string]any{"user_ad_tag": sp.ADTag}); err != nil {
				out.Errors = append(out.Errors, c.Username+": "+err.Error())
				continue
			}
			applied++
		}
		assignments = append(assignments, a)
	}
	if !telemtReady {
		out.Warnings = append(out.Warnings, "telemt не настроен — назначения сохранены без применения")
	}

	if err := r.store.ReplaceSponsorAssignments(ctx, assignments); err != nil {
		return RotationResult{}, err
	}
	if err := r.store.SetSponsorLastRotated(ctx, now); err != nil {
		return RotationResult{}, err
	}
	out.Assignments = len(assignments)
	out.Applied = applied
	r.log.Printf("maintenance: sponsor %s applied: %d assignments, %d applied, %d errors",
		sp.Name, out.Assignments, out.Applied, len(out.Errors))
	return out, nil
}

// RotateSponsors assigns enabled sponsor ad_tags across clients. When force is
// false it only runs if the feature is enabled and the interval has elapsed.
// Assignments are balanced: clients and sponsors are shuffled, then assigned
// round-robin.
func (r *Runner) RotateSponsors(ctx context.Context, force bool) (RotationResult, error) {
	cfg, err := r.store.GetSponsorSettings(ctx)
	if err != nil {
		return RotationResult{}, err
	}
	now := time.Now().UTC()
	if !force {
		if !cfg.Enabled {
			return RotationResult{Rotated: false}, nil
		}
		interval := time.Duration(cfg.IntervalSecs) * time.Second
		if interval <= 0 {
			interval = 24 * time.Hour
		}
		if cfg.LastRotatedAt != nil && now.Sub(*cfg.LastRotatedAt) < interval {
			return RotationResult{Rotated: false, LastRotatedAt: *cfg.LastRotatedAt}, nil
		}
	}

	sponsors, err := r.store.ListSponsors(ctx)
	if err != nil {
		return RotationResult{}, err
	}
	enabled := make([]store.Sponsor, 0, len(sponsors))
	for _, sp := range sponsors {
		if sp.Enabled {
			enabled = append(enabled, sp)
		}
	}
	clients, _, err := r.store.ListClients(ctx, store.ClientFilter{Limit: 10000})
	if err != nil {
		return RotationResult{}, err
	}

	out := RotationResult{Rotated: true, LastRotatedAt: now}
	if len(enabled) == 0 || len(clients) == 0 {
		if len(enabled) == 0 {
			out.Warnings = append(out.Warnings, "нет включённых спонсоров — назначения очищены")
		} else {
			out.Warnings = append(out.Warnings, "нет клиентов — назначения очищены")
		}
		if err := r.store.ReplaceSponsorAssignments(ctx, nil); err != nil {
			return RotationResult{}, err
		}
		if err := r.store.SetSponsorLastRotated(ctx, now); err != nil {
			return RotationResult{}, err
		}
		return out, nil
	}

	rnd := rand.New(rand.NewSource(now.UnixNano()))
	rnd.Shuffle(len(enabled), func(i, j int) { enabled[i], enabled[j] = enabled[j], enabled[i] })
	rnd.Shuffle(len(clients), func(i, j int) { clients[i], clients[j] = clients[j], clients[i] })

	until := now.Add(time.Duration(cfg.IntervalSecs) * time.Second)
	if cfg.IntervalSecs <= 0 {
		until = now.Add(24 * time.Hour)
	}
	assignments := make([]store.SponsorAssignment, 0, len(clients))
	applied := 0
	telemtReady := r.telemt != nil && r.telemt.BaseURL() != "" && r.telemt.Token() != ""
	for i, c := range clients {
		sp := enabled[i%len(enabled)]
		a := store.SponsorAssignment{
			ClientID:    c.ID,
			Username:    c.Username,
			SponsorID:   sp.ID,
			SponsorName: sp.Name,
			ADTag:       sp.ADTag,
			AssignedAt:  now,
			UntilAt:     &until,
			Active:      true,
		}
		if telemtReady {
			if _, err := r.telemt.PatchUser(ctx, c.Username, map[string]any{"user_ad_tag": sp.ADTag}); err != nil {
				out.Errors = append(out.Errors, c.Username+": "+err.Error())
				continue
			}
			applied++
		}
		assignments = append(assignments, a)
	}
	if !telemtReady {
		out.Warnings = append(out.Warnings, "telemt не настроен — назначения сохранены без применения")
	}

	if err := r.store.ReplaceSponsorAssignments(ctx, assignments); err != nil {
		return RotationResult{}, err
	}
	if err := r.store.SetSponsorLastRotated(ctx, now); err != nil {
		return RotationResult{}, err
	}
	out.Assignments = len(assignments)
	out.Applied = applied
	r.log.Printf("maintenance: sponsor rotation: %d assignments, %d applied, %d errors",
		out.Assignments, out.Applied, len(out.Errors))
	return out, nil
}

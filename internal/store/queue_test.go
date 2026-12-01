package store

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"
)

func noop(context.Context, *sql.Tx) error { return nil }

func TestHighQueueFull(t *testing.T) {
	s := openTest(t, Options{HighQueueCap: 1})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	block := make(chan struct{})
	started := make(chan struct{})
	blocking, err := s.submit(ctx, prioHigh, func(ctx context.Context, tx *sql.Tx) error {
		close(started)
		<-block
		return nil
	})
	if err != nil {
		t.Fatalf("submit blocking: %v", err)
	}
	<-started

	queued, err := s.submit(ctx, prioHigh, noop)
	if err != nil {
		t.Fatalf("submit queued: %v", err)
	}
	if _, err := s.submit(ctx, prioHigh, noop); !errors.Is(err, ErrQueueFull) {
		t.Fatalf("expected ErrQueueFull, got %v", err)
	}

	close(block)
	if err := <-blocking.done; err != nil {
		t.Fatalf("blocking op: %v", err)
	}
	if err := <-queued.done; err != nil {
		t.Fatalf("queued op: %v", err)
	}
}

func TestLowQueueDropped(t *testing.T) {
	s := openTest(t, Options{LowQueueCap: 1})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	block := make(chan struct{})
	started := make(chan struct{})
	blocking, err := s.submit(ctx, prioHigh, func(ctx context.Context, tx *sql.Tx) error {
		close(started)
		<-block
		return nil
	})
	if err != nil {
		t.Fatalf("submit blocking: %v", err)
	}
	<-started

	queued, err := s.submit(ctx, prioLow, noop)
	if err != nil {
		t.Fatalf("submit queued: %v", err)
	}
	if _, err := s.submit(ctx, prioLow, noop); !errors.Is(err, ErrDropped) {
		t.Fatalf("expected ErrDropped, got %v", err)
	}
	if got := testutil.ToFloat64(s.metrics.Dropped.WithLabelValues("low")); got != 1 {
		t.Fatalf("expected dropped counter 1, got %v", got)
	}

	close(block)
	if err := <-blocking.done; err != nil {
		t.Fatalf("blocking op: %v", err)
	}
	if err := <-queued.done; err != nil {
		t.Fatalf("queued op: %v", err)
	}
}

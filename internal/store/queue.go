package store

import (
	"context"
	"database/sql"
	"strings"
	"time"
)

type priority int

const (
	prioHigh priority = iota
	prioLow
)

type writeOp struct {
	ctx      context.Context
	fn       func(context.Context, *sql.Tx) error
	enqueued time.Time
	prio     priority
	done     chan error
}

func (s *Store) enqueue(ctx context.Context, p priority, fn func(context.Context, *sql.Tx) error) error {
	if ctx == nil {
		ctx = context.Background()
	}
	op, err := s.submit(ctx, p, fn)
	if err != nil {
		return err
	}
	select {
	case err := <-op.done:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *Store) submit(ctx context.Context, p priority, fn func(context.Context, *sql.Tx) error) (*writeOp, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	op := &writeOp{
		ctx:      ctx,
		fn:       fn,
		enqueued: time.Now(),
		prio:     p,
		done:     make(chan error, 1),
	}

	s.mu.RLock()
	if s.closed {
		s.mu.RUnlock()
		return nil, ErrClosed
	}
	ch := s.lowCh
	if p == prioHigh {
		ch = s.highCh
	}
	select {
	case ch <- op:
		s.mu.RUnlock()
		s.updateQueueLen()
		return op, nil
	default:
		s.mu.RUnlock()
		if p == prioHigh {
			return nil, ErrQueueFull
		}
		s.metrics.Dropped.WithLabelValues("low").Inc()
		s.opts.Logf("store: dropped low-priority write (queue full)")
		return nil, ErrDropped
	}
}

func (s *Store) updateQueueLen() {
	s.metrics.QueueLen.Set(float64(len(s.highCh) + len(s.lowCh)))
}

func (s *Store) worker() {
	defer s.wg.Done()
	for {
		select {
		case op := <-s.highCh:
			s.runOne(op)
			continue
		default:
		}

		select {
		case op := <-s.highCh:
			s.runOne(op)
		case op := <-s.lowCh:
			s.runBatch(op)
		case <-s.stopCh:
			s.drain()
			return
		}
	}
}

func (s *Store) drain() {
	for {
		select {
		case op := <-s.highCh:
			s.runOne(op)
			continue
		default:
		}
		select {
		case op := <-s.lowCh:
			s.runBatch(op)
			continue
		default:
			return
		}
	}
}

func (s *Store) runBatch(first *writeOp) {
	s.updateQueueLen()
	ops := make([]*writeOp, 0, s.opts.BatchSize)
	ops = append(ops, first)

	timer := time.NewTimer(s.opts.BatchWait)
	defer timer.Stop()

loop:
	for len(ops) < s.opts.BatchSize {
		select {
		case op := <-s.lowCh:
			ops = append(ops, op)
		case <-timer.C:
			break loop
		case <-s.stopCh:
			break loop
		}
	}
	s.execBatch(ops)
}

func (s *Store) runOne(op *writeOp) {
	s.updateQueueLen()
	s.metrics.WriteWait.Observe(time.Since(op.enqueued).Seconds())

	tx, err := s.writer.BeginTx(op.ctx, nil)
	if err == nil {
		err = op.fn(op.ctx, tx)
		if err == nil {
			err = tx.Commit()
		} else {
			_ = tx.Rollback()
		}
	}
	if err != nil {
		s.recordError(err)
	}
	op.done <- err
}

func (s *Store) execBatch(ops []*writeOp) {
	tx, err := s.writer.BeginTx(context.Background(), nil)
	if err != nil {
		s.failOps(ops, err)
		return
	}
	for _, op := range ops {
		s.metrics.WriteWait.Observe(time.Since(op.enqueued).Seconds())
		if err := op.fn(op.ctx, tx); err != nil {
			_ = tx.Rollback()
			s.failOps(ops, err)
			return
		}
	}
	if err := tx.Commit(); err != nil {
		s.failOps(ops, err)
		return
	}
	for _, op := range ops {
		op.done <- nil
	}
	s.updateQueueLen()
}

func (s *Store) failOps(ops []*writeOp, err error) {
	s.recordError(err)
	for _, op := range ops {
		op.done <- err
	}
}

func (s *Store) recordError(err error) {
	s.metrics.WriteErrors.Inc()
	if isBusy(err) {
		s.metrics.Busy.Inc()
	}
	s.opts.Logf("store: write error: %v", err)
}

func isBusy(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "database is locked") ||
		strings.Contains(msg, "sqlite_busy") ||
		strings.Contains(msg, "database table is locked")
}

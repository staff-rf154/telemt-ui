// Package webhook delivers signed event notifications with retries.
package webhook

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/staff-rf154/telemt-ui/internal/metrics"
	"github.com/staff-rf154/telemt-ui/internal/secretbox"
	"github.com/staff-rf154/telemt-ui/internal/store"
)

// Dispatcher queues and delivers webhook events.
type Dispatcher struct {
	store   *store.Store
	box     *secretbox.Box
	metrics *metrics.Metrics
	log     *log.Logger
	client  *http.Client
}

// New creates a dispatcher.
func New(st *store.Store, box *secretbox.Box, m *metrics.Metrics, logger *log.Logger) *Dispatcher {
	return &Dispatcher{
		store:   st,
		box:     box,
		metrics: m,
		log:     logger,
		client:  &http.Client{Timeout: 10 * time.Second},
	}
}

// Notify enqueues an event for every subscribed endpoint.
func (d *Dispatcher) Notify(ctx context.Context, event string, data any) {
	endpoints, err := d.store.ListWebhookEndpoints(ctx)
	if err != nil {
		d.log.Printf("webhook: list endpoints: %v", err)
		return
	}
	payload, err := json.Marshal(map[string]any{
		"event": event,
		"ts":    time.Now().UTC().Format(time.RFC3339),
		"data":  data,
	})
	if err != nil {
		d.log.Printf("webhook: marshal: %v", err)
		return
	}
	now := time.Now().UTC()
	for _, ep := range endpoints {
		if !ep.Enabled || !subscribed(ep.Events, event) {
			continue
		}
		if _, err := d.store.EnqueueWebhook(ctx, ep.URL, string(payload), now); err != nil {
			d.log.Printf("webhook: enqueue %s: %v", ep.URL, err)
		}
	}
}

func subscribed(events []string, event string) bool {
	if len(events) == 0 {
		return true
	}
	for _, e := range events {
		if e == "*" || e == event {
			return true
		}
	}
	return false
}

// Start runs the delivery loop until ctx is cancelled.
func (d *Dispatcher) Start(ctx context.Context) {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			d.deliverDue(ctx)
		}
	}
}

func (d *Dispatcher) deliverDue(ctx context.Context) {
	items, err := d.store.ListPendingWebhooks(ctx, time.Now().UTC(), 50)
	if err != nil {
		d.log.Printf("webhook: list queue: %v", err)
		return
	}
	for _, item := range items {
		d.deliver(ctx, item)
	}
}

func (d *Dispatcher) deliver(ctx context.Context, item store.WebhookQueueItem) {
	start := time.Now()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, item.URL, bytes.NewReader([]byte(item.Payload)))
	if err != nil {
		d.finish(ctx, item, 0, err, start)
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "telemt-ui/webhook")
	if secret := d.endpointSecret(ctx, item.URL); secret != "" {
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write([]byte(item.Payload))
		signature := "sha256=" + hex.EncodeToString(mac.Sum(nil))
		req.Header.Set("X-Telemt-Ui-Signature", signature)
		req.Header.Set("X-Tgadmin-Signature", signature)
	}
	resp, err := d.client.Do(req)
	if err != nil {
		d.finish(ctx, item, 0, err, start)
		return
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		d.finish(ctx, item, resp.StatusCode, fmt.Errorf("HTTP %d", resp.StatusCode), start)
		return
	}
	d.finish(ctx, item, resp.StatusCode, nil, start)
}

func (d *Dispatcher) endpointSecret(ctx context.Context, url string) string {
	endpoints, err := d.store.ListWebhookEndpoints(ctx)
	if err != nil {
		return ""
	}
	for _, ep := range endpoints {
		if ep.URL != url || len(ep.SecretEnc) == 0 || d.box == nil {
			continue
		}
		secret, err := d.box.DecryptString(ep.SecretEnc)
		if err != nil {
			d.log.Printf("webhook: decrypt secret: %v", err)
			return ""
		}
		return secret
	}
	return ""
}

func (d *Dispatcher) finish(ctx context.Context, item store.WebhookQueueItem, httpStatus int, deliveryErr error, start time.Time) {
	duration := time.Since(start).Milliseconds()
	status := "sent"
	errText := ""
	if deliveryErr != nil {
		status = "pending"
		errText = deliveryErr.Error()
		attempts := item.Attempts + 1
		if attempts >= 5 {
			status = "failed"
		} else {
			delay := time.Duration(1<<uint(attempts)) * 30 * time.Second
			if delay > time.Hour {
				delay = time.Hour
			}
			_ = d.store.MarkWebhookAttempt(ctx, item.ID, status, errText, time.Now().UTC().Add(delay))
			d.metrics.WebhookErrors.Inc()
			_ = d.store.AppendWebhookLog(ctx, store.WebhookLog{
				URL: item.URL, Status: "error", HTTPStatus: httpStatus, Error: errText, DurationMS: duration,
			})
			return
		}
	}
	if status == "failed" {
		_ = d.store.MarkWebhookAttempt(ctx, item.ID, status, errText, time.Time{})
		d.metrics.WebhookErrors.Inc()
	} else {
		_ = d.store.MarkWebhookAttempt(ctx, item.ID, status, "", time.Time{})
		d.metrics.WebhookSent.Inc()
	}
	logStatus := status
	if logStatus == "sent" {
		logStatus = "ok"
	}
	_ = d.store.AppendWebhookLog(ctx, store.WebhookLog{
		URL: item.URL, Status: logStatus, HTTPStatus: httpStatus, Error: errText, DurationMS: duration,
	})
}

// Test sends a test payload immediately to one endpoint.
func (d *Dispatcher) Test(ctx context.Context, ep store.WebhookEndpoint) error {
	payload, _ := json.Marshal(map[string]any{
		"event": "test",
		"ts":    time.Now().UTC().Format(time.RFC3339),
		"data":  map[string]string{"message": "Проверка вебхука telemt-ui"},
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ep.URL, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "telemt-ui/webhook")
	if len(ep.SecretEnc) > 0 && d.box != nil {
		if secret, err := d.box.DecryptString(ep.SecretEnc); err == nil && secret != "" {
			mac := hmac.New(sha256.New, []byte(secret))
			mac.Write(payload)
			signature := "sha256=" + hex.EncodeToString(mac.Sum(nil))
			req.Header.Set("X-Telemt-Ui-Signature", signature)
			req.Header.Set("X-Tgadmin-Signature", signature)
		}
	}
	resp, err := d.client.Do(req)
	if err != nil {
		return fmt.Errorf("не удалось отправить: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("получатель ответил HTTP %d", resp.StatusCode)
	}
	return nil
}

// ValidateURL checks a webhook URL.
func ValidateURL(raw string) error {
	raw = strings.TrimSpace(raw)
	if !strings.HasPrefix(raw, "http://") && !strings.HasPrefix(raw, "https://") {
		return fmt.Errorf("URL должен начинаться с http:// или https://")
	}
	return nil
}

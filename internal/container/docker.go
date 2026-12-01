// Package container controls the telemt container through the Docker Engine API.
package container

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// ErrManualRestart means Docker control is disabled; the operator must restart.
var ErrManualRestart = errors.New("управление контейнером отключено: перезапустите telemt вручную")

// State is a subset of Docker container state.
type State struct {
	Status     string `json:"Status"`
	Running    bool   `json:"Running"`
	Restarting bool   `json:"Restarting"`
	StartedAt  string `json:"StartedAt"`
	Health     string `json:"-"`
}

// Client talks to the Docker Engine API over a unix socket.
type Client struct {
	socket string
	name   string
	hc     *http.Client
}

// New creates a client. An empty socket or name disables control.
func New(socket, name string) *Client {
	c := &Client{socket: socket, name: name}
	if socket == "" || name == "" {
		return c
	}
	transport := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", socket)
		},
	}
	c.hc = &http.Client{Transport: transport, Timeout: 30 * time.Second}
	return c
}

// Enabled reports whether Docker control is configured.
func (c *Client) Enabled() bool { return c != nil && c.hc != nil }

// Restart restarts the container.
func (c *Client) Restart(ctx context.Context) error {
	if !c.Enabled() {
		return ErrManualRestart
	}
	u := "http://docker/containers/" + url.PathEscape(c.name) + "/restart?t=10"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, nil)
	if err != nil {
		return err
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return fmt.Errorf("Docker API: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	switch resp.StatusCode {
	case http.StatusNoContent, http.StatusOK:
		return nil
	case http.StatusNotFound:
		return fmt.Errorf("контейнер %q не найден", c.name)
	case http.StatusForbidden, http.StatusUnauthorized:
		return errors.New("Docker API отклонил запрос: проверьте доступ к docker.sock")
	default:
		return fmt.Errorf("Docker API: HTTP %d", resp.StatusCode)
	}
}

// State returns the container state.
func (c *Client) State(ctx context.Context) (State, error) {
	if !c.Enabled() {
		return State{}, ErrManualRestart
	}
	u := "http://docker/containers/" + url.PathEscape(c.name) + "/json"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return State{}, err
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return State{}, fmt.Errorf("Docker API: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusNotFound {
		return State{}, fmt.Errorf("контейнер %q не найден", c.name)
	}
	if resp.StatusCode != http.StatusOK {
		return State{}, fmt.Errorf("Docker API: HTTP %d", resp.StatusCode)
	}
	var raw struct {
		State struct {
			Status     string `json:"Status"`
			Running    bool   `json:"Running"`
			Restarting bool   `json:"Restarting"`
			StartedAt  string `json:"StartedAt"`
			Health     *struct {
				Status string `json:"Status"`
			} `json:"Health"`
		} `json:"State"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return State{}, err
	}
	st := State{
		Status:     raw.State.Status,
		Running:    raw.State.Running,
		Restarting: raw.State.Restarting,
		StartedAt:  raw.State.StartedAt,
	}
	if raw.State.Health != nil {
		st.Health = raw.State.Health.Status
	}
	return st, nil
}

// WaitRunning polls until the container is running (or timeout).
func (c *Client) WaitRunning(ctx context.Context, timeout time.Duration) (State, error) {
	deadline := time.Now().Add(timeout)
	var last State
	var lastErr error
	for {
		st, err := c.State(ctx)
		if err == nil {
			last = st
			if st.Running && !st.Restarting {
				return st, nil
			}
		} else {
			lastErr = err
		}
		if time.Now().After(deadline) {
			if lastErr != nil {
				return last, lastErr
			}
			return last, errors.New("таймаут ожидания запуска контейнера telemt")
		}
		select {
		case <-ctx.Done():
			return last, ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
}

// NormalizeSocket expands common Docker socket defaults.
func NormalizeSocket(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "/var/run/docker.sock"
	}
	return s
}

// Package metrics exposes application Prometheus metrics.
package metrics

import (
	"net/http"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Metrics is the application metric set.
type Metrics struct {
	Registry *prometheus.Registry

	HTTPRequests *prometheus.CounterVec
	HTTPDuration *prometheus.HistogramVec

	TelemtUp          prometheus.Gauge
	TelemtConnections prometheus.Gauge
	TelemtUsers       prometheus.Gauge

	CollectorLastSuccess prometheus.Gauge
	CollectorErrors      prometheus.Counter
	GeoIPBuild           prometheus.Gauge

	WebhookSent   prometheus.Counter
	WebhookErrors prometheus.Counter
}

// New creates and registers the metric set.
func New() *Metrics {
	m := &Metrics{
		Registry: prometheus.NewRegistry(),
		HTTPRequests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "telemt_ui_http_requests_total",
			Help: "HTTP requests by method, route and status.",
		}, []string{"method", "route", "status"}),
		HTTPDuration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "telemt_ui_http_request_duration_seconds",
			Help:    "HTTP request latency.",
			Buckets: []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5},
		}, []string{"method", "route"}),
		TelemtUp: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "telemt_ui_telemt_up",
			Help: "1 if the telemt Control API is reachable.",
		}),
		TelemtConnections: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "telemt_ui_telemt_connections_total",
			Help: "Connections reported by telemt.",
		}),
		TelemtUsers: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "telemt_ui_telemt_users",
			Help: "Configured telemt users.",
		}),
		CollectorLastSuccess: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "telemt_ui_collector_last_success_timestamp_seconds",
			Help: "Unix timestamp of the last successful collection.",
		}),
		CollectorErrors: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "telemt_ui_collector_errors_total",
			Help: "Total collection errors.",
		}),
		GeoIPBuild: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "telemt_ui_geoip_build_timestamp_seconds",
			Help: "Unix timestamp when GeoIP databases were loaded.",
		}),
		WebhookSent: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "telemt_ui_webhook_sent_total",
			Help: "Successfully delivered webhooks.",
		}),
		WebhookErrors: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "telemt_ui_webhook_errors_total",
			Help: "Failed webhook deliveries.",
		}),
	}
	m.Registry.MustRegister(
		m.HTTPRequests, m.HTTPDuration,
		m.TelemtUp, m.TelemtConnections, m.TelemtUsers,
		m.CollectorLastSuccess, m.CollectorErrors, m.GeoIPBuild,
		m.WebhookSent, m.WebhookErrors,
	)
	return m
}

// Handler serves all provided gatherers (store + application).
func (m *Metrics) Handler(gatherers ...prometheus.Gatherer) http.Handler {
	all := append([]prometheus.Gatherer{m.Registry}, gatherers...)
	return promhttp.HandlerFor(prometheus.Gatherers(all), promhttp.HandlerOpts{})
}

package store

import (
	"net/http"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Metrics exposes database write-queue and error metrics.
type Metrics struct {
	QueueLen    prometheus.Gauge
	WriteWait   prometheus.Histogram
	WriteErrors prometheus.Counter
	Busy        prometheus.Counter
	Dropped     *prometheus.CounterVec

	registry *prometheus.Registry
}

func newMetrics() *Metrics {
	m := &Metrics{
		QueueLen: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "telemt_ui_db_write_queue_len",
			Help: "Current number of pending database writes.",
		}),
		WriteWait: prometheus.NewHistogram(prometheus.HistogramOpts{
			Name:    "telemt_ui_db_write_wait_seconds",
			Help:    "Time a write spent waiting in the queue before execution.",
			Buckets: []float64{0.0001, 0.0005, 0.001, 0.005, 0.01, 0.05, 0.1, 0.5, 1, 5},
		}),
		WriteErrors: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "telemt_ui_db_write_errors_total",
			Help: "Total number of failed database writes.",
		}),
		Busy: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "telemt_ui_db_busy_total",
			Help: "Total number of SQLITE_BUSY/locked database errors.",
		}),
		Dropped: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "telemt_ui_db_dropped_total",
			Help: "Total number of dropped writes by priority.",
		}, []string{"priority"}),
	}
	m.registry = prometheus.NewRegistry()
	m.registry.MustRegister(m.QueueLen, m.WriteWait, m.WriteErrors, m.Busy, m.Dropped)
	m.Dropped.WithLabelValues("low").Add(0)
	return m
}

func (m *Metrics) handler() http.Handler {
	return promhttp.HandlerFor(m.registry, promhttp.HandlerOpts{})
}

// Gatherer exposes the store metrics for a combined registry.
func (s *Store) Gatherer() prometheus.Gatherer {
	return s.metrics.registry
}

// Package metrics exposes Prometheus metrics on /metrics.
package metrics

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Metrics holds pigeonbox's collectors in a dedicated registry.
type Metrics struct {
	reg    *prometheus.Registry
	pruned *prometheus.CounterVec
}

// SizeFunc reports the database size in bytes.
type SizeFunc func(ctx context.Context) (int64, error)

// New registers the collectors. dbSize is read at scrape time.
func New(dbSize SizeFunc, log *slog.Logger) *Metrics {
	m := &Metrics{
		reg: prometheus.NewRegistry(),
		pruned: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "pigeonbox_messages_pruned_total",
			Help: "Messages removed by retention, by reason (expired: older than the inbox TTL; evicted: over its max count).",
		}, []string{"reason"}),
	}
	// Expose both series from the start, at 0.
	m.pruned.WithLabelValues("expired")
	m.pruned.WithLabelValues("evicted")
	m.reg.MustRegister(
		m.pruned,
		prometheus.NewGaugeFunc(prometheus.GaugeOpts{
			Name: "pigeonbox_database_size_bytes",
			Help: "Size of the SQLite database and its WAL on disk.",
		}, func() float64 {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			n, err := dbSize(ctx)
			if err != nil {
				log.Warn("metrics: database size", "err", err)
				return 0
			}
			return float64(n)
		}),
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
	)
	return m
}

// Pruned counts messages removed by retention (retention.Service.OnPruned).
func (m *Metrics) Pruned(reason string, n int) { m.pruned.WithLabelValues(reason).Add(float64(n)) }

// Handler serves the Prometheus text format.
func (m *Metrics) Handler() http.Handler {
	return promhttp.HandlerFor(m.reg, promhttp.HandlerOpts{})
}

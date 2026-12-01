// Package metrics exposes Prometheus metrics on /metrics.
package metrics

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Metrics holds pigeonbox's collectors in a dedicated registry.
type Metrics struct {
	reg    *prometheus.Registry
	pruned *prometheus.CounterVec

	smtpSessions      prometheus.Counter
	smtpActive        prometheus.Gauge
	smtpAuthFailures  prometheus.Counter
	smtpReceived      prometheus.Counter
	smtpReceivedBytes prometheus.Counter
	smtpRejected      *prometheus.CounterVec
	httpRequests      *prometheus.CounterVec
	httpDuration      *prometheus.HistogramVec
	sseClients        prometheus.Gauge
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
	m.smtpSessions = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "pigeonbox_smtp_sessions_total", Help: "SMTP connections accepted.",
	})
	m.smtpActive = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "pigeonbox_smtp_sessions_active", Help: "SMTP connections currently open.",
	})
	m.smtpAuthFailures = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "pigeonbox_smtp_auth_failures_total", Help: "SMTP AUTH attempts with a wrong username or password.",
	})
	m.smtpReceived = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "pigeonbox_smtp_messages_received_total", Help: "Messages caught and stored.",
	})
	m.smtpReceivedBytes = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "pigeonbox_smtp_received_bytes_total", Help: "Raw size of the messages caught.",
	})
	m.smtpRejected = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "pigeonbox_smtp_messages_rejected_total",
		Help: "Messages refused, by reason (too_large, auth_required, storage).",
	}, []string{"reason"})
	m.httpRequests = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "pigeonbox_http_requests_total",
		Help: "HTTP requests by route pattern, method and status code.",
	}, []string{"route", "method", "code"})
	m.httpDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "pigeonbox_http_request_duration_seconds",
		Help:    "HTTP request duration by route pattern (live event streams excluded).",
		Buckets: []float64{.005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5},
	}, []string{"route", "method"})
	m.sseClients = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "pigeonbox_sse_clients", Help: "Open live-update (SSE) connections.",
	})

	// Expose labelled series from the start, at 0.
	m.pruned.WithLabelValues("expired")
	m.pruned.WithLabelValues("evicted")
	for _, r := range []string{"too_large", "auth_required", "storage"} {
		m.smtpRejected.WithLabelValues(r)
	}
	m.reg.MustRegister(
		m.pruned,
		m.smtpSessions, m.smtpActive, m.smtpAuthFailures, m.smtpReceived, m.smtpReceivedBytes, m.smtpRejected,
		m.httpRequests, m.httpDuration, m.sseClients,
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

// SMTP observer (smtp.Observer).

// SessionOpened counts a new SMTP connection.
func (m *Metrics) SessionOpened() { m.smtpSessions.Inc(); m.smtpActive.Inc() }

// SessionClosed counts a closed SMTP connection.
func (m *Metrics) SessionClosed() { m.smtpActive.Dec() }

// AuthFailed counts a failed SMTP AUTH.
func (m *Metrics) AuthFailed() { m.smtpAuthFailures.Inc() }

// Received counts a stored message.
func (m *Metrics) Received(size int) { m.smtpReceived.Inc(); m.smtpReceivedBytes.Add(float64(size)) }

// Rejected counts a refused message.
func (m *Metrics) Rejected(reason string) { m.smtpRejected.WithLabelValues(reason).Inc() }

// Middleware records HTTP metrics. It wraps the ServeMux, which sets
// r.Pattern to the matched route, so labels stay bounded (no raw paths).
func (m *Metrics) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, code: http.StatusOK}
		sse := r.Method == http.MethodGet && r.URL.Path == "/api/v1/events"
		if sse {
			m.sseClients.Inc()
			defer m.sseClients.Dec()
		}
		next.ServeHTTP(sw, r)
		route := r.Pattern
		if route == "" {
			route = "unmatched"
		}
		m.httpRequests.WithLabelValues(route, r.Method, strconv.Itoa(sw.code)).Inc()
		if !sse {
			m.httpDuration.WithLabelValues(route, r.Method).Observe(time.Since(start).Seconds())
		}
	})
}

type statusWriter struct {
	http.ResponseWriter
	code        int
	wroteHeader bool
}

func (w *statusWriter) WriteHeader(code int) {
	if !w.wroteHeader {
		w.code, w.wroteHeader = code, true
	}
	w.ResponseWriter.WriteHeader(code)
}

// Unwrap lets http.ResponseController reach Flush and deadlines (SSE).
func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// Flush forwards to the wrapped writer when it supports flushing.
func (w *statusWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

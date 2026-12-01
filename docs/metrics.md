# Metrics

pigeonbox serves Prometheus metrics at `GET /metrics` on the HTTP port, without authentication (like most exporters). Keep it off the public internet: block `/metrics` at your ingress, or only scrape it from inside the cluster (the Kubernetes manifests add `prometheus.io/scrape` annotations).

| Metric | Type | Labels | Meaning |
|---|---|---|---|
| `pigeonbox_smtp_sessions_total` | counter | | SMTP connections accepted |
| `pigeonbox_smtp_sessions_active` | gauge | | SMTP connections open now |
| `pigeonbox_smtp_auth_failures_total` | counter | | AUTH with a wrong username or password |
| `pigeonbox_smtp_messages_received_total` | counter | | messages caught and stored |
| `pigeonbox_smtp_received_bytes_total` | counter | | raw size of those messages |
| `pigeonbox_smtp_messages_rejected_total` | counter | `reason`: `too_large`, `auth_required`, `storage` | messages refused (552, 530, 451) |
| `pigeonbox_messages_pruned_total` | counter | `reason`: `expired`, `evicted` | messages removed by retention (older than the TTL, over the max count) |
| `pigeonbox_database_size_bytes` | gauge | | SQLite database + WAL on disk, read at scrape time |
| `pigeonbox_http_requests_total` | counter | `route`, `method`, `code` | HTTP requests; `route` is the matched pattern (e.g. `GET /api/v1/messages/{id}`), `unmatched` otherwise |
| `pigeonbox_http_request_duration_seconds` | histogram | `route`, `method` | request latency; live-update streams are not timed |
| `pigeonbox_sse_clients` | gauge | | open live-update (SSE) connections |
| `go_*`, `process_*` | | | Go runtime and process (memory, CPU, file descriptors) |

## Useful queries

```promql
# Mail caught per minute
rate(pigeonbox_smtp_messages_received_total[5m]) * 60

# Apps sending with wrong credentials
increase(pigeonbox_smtp_auth_failures_total[1h]) > 0

# Messages refused because too large (raise the inbox limit or fix the app)
increase(pigeonbox_smtp_messages_rejected_total{reason="too_large"}[1h])

# Storage errors: alert
increase(pigeonbox_smtp_messages_rejected_total{reason="storage"}[10m]) > 0

# API p95 latency by route
histogram_quantile(0.95, sum by (le, route) (rate(pigeonbox_http_request_duration_seconds_bucket[5m])))

# Database growth (check retention limits)
deriv(pigeonbox_database_size_bytes[1d])
```

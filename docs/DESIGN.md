# pigeonbox — Design (v0)

Self-hosted email sandbox: a fake SMTP server that catches outgoing mail from apps under test and shows it in a web UI, **split by inbox**, with **per-user access to specific inboxes**.

Positioning: [Mailpit](https://github.com/axllent/mailpit) is an excellent single-user mail catcher. pigeonbox targets teams: multiple inboxes, SSO login, per-inbox permissions.

## Principles

- **Self-hosted, one organization per install.** No multi-tenancy.
- **Lightweight by default.** One static binary / one distroless image, SQLite, no external dependencies.
- **Single replica in v0.** See [Scaling](#scaling--single-replica).
- **Replica-ready rule:** no process-local state except through the `EventBus`; background jobs must be idempotent. This keeps a future Postgres/S3 backend a drop-in.

## Decisions

| Area | Decision |
|---|---|
| Language / API | Go, REST API with [Huma](https://huma.rocks), OpenAPI 3.1. Native API — no Mailtrap/Mailpit compatibility in v0 |
| License | MIT |
| Inbox routing | Each inbox has its own SMTP AUTH credentials; the credentials decide where a message lands. Optional default-inbox mode accepts unauthenticated SMTP |
| SMTP server | `emersion/go-smtp`. STARTTLS when a cert is configured (file or auto-generated self-signed). AUTH PLAIN/LOGIN allowed over plaintext by default; `--smtp-require-tls` forbids it. Implicit TLS (465) later |
| SMTP credentials | One generated username/password per inbox, viewable and rotatable by inbox managers, encrypted at rest with `PIGEONBOX_SECRET_KEY` |
| MIME parsing | `jhillyerd/enmime` |
| Storage | SQLite (WAL) via `modernc.org/sqlite` (pure Go, no CGO). Raw `.eml` stored zstd-compressed as BLOB, behind a `BlobStore` interface |
| Login | OIDC only (discovery, Authorization Code + PKCE). No local passwords. Plain OAuth2 providers (e.g. GitHub) via Dex |
| Admins | `PIGEONBOX_ADMIN_EMAILS` creates or promotes those users at every start (never demotes). `pigeonbox user create [--admin] <email>` does the same by hand. Admins manage roles in the UI |
| Dev mode | `PIGEONBOX_AUTH=none`: login disabled, every visitor is admin, loud startup warning |
| Provisioning | Invite-only: only admins create users (email, name, role, optional initial inbox grants); no email is sent. A user is *pending* until first login, which links the OIDC issuer+subject by verified email; later logins match on issuer+subject. Uninvited → 403. Grants can be set before first login |
| Sessions | Server-side in SQLite; opaque cookie `HttpOnly; Secure; SameSite=Lax`; 7-day sliding expiry. Deactivating a user kills sessions |
| Roles | Global: `admin` / `member`. Per inbox: `viewer` (read) / `manager` (delete, settings, credentials, grant access). No groups in v0 |
| API tokens | Personal tokens inheriting the user's access, optionally scoped to inboxes and read-only. `Authorization: Bearer pbx_…`, SHA-256 hashed, shown once, revocable |
| Real-time | In-process pub/sub (`EventBus`) → Huma SSE, filtered by access |
| Frontend | SvelteKit (static adapter) + Tailwind + shadcn-svelte, dark/light. TS client generated with openapi-typescript. Embedded via `go:embed` |
| HTML rendering | Dedicated endpoint rendered in `<iframe sandbox>` (no `allow-same-origin`, no scripts), strict CSP, remote images blocked with per-message toggle, no image proxy |
| Limits (defaults) | 1000 messages/inbox (oldest evicted), TTL 7 days, max message 25 MB (SMTP `552`), cleanup every 5 min. Overridable per inbox and globally |
| Search | Substring on subject/from/to + has-attachments filter. FTS5 later |
| Read state | Shared per message (not per user) |
| Message actions | View, download `.eml`, download attachments, delete one / all, mark read/unread |
| Configuration | `PIGEONBOX_*` env vars with matching CLI flags; no config file. Inboxes and users live in the DB |
| Observability | `/healthz`, `/readyz`, Prometheus `/metrics`, `slog` (JSON when not a TTY) |
| Ports | HTTP `:8025` (UI, API, SSE, metrics), SMTP `:1025` |
| Testing | Go integration tests (real SMTP in → REST assertions, access-control matrix) + unit tests. Playwright after v0 |
| CI / release | GitHub Actions (lint, test, UI build). GoReleaser on tag: multi-arch binaries + distroless image on `ghcr.io/bricejulia/pigeonbox` |
| Deployment (v0) | `docker-compose.yml` examples (plain + Dex) and plain k8s manifests (StatefulSet + PVC, ClusterIP for HTTP, LoadBalancer for SMTP). Helm later |

## Repository layout

```
cmd/pigeonbox/          main, subcommands (serve, openapi)
internal/smtp/          SMTP server, AUTH → inbox resolution
internal/store/         Store / BlobStore interfaces + SQLite impl, migrations
internal/api/           Huma operations
internal/auth/          OIDC, sessions, API tokens, authorization
internal/events/        EventBus + SSE
internal/retention/     eviction + TTL cleanup
web/                    SvelteKit app (built into web/build, embedded)
deploy/                 compose files, k8s manifests
docs/
```

The TS client is generated from the spec emitted by `pigeonbox openapi`.

## Scaling — single replica

v0 runs as **one replica**. What ties it to a single process:

| Component | Why | Multi-replica replacement |
|---|---|---|
| SQLite | File on one disk; unsafe on network filesystems; PVC is ReadWriteOnce | Postgres |
| Raw `.eml` BLOBs | Live in SQLite | S3-compatible storage |
| `EventBus` | In-memory Go channels | Postgres `LISTEN/NOTIFY` |
| Retention job | Would run on every replica | Postgres advisory lock |

Consequences:

- A few seconds of downtime on deploy (StatefulSet recreate). Test suites sending mail at that moment may fail.
- Node failure → minutes of downtime while the volume reattaches.
- Disk loss → data loss unless backed up. **Recommended: [Litestream](https://litestream.io) replicating SQLite to S3** (sidecar example in `deploy/kubernetes/litestream`).
- No horizontal scaling; one process handles far more mail than typical test suites send.

## Post-v0

- Postgres + S3 backends, multi-replica
- Auto-forwarding to real addresses (per-inbox allowlist, rate limits — avoid open relay)
- OIDC group → inbox mapping
- Optional self-signup for allowed email domains
- Full-text search (FTS5)
- Helm chart
- Mailpit-compatible API layer
- Implicit TLS SMTP (465)
- Playwright e2e tests

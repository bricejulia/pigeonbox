# Operations

## Run it

| How | Where |
|---|---|
| Binary | [GitHub releases](https://github.com/bricejulia/pigeonbox/releases) (linux/darwin, amd64/arm64) |
| Container | `ghcr.io/bricejulia/pigeonbox:<version>` (multi-arch, distroless, non-root, data in `/data`) |
| Docker Compose | [`deploy/compose`](../deploy/compose): quickstart without login, or with Dex SSO |
| Kubernetes | [`deploy/kubernetes`](../deploy/kubernetes): StatefulSet, optional Litestream backup |

Expose two ports:

- **HTTP** (8025) behind your reverse proxy at `PIGEONBOX_BASE_URL`, with TLS. Live updates use Server-Sent Events: turn response buffering off (nginx `proxy_buffering off;`, ingress-nginx `nginx.ingress.kubernetes.io/proxy-buffering: "off"`) and allow long-lived responses.
- **SMTP** (1025) as plain TCP (a LoadBalancer in Kubernetes, not an HTTP ingress). Reachable by your apps only; set `PIGEONBOX_SMTP_PUBLIC_ADDR` to the address they use.

## Data and backups

Everything is in `PIGEONBOX_DATA_DIR`:

| File | |
|---|---|
| `pigeonbox.db`, `-wal`, `-shm` | SQLite (WAL mode): inboxes, users, access, tokens, messages and their raw source (compressed) |
| `secret.key` | encryption key of the SMTP passwords, only when `PIGEONBOX_SECRET_KEY` is unset |

Back up **the database and the key**. The key goes best in a secret store, set through `PIGEONBOX_SECRET_KEY`.

- **Continuous: [Litestream](https://litestream.io)** replicates the database to S3-compatible storage within about a second. It also restores automatically on an empty volume. See the [Kubernetes overlay](../deploy/kubernetes/README.md#backups-with-litestream) and its restore drill.
- **Snapshot**: `sqlite3 data/pigeonbox.db ".backup pigeonbox-backup.db"` while running (consistent copy), plus the key.

Never copy only `pigeonbox.db` while the server runs without its `-wal` file: recent changes would be missing.

## Upgrades

Database migrations run at start, forward only. Back up before upgrading. A binary refuses to start on a database written by a newer version.

## Scaling: single replica

pigeonbox runs as **one process**. SQLite lives on one disk, and live updates and the retention job run in-process. In practice:

- Deploys and restarts cause a few seconds of downtime: SMTP clients retry, the UI reconnects by itself. Tests that send mail at that very moment may fail.
- If the node fails, expect downtime while the volume reattaches elsewhere.
- **Never run two replicas on the same data.** The Kubernetes StatefulSet is pinned at 1.
- One process handles far more mail than test suites usually send. Use retention limits to keep the database small.

Several replicas would need a Postgres + S3 backend (planned after v0). See [DESIGN.md](DESIGN.md#scaling--single-replica).

## Security checklist

- Run with `PIGEONBOX_AUTH=oidc` and HTTPS. `none` is for local development only.
- Keep `/metrics` internal ([metrics](metrics.md)).
- Restrict who can reach SMTP (firewall, `loadBalancerSourceRanges`). Anyone with an inbox's credentials can fill it. Optionally STARTTLS with `PIGEONBOX_SMTP_REQUIRE_TLS`.
- Use read-only, inbox-scoped API tokens with an expiry for test suites.
- HTML mail is shown in a sandboxed frame with a strict Content-Security-Policy: no scripts, remote images only on request.

## Troubleshooting

| Symptom | Check |
|---|---|
| `auth=oidc needs base-url, …` at start | set the OIDC variables, or `PIGEONBOX_AUTH=none` locally |
| Login page shows *not invited* | invite the email (*Users*), exact address the IdP sends |
| Live updates don't arrive behind a proxy | response buffering is on: turn it off for `/api/v1/events` |
| App gets `535` | wrong SMTP username/password: copy them from the inbox settings (rotated?) |
| App gets `530` | the app doesn't log in and no `PIGEONBOX_SMTP_DEFAULT_INBOX` is set |
| App gets `552` | message over the inbox's or server's size limit |
| SMTP settings show *cannot decrypt the SMTP password* | `PIGEONBOX_SECRET_KEY`/`secret.key` changed: restore it, or rotate each inbox's password |

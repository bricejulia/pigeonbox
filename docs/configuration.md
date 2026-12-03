# Configuration

Every setting is a `PIGEONBOX_*` environment variable with a matching flag of `pigeonbox serve` (flags win over the environment). There is no config file: inboxes, users, access and limits live in the database and are managed in the UI or API.

## Settings

| Environment variable | Flag | Default | Description |
|---|---|---|---|
| `PIGEONBOX_AUTH` | `--auth` | `oidc` | `oidc` (login through your identity provider) or `none` (no login, everyone is admin: **local development only**) |
| `PIGEONBOX_BASE_URL` | `--base-url` | — | Public URL of pigeonbox, e.g. `https://mail.example.com`. Required with `oidc`: builds the redirect URI `<base-url>/api/v1/auth/callback`; `https://` also marks cookies `Secure` |
| `PIGEONBOX_OIDC_ISSUER` | `--oidc-issuer` | — | Issuer URL of the identity provider (discovery at `/.well-known/openid-configuration`). Required with `oidc` |
| `PIGEONBOX_OIDC_CLIENT_ID` | `--oidc-client-id` | — | Client ID registered at the provider. Required with `oidc` |
| `PIGEONBOX_OIDC_CLIENT_SECRET` | *(env only)* | — | Client secret. Environment only, so it never shows in process listings |
| `PIGEONBOX_OIDC_SCOPES` | `--oidc-scopes` | `openid email profile` | Space-separated scopes; must include `openid`. pigeonbox needs the `email` and `email_verified` claims |
| `PIGEONBOX_ADMIN_EMAILS` | `--admin-emails` | — | Comma-separated emails created (or promoted) as admins at every start. Never demotes: removing an email changes nothing |
| `PIGEONBOX_SECRET_KEY` | *(env only)* | generated | Base64 of 32 random bytes (`head -c 32 /dev/urandom \| base64`). Encrypts the inboxes' SMTP passwords. Unset: generated once into `<data-dir>/secret.key`. **Set it explicitly in containers/Kubernetes and back it up**: without it, every inbox's SMTP password must be rotated |
| `PIGEONBOX_DATA_DIR` | `--data-dir` | `data` (`/data` in the image) | Directory of the SQLite database (`pigeonbox.db` + `-wal`/`-shm`) and `secret.key` |
| `PIGEONBOX_HTTP_ADDR` | `--http-addr` | `:8025` | Listen address of the UI, API, live updates and `/metrics` |
| `PIGEONBOX_SMTP_ADDR` | `--smtp-addr` | `:1025` | SMTP listen address |
| `PIGEONBOX_SMTP_PUBLIC_ADDR` | `--smtp-public-addr` | base-url host + smtp-addr port | `host:port` your apps use to reach SMTP, shown in inbox settings and config snippets |
| `PIGEONBOX_SMTP_DEFAULT_INBOX` | `--smtp-default-inbox` | — | Inbox name (created if missing) that receives mail sent **without** SMTP AUTH. Unset: AUTH is required. Wrong credentials are always refused |
| `PIGEONBOX_SMTP_MAX_MESSAGE_BYTES` | `--smtp-max-message-bytes` | `25M` | Hard size cap for SMTP (`K`, `M`, `G` suffixes); advertised in `SIZE`. Inbox limits can only be lower |
| `PIGEONBOX_SMTP_TLS_CERT` / `_KEY` | `--smtp-tls-cert` / `--smtp-tls-key` | — | PEM certificate and key files: SMTP offers STARTTLS |
| `PIGEONBOX_SMTP_TLS_SELF_SIGNED` | `--smtp-tls-self-signed` | `false` | Offer STARTTLS with a self-signed certificate generated at start (fingerprint logged) |
| `PIGEONBOX_SMTP_REQUIRE_TLS` | `--smtp-require-tls` | `false` | Refuse AUTH before STARTTLS (needs a certificate or self-signed) |
| `PIGEONBOX_MCP` | `--mcp` | `true` | Serve the [MCP endpoint](mcp.md) for AI agents at `/mcp` (API tokens only) |
| `PIGEONBOX_RETENTION_INTERVAL` | `--retention-interval` | `5m` | How often expired and excess messages are deleted (minimum `10s`). Also runs at start |
| `PIGEONBOX_LOG_LEVEL` | `--log-level` | `info` | `debug`, `info`, `warn`, `error` |
| `PIGEONBOX_LOG_FORMAT` | `--log-format` | `auto` | `json`, `text`, or `auto` (JSON unless the output is a terminal) |

Inbox limits (max messages, retention, max size) have defaults of **1000 messages, 7 days, 25 MB**. Admins change the defaults under *Settings*; managers override them per inbox.

## Commands

```text
pigeonbox serve [flags]                          run the server (default command)
pigeonbox inbox create [flags] <name>            create an inbox, print its SMTP credentials
pigeonbox user create [--admin] [--name N] <email>   invite a user
pigeonbox healthcheck [flags]                    exit 0 if the local server answers /healthz
pigeonbox openapi                                print the OpenAPI 3.1 spec
pigeonbox version
```

`inbox create` and `user create` work on the data directory directly (same `--data-dir`/`PIGEONBOX_DATA_DIR`), even while the server runs.

## Endpoints

| Path | |
|---|---|
| `/` | web UI |
| `/api/v1/…` | REST API, documented at `/api/docs` (OpenAPI at `/api/openapi.json`) |
| `/api/v1/events` | live updates (Server-Sent Events) |
| `/mcp` | [MCP](mcp.md) endpoint for AI agents (Streamable HTTP, API token required) |
| `/healthz`, `/readyz` | liveness, readiness (database reachable) |
| `/metrics` | Prometheus ([metrics](metrics.md)); keep it internal |

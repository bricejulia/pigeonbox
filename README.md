# pigeonbox

Self-hosted email sandbox for teams. pigeonbox runs a fake SMTP server that catches the emails your apps send during development and testing, and shows them in a web UI — **split into inboxes**, with **SSO login** and **per-user access to specific inboxes**.

![Emails sent over SMTP appear live in the inbox](docs/demo/live.gif)

> **About this project:** pigeonbox is a side project, built for my own needs and as a way to practice AI-assisted ("vibe") coding. It's genuinely open source and works for me, but comes with no support or stability guarantees: issues and PRs are welcome, answers may be slow. See [docs/DESIGN.md](docs/DESIGN.md) for how it's built.

## Why

[Mailpit](https://github.com/axllent/mailpit) is a great single-user mail catcher. pigeonbox is for teams that need:

- multiple inboxes (one per app, environment, or team), each with its own SMTP credentials
- login via your identity provider (OIDC)
- viewer / manager permissions per inbox, so external testers only see what they should
- personal API tokens for CI to read caught mail
- an [MCP endpoint](docs/mcp.md) so AI agents can wait for and read emails (e.g. follow a sign-up link)

It stays lightweight: one static Go binary / one container image, SQLite, no external services.

## Tour

**Read messages** — HTML preview (remote images blocked), plain text, headers, raw source and attachments.

![Opening a message and switching between HTML, text, headers and raw views](docs/demo/message.gif)

**Create an inbox** — each inbox gets its own SMTP credentials, with ready-to-paste config for Laravel, Symfony, Node and more.

![Creating an inbox and copying its SMTP settings](docs/demo/inbox.gif)

**Control access** — invite people (they sign in with SSO), then make them viewer or manager of specific inboxes.

![Inviting a user and giving members access to an inbox](docs/demo/access.gif)

Recorded with `make demo` ([scripts/demo](scripts/demo/record.ts)).

## Roadmap (v0)

- [x] [Project skeleton & CI](https://github.com/bricejulia/pigeonbox/issues/1)
- [x] [Storage (SQLite)](https://github.com/bricejulia/pigeonbox/issues/8)
- [x] [SMTP catching with per-inbox credentials](https://github.com/bricejulia/pigeonbox/issues/13)
- [x] [Inbox management](https://github.com/bricejulia/pigeonbox/issues/20)
- [x] [OIDC login](https://github.com/bricejulia/pigeonbox/issues/24)
- [x] [Per-inbox access control](https://github.com/bricejulia/pigeonbox/issues/30)
- [x] [API tokens](https://github.com/bricejulia/pigeonbox/issues/35)
- [x] [Messages API + real-time updates (SSE)](https://github.com/bricejulia/pigeonbox/issues/39)
- [x] [Retention (max count + TTL)](https://github.com/bricejulia/pigeonbox/issues/46)
- [x] [Web UI](https://github.com/bricejulia/pigeonbox/issues/50)
- [x] [Packaging & deployment (Docker, k8s, Litestream)](https://github.com/bricejulia/pigeonbox/issues/59)

Later: Postgres/S3 backend, auto-forwarding to real addresses, OIDC group mapping, full-text search, Helm chart.

## Development

Requirements: Go (version in `go.mod`), [Bun](https://bun.sh), [golangci-lint](https://golangci-lint.run) v2, `govulncheck`.

```sh
make web build        # build the UI, then the binary (UI embedded)
./bin/pigeonbox serve --auth none # dev mode, no login: http://localhost:8025, API docs at /api/docs

make dev              # run the server from source, login disabled
make dev-oidc         # same with SSO: starts Dex (compose.yaml), log in as admin@example.com / password
make seed             # (server running) create an inbox, send test emails via curl
cd web && bun run dev # UI with hot reload, proxies /api to :8025

make test lint vuln   # what CI runs
make gen              # regenerate OpenAPI spec + TS client after API changes
```

Configuration uses `PIGEONBOX_*` env vars or matching flags (`pigeonbox serve -h`).

## Login

Login is OpenID Connect only (Keycloak, Authentik, Google, Entra ID, … or [Dex](https://dexidp.io) for GitHub/LDAP). Users are **invite-only**: an admin creates them before their first login.

```sh
PIGEONBOX_BASE_URL=https://mail.example.com      # redirect URI: <base-url>/api/v1/auth/callback
PIGEONBOX_OIDC_ISSUER=https://idp.example.com
PIGEONBOX_OIDC_CLIENT_ID=pigeonbox
PIGEONBOX_OIDC_CLIENT_SECRET=…
PIGEONBOX_ADMIN_EMAILS=you@example.com           # created or promoted to admin at every start
```

More users: `pigeonbox user create [--admin] <email>` (or the Users page). First login matches the provider's **verified** email; later logins match the provider's subject. `PIGEONBOX_AUTH=none` disables login for local development (everyone is admin).

## Documentation

[Configuration](docs/configuration.md) · [Login (OIDC)](docs/oidc.md) · [Operations, backups & scaling](docs/operations.md) · [MCP (AI agents)](docs/mcp.md) · [Metrics](docs/metrics.md) · [Design](docs/DESIGN.md)

## License

[MIT](LICENSE)

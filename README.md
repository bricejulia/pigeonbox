# pigeonbox

Self-hosted email sandbox for teams. pigeonbox runs a fake SMTP server that catches the emails your apps send during development and testing, and shows them in a web UI — **split into inboxes**, with **SSO login** and **per-user access to specific inboxes**.

> Status: early design. Nothing usable yet. See [docs/DESIGN.md](docs/DESIGN.md).

## Why

[Mailpit](https://github.com/axllent/mailpit) is a great single-user mail catcher. pigeonbox is for teams that need:

- multiple inboxes (one per app, environment, or team), each with its own SMTP credentials
- login via your identity provider (OIDC)
- viewer / manager permissions per inbox, so external testers only see what they should
- personal API tokens for CI to read caught mail

It stays lightweight: one static Go binary / one container image, SQLite, no external services.

## Roadmap (v0)

- [ ] Project skeleton & CI
- [ ] Storage (SQLite)
- [ ] SMTP catching with per-inbox credentials
- [ ] Inbox management
- [ ] OIDC login
- [ ] Per-inbox access control
- [ ] API tokens
- [ ] Messages API + real-time updates (SSE)
- [ ] Retention (max count + TTL)
- [ ] Web UI
- [ ] Packaging & deployment (Docker, k8s, Litestream)

Later: Postgres/S3 backend, auto-forwarding to real addresses, OIDC group mapping, full-text search, Helm chart.

## License

[MIT](LICENSE)

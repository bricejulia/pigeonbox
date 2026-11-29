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

- [ ] [Project skeleton & CI](https://github.com/bricejulia/pigeonbox/issues/1)
- [ ] [Storage (SQLite)](https://github.com/bricejulia/pigeonbox/issues/8)
- [ ] [SMTP catching with per-inbox credentials](https://github.com/bricejulia/pigeonbox/issues/13)
- [ ] [Inbox management](https://github.com/bricejulia/pigeonbox/issues/20)
- [ ] [OIDC login](https://github.com/bricejulia/pigeonbox/issues/24)
- [ ] [Per-inbox access control](https://github.com/bricejulia/pigeonbox/issues/30)
- [ ] [API tokens](https://github.com/bricejulia/pigeonbox/issues/35)
- [ ] [Messages API + real-time updates (SSE)](https://github.com/bricejulia/pigeonbox/issues/39)
- [ ] [Retention (max count + TTL)](https://github.com/bricejulia/pigeonbox/issues/46)
- [ ] [Web UI](https://github.com/bricejulia/pigeonbox/issues/50)
- [ ] [Packaging & deployment (Docker, k8s, Litestream)](https://github.com/bricejulia/pigeonbox/issues/59)

Later: Postgres/S3 backend, auto-forwarding to real addresses, OIDC group mapping, full-text search, Helm chart.

## License

[MIT](LICENSE)

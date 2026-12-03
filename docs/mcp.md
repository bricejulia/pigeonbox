# MCP (AI agents)

pigeonbox serves the [Model Context Protocol](https://modelcontextprotocol.io) at `/mcp` (Streamable HTTP), so AI agents — Claude Code, Cursor, any MCP client — can read caught mail directly: "sign up on staging, wait for the confirmation email, open its link".

Every tool is **read-only**. Agents see exactly the inboxes their token can read through the REST API.

## Connect

1. Create an API token in the UI (*API tokens*). Recommended: **read-only**, restricted to the inboxes the agent needs, with an expiry.
2. Add the server to your client.

Claude Code:

```sh
claude mcp add --transport http pigeonbox https://mail.example.com/mcp \
  --header "Authorization: Bearer pbx_…"
```

Clients configured with JSON (Cursor, Claude Desktop, …):

```json
{
  "mcpServers": {
    "pigeonbox": {
      "type": "http",
      "url": "https://mail.example.com/mcp",
      "headers": { "Authorization": "Bearer pbx_…" }
    }
  }
}
```

Only API tokens are accepted: the login session cookie is refused, so a web page cannot use the endpoint on a user's behalf. With `PIGEONBOX_AUTH=none` (local development) no token is needed.

## Local development (no login)

In a local stack you usually run pigeonbox without login. The MCP endpoint then needs no token either, and sees every inbox:

```yaml
# compose.yaml
services:
  pigeonbox:
    image: ghcr.io/bricejulia/pigeonbox:latest
    environment:
      PIGEONBOX_AUTH: none
    ports:
      - "127.0.0.1:8025:8025" # UI, API and /mcp
      - "127.0.0.1:1025:1025" # SMTP for your apps
```

```sh
claude mcp add --transport http pigeonbox http://localhost:8025/mcp
```

or, in a JSON config, the same entry as above without `headers`.

With `auth=none`, anyone who can reach the port reads all mail: keep the ports bound to `127.0.0.1` as above.

## Tools

| Tool | What it does |
|---|---|
| `list_inboxes` | Inboxes you can read, with your role and unread count |
| `list_messages` | Messages of an inbox, newest first; `search` (subject, from, to, cc), `has_attachments`, `limit` (≤ 100), `cursor` |
| `get_message` | Addresses, headers, body (`format`: `text` default, `html`, `both`; each capped at 50 000 characters), attachment list and `links`: the http(s) URLs of the message, HTML links first. Does **not** mark the message read |
| `wait_for_message` | Waits until the inbox receives a message matching `subject_contains`, `from_contains`, `to_contains` (case-insensitive) after `received_after` (RFC 3339, default: now) and returns it; fails after `timeout_seconds` (default 30, max 120) |

Typical flow: `list_inboxes` → note the time → trigger the email in your app → `wait_for_message` with `received_after` set to that time → `get_message` → follow `links[0]`.

## Notes

- The endpoint is stateless (no MCP session): it works behind any load balancer.
- `wait_for_message` wakes up instantly on new mail received by the same instance and rechecks the database every 2 seconds, so it also works with several replicas, with up to 2 s delay.
- Disable the endpoint with `PIGEONBOX_MCP=false`.

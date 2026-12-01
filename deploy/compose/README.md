# Docker Compose examples

| Example | Login | Use it for |
|---|---|---|
| [`quickstart/`](quickstart/compose.yaml) | none (everyone is admin) | trying pigeonbox, local development |
| [`dex/`](dex/compose.yaml) | SSO through [Dex](https://dexidp.io), local users or GitHub | a team setup to start from |

```sh
cd deploy/compose/quickstart   # or dex
docker compose up -d
open http://localhost:8025
```

- Apps send mail to `localhost:1025`. In the quickstart no SMTP credentials are needed (everything lands in the **Local** inbox); otherwise copy the credentials from the inbox's settings.
- Ports already taken? `PIGEONBOX_HTTP_PORT=18025 PIGEONBOX_SMTP_PORT=11025 docker compose up -d` (for Dex, also add the matching redirect URI in `dex/dex.yaml`).
- Before the first release the image can't be pulled; Compose then builds it from the repository.
- Data lives in the `pigeonbox-data` volume, including `secret.key`: back up the whole volume. `docker compose down -v` deletes it.

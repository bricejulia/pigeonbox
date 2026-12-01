# Login (OpenID Connect)

pigeonbox has no passwords of its own: people sign in with your identity provider (IdP) through OpenID Connect (Authorization Code flow with PKCE). Access is **by invitation**.

## How it works

1. An admin invites a user by email (*Users* page, `pigeonbox user create`, or `PIGEONBOX_ADMIN_EMAILS` for admins). The user is *pending*.
2. At their first login, pigeonbox requires the IdP's `email_verified` claim to be true, finds the invited user by email (case-insensitive) and links the IdP account (`iss` + `sub`) to it.
3. Later logins match on the linked IdP account, so changing one's email at the IdP doesn't lock anyone out.

| Shown on the login page | Why |
|---|---|
| not invited | no user with this email: ask an admin to invite it |
| deactivated | an admin deactivated the account |
| email unverified | the IdP didn't send `email_verified: true` |
| identity mismatch | this email is already linked to another IdP account |
| expired | the login took over 10 minutes or was started in another browser: retry |

## Register pigeonbox at your IdP

Whatever the provider:

- **Client type**: confidential (server-side) web application, Authorization Code flow (PKCE is used automatically).
- **Redirect URI**: `<PIGEONBOX_BASE_URL>/api/v1/auth/callback`, e.g. `https://mail.example.com/api/v1/auth/callback`.
- **Scopes**: `openid email profile`.
- Then set `PIGEONBOX_OIDC_ISSUER`, `PIGEONBOX_OIDC_CLIENT_ID`, `PIGEONBOX_OIDC_CLIENT_SECRET` and `PIGEONBOX_BASE_URL`.

### Dex (GitHub, LDAP, SAML, …)

[Dex](https://dexidp.io) puts an OIDC front on providers that don't speak it, like GitHub. A ready example with local users and GitHub connector notes is in [`deploy/compose/dex`](../deploy/compose/dex). Issuer: Dex's `issuer` setting (e.g. `https://dex.example.com/dex`).

For GitHub: create an OAuth App (callback `https://dex.example.com/dex/callback`), add a `github` connector with `orgs` to limit who can log in. Dex forwards the account's primary verified email.

### Keycloak

1. *Clients → Create client*: OpenID Connect, client ID `pigeonbox`, **Client authentication: on**, **Standard flow: on**.
2. *Valid redirect URIs*: `https://mail.example.com/api/v1/auth/callback`.
3. *Credentials* tab: copy the client secret.
4. Issuer: `https://keycloak.example.com/realms/<realm>`.

`email_verified` comes from each user's *Email verified* flag: turn it on (or use a realm with email verification).

### Google

1. Google Cloud console → *APIs & Services → Credentials → Create OAuth client ID*, type *Web application*.
2. *Authorized redirect URIs*: `https://mail.example.com/api/v1/auth/callback`.
3. Issuer: `https://accounts.google.com`.

Any Google account can authenticate, but only invited emails get in. To restrict to your Workspace at the Google level, use an *Internal* consent screen.

### Microsoft Entra ID

Entra ID tokens usually omit `email_verified`, so pigeonbox refuses them (*email unverified*). Put Dex in front (its Microsoft connector), or use another IdP.

## Local development

- `PIGEONBOX_AUTH=none`: no login, everyone is admin, a banner says so. Never expose it.
- `make dev-oidc`: runs pigeonbox from source against a Dex container (`compose.yaml`), users in `dev/dex.yaml` (password `password`).

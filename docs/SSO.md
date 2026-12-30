# Dartex console SSO

Dartex can use an OpenID Connect identity provider to sign users into the private console. The provider verifies identity. PocketBase continues to hold Dartex accounts, roles and environment permissions.

## Configure the identity provider

Create a confidential web application with Authorization Code, PKCE S256 and the `openid` scope. Register the exact callback URL, with `/auth/sso/callback` appended to the console origin. For example, register `https://console.example.com/auth/sso/callback`. The issuer and its discovery, token and key endpoints must use HTTPS.

| Setting | Value |
| --- | --- |
| `DARTEX_SSO_ISSUER` | Exact issuer URL advertised in OpenID Connect discovery. |
| `DARTEX_SSO_CONSOLE_URL` | Private console origin, such as `https://console.example.com`. For local development, a loopback HTTP origin is accepted when the provider allows that redirect. |
| `DARTEX_SSO_CLIENT_ID` | Console web application client ID. |
| `DARTEX_SSO_CLIENT_SECRET_FILE` | Read-only file containing the client secret. Set this to the mounted secret's path inside the container. The lab launcher accepts a host file path when it creates the console. |

For a shared console, publish it through a trusted HTTPS reverse proxy that preserves the configured host. Keep the container's upstream port private. Allow SSO redirects to the exact configured origin and create the first password administrator through the existing loopback console before using a shared origin.

## Grant access to Dartex

In **Settings → Dartex users**, enter the exact `sub` claim the provider issues for the console application. Assign the user's Dartex role and environment. Use **Require SSO for this account** when creating an account that should sign in through the provider. For an existing account, use **Link an existing account to SSO**.

After a binding is saved, the user can choose **Sign in with SSO**. Dartex matches the verified issuer and subject to the configured account. Changing or clearing a binding revokes the account's Dartex sessions. Signing out ends the Dartex session. The identity provider manages its own session.

The [MCP endpoint](MCP.md) can use the same provider with a separate resource and client. Set the MCP subject through its existing binding operation. With pairwise subjects, use the claim issued for each application. If both clients receive the same issuer and subject, bind both to the same Dartex account.

The local password administrator can still sign in during a provider outage. Dartex discovers the provider when a user starts SSO.

Run `node tests/e2e/sso.mjs` against a freshly built console image. The test signs into the actual console through a disposable OIDC provider, verifies browser redirects, and checks subject binding, environment access, state replay protection, and session revocation.

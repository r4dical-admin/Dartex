# Dartex MCP

The console can serve an opt-in MCP endpoint for wiki evidence, collection coverage and on-demand refreshes. The public lab wiki uses synthetic examples. Enable the MCP on the private console deployment that holds the PocketBase data.

## Configure OAuth

For browser sign-in using the same identity provider, see [Dartex console SSO](SSO.md).

Register your MCP client with an OAuth issuer that supports authorization code with PKCE, discovery, resource-specific access tokens and [RFC 7662 introspection](https://www.rfc-editor.org/rfc/rfc7662). Separately configure an introspection client with permission to check Dartex access tokens. Dartex uses its client secret to authenticate to the issuer's introspection endpoint with HTTP Basic. The MCP user signs in through the issuer.

| Container setting | Value |
| --- | --- |
| `DARTEX_MCP_URL` | Exact resource identifier advertised to clients, such as `https://dartex.example.com/mcp`. Local development also accepts loopback HTTP. |
| `DARTEX_MCP_ISSUER` | Exact HTTPS issuer URL returned in access-token introspection. |
| `DARTEX_MCP_INTROSPECTION_URL` | HTTPS token introspection endpoint. |
| `DARTEX_MCP_CLIENT_ID` | Introspection client ID. |
| `DARTEX_MCP_CLIENT_SECRET_FILE` | Path to the introspection client secret inside the container. When creating the console, the lab launcher accepts a host file path and mounts that file read-only. |

For shared use, proxy only `/mcp` and `/.well-known/oauth-protected-resource/mcp` to the private console over a trusted path. Preserve the host from `DARTEX_MCP_URL` and forward the Authorization header unchanged. Configure the MCP client with the URL in `DARTEX_MCP_URL`. The metadata endpoint advertises the issuer and scopes. The issuer's introspection response must include `active`, `token_type` set to `Bearer`, `iss`, `sub`, `aud` containing the exact MCP URL, `exp`, and the issued `scope` string. An unset configuration keeps the MCP disabled. A partial configuration stops startup with a configuration error.

Create a regular Dartex account in **Settings → Dartex users**. As a signed-in Dartex administrator, send the binding to `POST /api/users` with the session cookie and `X-Dartex: lab` header.

```json
{"Action":"bind-mcp","Name":"ci-operator","Subject":"issuer-assigned-subject"}
```

Use the issuer's exact `sub` value. This binds the current configured issuer and subject to one PocketBase account. An empty `Subject` removes the binding. Dartex checks the binding, scope, role, and active environment on each operation. The introspection credentials, MCP access tokens, and per-source report tokens have distinct purposes.

## Operations

| Tool | Scope | Result |
| --- | --- | --- |
| `dartex_list_environments` | `wiki.read` | Accessible environments and published revision IDs. |
| `dartex_search` | `wiki.read` | Scoped keyword search across the latest authorized wiki pages. Results include snippets, pinned revision links, a total and the next offset when applicable. |
| `dartex_get_asset` | `wiki.read` | A specific page and optional revision, with local evidence, inherited context, collection provenance, links and mitigation options. |
| `dartex_list_collectors` | `collection.read` | Registered collector IDs, enabled state and whether each source runs on demand or receives reports. |
| `dartex_get_coverage` | `collection.read` | Source freshness, failures, and evidence pending wiki publication. |
| `dartex_request_collection` | `collection.run` and operator or admin role | A persistent run ID for up to 20 explicitly selected approved collectors in one environment. An optional asset restricts the request to sources attached to that page. |
| `dartex_get_collection_run` | `collection.read` | Run outcome, changed, failed and skipped sources, and publication status. |

Use **list collectors** to find the approved IDs, then request a refresh with an idempotency key. Repeat the same key and arguments when retrying. Dartex returns the original receipt, including across a restart. It checks enablement and emergency stop before dispatch and applies the existing collection and inference workflow. A run can complete while its changes are pending publication. If later evidence replaces unpublished findings, the receipt reports those findings as superseded. A restart marks interrupted runs so the operator can decide whether to submit a new request.

Resolve returned wiki links against the private console origin. Treat text from wiki and collectors as evidence. Dartex v0.1 serves only wiki reads and refreshes of registered collectors through MCP. New source approval, schedules, credentials, scripts and report submission use the existing Dartex workflows.

Run `node tests/e2e/mcp.mjs` against a fresh build of the console image. The test starts disposable containers, a TLS OAuth introspection fixture and an inference fixture. It checks discovery, token and role boundaries, environment isolation, emergency stop, idempotency, publication and restart.

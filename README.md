# Dartex

Dartex builds an environment wiki for incident responders. Browse from an environment to a cluster, host, user, datastore, service or network control. Each page links to related assets and shows the evidence and response options at that scope.

> **Beta software. Use at your own risk.** Dartex is provided as is, without warranty. To the fullest extent permitted by law, the licensor assumes no responsibility or liability for use of the software or resulting loss or damage. See the [PolyForm Internal Use License 1.0.0](LICENSE).

The beta runs a synthetic reporting environment on your machine, with an optional website preview environment. Keep the console on loopback. The unconfigured lab opens without sign-in. Create the first administrator under **Settings → Dartex users** before adding sources or inference. Keep this beta isolated from production. The incident exercise records decisions locally and performs no remediation.

![Reporting environment with web routes, data flow, host assignments and connected services](docs/screenshots/environments.png)

See [scheduled collections](docs/screenshots/collection.png), the [environment list](docs/screenshots/environment-list.png), [impact map](docs/screenshots/console.png), [plugin controls](docs/screenshots/plugins.png), [locally saved report](docs/screenshots/report.png), [website](docs/screenshots/website.png) and [account wiki page](docs/screenshots/website-wiki.png).

## Quickstart

Install Git and Python 3 and start Podman or Docker with Linux containers. The first build needs internet access for images, Go modules, npm packages and the emulator binaries. No cloud account is needed. If both runtimes are installed, the launcher prefers Podman. Set `DARTEX_RUNTIME=docker` to choose Docker.

```sh
git clone https://github.com/r4dical-admin/Dartex.git
cd Dartex
./scripts/lab up
```

1. Open the [Dartex console](http://127.0.0.1:8740). The first start runs mapping automatically. On later starts, choose **Run mapping** to refresh the saved evidence.
2. Open the sample report through [NGINX](http://127.0.0.1:8741) or [Apache](http://127.0.0.1:8742). The report should show 126 orders and confirm a local save.
3. In **Environments**, follow the web routes to Reports, the database and local file. Choose **View impact map** to inspect the evidence for `report-reader` on `app-01` and its permission to read `daily_totals` on `db-01`. Use **Start from** to explore direct and second-step effects. **Access review** reverses the grant. **Dependency impact** shows the two routes that rely on Reports.
4. Run `./scripts/lab revoke`. Refresh the sample page, then run mapping again. The report should return HTTP 403 and the access finding should change to **Denied**. Compare revisions in **Wiki**.
5. Run `./scripts/lab grant` to restore the fixture. Refresh the report and remap. In **Incidents**, replay the fictional INC-82 alert, review the evidence and resolve the exercise.

### Environments and plugin controls

**Wiki** opens the environment library. Select **Reporting lab** and follow the links from Reports to its database role and order totals. Choose a wiki revision to review the earlier state of any page. **Environments** opens the data flow directly for one environment. To try the list view, run `./scripts/lab start preview`, reload the console and run mapping. **Website preview** serves the static website on [port 8743](http://127.0.0.1:8743). Both environments have an `edge-01` host. Each has independent evidence and wiki revisions. Run `./scripts/lab stop preview` and reload to return to a single environment. These two commands recreate the console with the new selection and keep the data volume.

**Collection → Plugins** keeps one row per type. Expand a row to see each instance’s environment, target, status, observation time and saved switch. The reporting lab has eight types and nine instances. Linux / SSH runs on both `app-01` and `edge-01`. The latter also runs NGINX. Preview adds a tenth instance of type NGINX.

**Run mapping** checks enabled instances across the workspace. Pausing a type preserves its individual switches. **All plugins** suspends collection without changing either level. **Select all** selects every configured type and instance. **Emergency stop** cancels outstanding collection and blocks new runs until resumed. Run mapping after resuming to refresh evidence. These controls govern collection. The sample services have separate lifecycle commands.

| Command | Effect |
| --- | --- |
| `./scripts/lab status` | Show lab containers |
| `./scripts/lab stop aws` | Remove just the emulator container. The report still works. |
| `./scripts/lab start aws` | Bring the emulator back with an empty inventory |
| `./scripts/lab down` | Stop and remove the lab containers while retaining local volumes |
| `./scripts/lab start` | Start all services from the built images |
| `./scripts/lab up` | Build images and start missing containers. Run `down` first to replace running images after code changes. |

Service names are `db`, `aws`, `kube`, `okta`, `cloudflare`, `sample`, `nginx`, `apache`, `console` and optional `preview`.

### Manage environments

Open **Environments → Add environment**. The ID appears in links and API requests. An administrator can **Remove environment** to hide it and pause its schedule. Restore it from **Removed environments** to recover its sources and wiki history. Schedules stay paused until an operator resumes them.

The same actions are available to administrators at `POST /api/environments` with the `X-Dartex: lab` header and the Dartex session cookie. Use `{"Action":"create","Name":"CTFd Lab","ID":"ctfd","Description":"Local competition platform"}` to create an environment. Send `{"Action":"remove","ID":"ctfd"}` or `{"Action":"restore","ID":"ctfd"}` to change its status.

## Reading the wiki

Use **Search all wiki pages** from any wiki page. Keywords are case-insensitive and match the latest published pages across every environment you can access. Results include mentions in body text, saved Markdown, evidence, linked assets, mitigation options and source summaries. The console reads the published revisions from PocketBase. The public lab searches its synthetic pages in the browser.

- **Local configuration and evidence** shows configured authentication, users and service accounts, recent activity, trust, scheduled jobs, services, software and access. Unknown fields show missing coverage. The lab has a limited SSH inventory activity log, a Kubernetes CronJob configured in suspended mode and scoped PostgreSQL role evidence.
- **Inherited context** shows shared identity and trust facts from the environment and any intermediate scopes. Confirm applicability and local overrides before relying on a parent policy. An Okta group on the environment page establishes directory membership. SSH access still needs evidence on the host.
- **Outgoing links** shows the assets referenced by this page’s evidence and declared relationships. **Incoming links** finds other pages that reference this asset, including host account configuration and services configured to use an identity. Links stay within the selected environment and revision, and retain the evidence’s collection status and observation time. A denied grant or an application assignment remains distinct from verified host access. These relationship links are also included in generated Markdown and wiki search.
- **Mitigation options** records the expected impact and how to verify each change. The console uses collected facts and stored revisions for actual lab state.

Open the latest revision of a wiki page and select **Edit Markdown** to edit its raw text. **Read page** switches back to the saved page and keeps your draft. Saving creates a wiki revision and preserves your edit across mapping runs. **Collected wiki evidence** shows what the plugins reported. To return to the generated page, load the collected Markdown in the editor and save it.

Each environment and asset page can include **Alerting recommendations** based on its collected configuration and processed logs. Enable the review per environment under **Settings → Inference**. [Alerting configuration and evidence scopes](docs/COLLECTION.md#alerting-recommendations).

## Console authentication

Use local accounts or [OpenID Connect single sign-on](docs/SSO.md). Dartex administrators assign roles and environment access in **Settings → Dartex users**.

## MCP

The optional [private Dartex MCP](docs/MCP.md) gives authorized clients wiki search, asset evidence, collection coverage and on-demand refreshes of approved collectors. Dartex uses OAuth for MCP authentication and PocketBase roles for environment access.

## Post-quantum cryptography inventory

Each collector instance has a [PQC subsection](docs/PQC.md) for raw configuration and connection evidence, certificate metadata and a verdict for each observed listener or route.

## Where data lives

All application storage stays on local container volumes.

| Volume | Contents |
| --- | --- |
| `dartex-data` | Embedded PocketBase at `/data/pb_data` holds source records, observations, schedules, runs, reviews, settings and accounts. Protected file fields hold versioned Markdown and wiki snapshots under `/data/pb_data/storage`. |
| `dartex-reports` | The sample application replaces `/reports/daily.txt` atomically on successful report requests. |
| `dartex-pg` | Synthetic input rows and grants for the PostgreSQL exercise. |

**AWS Emulator is an optional read-only inventory source.** The emulator collector permits an HTTPS bucket-list request to the fixed local emulator only and refuses redirects. An empty list is valid. The sample has no AWS credentials or SDK integration. Neither program creates buckets or uploads reports, state or backups. The emulator, SSH and Kubernetes fixtures use separate local volumes for their lab connection material. Keep those volumes private.

### Upgrading an existing lab

The first startup with the new console imports the older Dartex state and Git wiki history into PocketBase. Keep the full `dartex-data` volume during the upgrade. Wiki links, revision IDs, page edits, user passwords, and schedules carry over. Existing users sign in again to obtain a PocketBase session. The old state row and wiki directories remain on the volume as pre-upgrade copies. Back up the full volume, including `/data/pb_data/storage`, to preserve the new wiki revisions.

## Collection and Settings

1. In **Settings → Dartex users**, create a local administrator. Sign-in then applies to everyone. PocketBase manages eight-hour sessions that survive a restart. Signing out invalidates all sessions for that account. Operators can manage schedules and upload reports. Editors can edit wiki pages. Viewers can read their assigned environment.
2. Under **Collection → Scheduled collections**, select an environment, choose instances and save an interval. An empty selection includes every eligible server-side instance. **Run once** uses the same scope. PocketBase cron checks for due collections every minute. The last 100 run records are local. Scheduled work continues without a model.
3. Open **Settings → Inference** for that environment. Supply a full Chat Completions URL ending in `/chat/completions`, a model ID and timeout. **Test connection** sends a synthetic example. **Save endpoint** enables review of pending and future changes. To use a bearer key, supply `DARTEX_INFERENCE_URL` and `DARTEX_INFERENCE_KEY` in the launcher environment before creating the console, then select the server key option. The URL must match exactly. For an AI Gateway Run token, enter `cf-aig-gateway-id` as the custom header name and your Cloudflare gateway ID as its value. Use HTTPS. HTTP is accepted for a local model or an explicitly pinned development endpoint.
4. In **Collection → Sources**, add a host. Under **Scripts and results**, download its Python 3 script. Run it without arguments and upload the JSON, or choose the default cron option and issue a reporting token. See [host setup, AWS roles and current limits](docs/COLLECTION.md#running-the-beta).
5. Compare **Run history** with the wiki status. Unchanged observations skip model calls and new wiki revisions. Changed observations remain pending until inference succeeds. Failures keep the prior wiki available and retry with backoff. A newer result can replace a pending change. Local Markdown edits survive publication. The original unconfigured manual lab exercise still renders synthetic examples offline.

### Collect service health

A server operator can set `DARTEX_HEALTH_TARGETS` to a JSON array of approved service endpoints. The console must be on a network that can reach the targets. Each target has an `ID`, `Name`, `Kind` (`http` or `tcp`), `Address`, and wiki `Section` (`services` or `datastores`).

For example, on the local CTFd network the application target can be:

```json
[{"ID":"ctfd-web","Name":"CTFd","Kind":"http","Address":"http://ctfd-web:8000/healthcheck","Section":"services"}]
```

In **Collection → Sources**, choose **Service health check**, or send `{"Action":"register","Environment":"ctfd","Method":"health","Probe":"ctfd-web"}` to `POST /api/collection`. Run the environment once with `{"Action":"collect","Environment":"ctfd"}`. HTTP checks use a GET and record the status. TCP checks verify one configured port. Wiki publication follows the environment's inference settings.

### Collect MariaDB metadata

Set `DARTEX_MARIADB_TARGETS` when creating the console container to configure an approved target. In **Collection → Sources**, select **MariaDB** and choose the target. It can run on demand or on the environment schedule. Use the same target ID as a datastore health check in that environment to keep both readings on one wiki page.

```json
[{"ID":"ctfd-db","Name":"MariaDB","Address":"ctfd-db:3306","Schema":"ctfd","Username":"dartex_ctfd_inventory","PasswordEnv":"DARTEX_MARIADB_CTFD_PASSWORD","PrivateNetwork":true,"MetadataView":true}]
```

Inject the password named by `PasswordEnv` separately using a container secret. The default connection verifies TLS. Reserve `PrivateNetwork` for trusted, isolated networks such as the local Podman network in this example. The collector uses a read-only SQL transaction to read the server version, authenticated login, secure transport policy, and counts of base tables and views. It only queries server and schema metadata.

For CTFd, apply the [metadata view](deploy/mariadb-ctfd-inventory.sql) as a database administrator. Grant the dedicated inventory user `SELECT` on `dartex_inventory.schema_counts` only. With `MetadataView` omitted, Dartex counts the objects already visible to the collector. An unavailable schema is shown as missing coverage.

To register through the API, send `{"Action":"register","Environment":"ctfd","Method":"mariadb","Probe":"ctfd-db"}` to `POST /api/collection` using the Dartex admin session and the `X-Dartex: lab` header. Check **Run history** for the result and the environment wiki for the published datastore page.

### Import the local CTFd lab inventory

Service health checks measure availability. To add the containers and CTFd application accounts to the wiki, register an **Asset inventory upload** source in **CTFd Lab**, then download the CTFd inventory script from **Scripts and results**. Run it on the computer where the CTFd Podman containers are running, and upload the resulting JSON file. Rerun and upload it after container or user changes. The script uses the local CTFd admin login to read account names, roles, and status. The report contains no login credentials or email addresses. Dartex sends source summaries to inference and uses the uploaded facts to build the wiki pages.

## What the eight fixture plugins check

| Source | Current scope |
| --- | --- |
| Linux / SSH | Separate pinned host keys and forced read-only commands returning the app’s database identity or the proxy’s hostname |
| PostgreSQL | Actual table privilege for the reporting role and a denied control role |
| NGINX and Apache | Independent proxy requests and the application response status |
| AWS | Read-only bucket inventory on AWS Emulator |
| Kubernetes | A local API server and etcd with a seeded Deployment, Service and service account. No worker nodes are scheduled. |
| Cloudflare | A DNS record from a local MCP fixture |
| Okta | Group membership and a direct app assignment from [emulate-okta](https://www.npmjs.com/package/@pompeii-labs/emulate-okta) |

The map verifies one durable cross-host relationship using the application identity and database privilege in the same run. Missing evidence produces **Unknown**. A DNS route, transient connection or application assignment alone never establishes a database grant.

## Tests

The browser suites use Node.js 22+, npm and an installed Google Chrome. Start the reporting lab with every collector enabled, emergency stop off and the sample grant restored for the reporting and environments suites.

```sh
npm ci --prefix tests/e2e
node tests/e2e/lab.mjs
node tests/e2e/environments.mjs
node tests/e2e/collection.mjs
node tests/e2e/environment-management.mjs
node tests/e2e/mariadb.mjs
```

Run the original suites on a disposable, unconfigured lab before enabling sign-in. The collection suite launches a separate console on port 8745 and a deterministic inference fixture on the lab network. It never installs a real cron entry or contacts a live provider.

The MariaDB suite starts a disposable MariaDB instance and Dartex console on port 8748 with a deterministic inference fixture. It checks metadata collection, the collector login's access boundary and publication to a shared datastore page. See the [coverage matrix](docs/TESTING.md#executable-coverage) for the full suite list.

Start with only the reporting environment for the environments suite. It restarts the proxy and console, adds and removes the preview, and verifies instance controls, host grouping, partial outages and wiki isolation. With all nine reporting instances healthy, `node tests/e2e/screenshots.mjs` refreshes the screenshots and checks the website. Run `node tests/e2e/screenshots.mjs --website-only` to check just the homepage and lab wiki without starting the containers.

The suite changes the synthetic grant, restarts the console, temporarily removes the AWS emulator and records a sample incident. It checks dispatch counts, persistence, both report routes, local file output, wiki history, incident handling and mobile layout. Focused Go tests check the AWS request boundary and wiki relationship evidence. Run `go test ./...` with the toolchain in [go.mod](go.mod). Run `node --test tests/wiki-links.test.mjs` for wiki reader relationship checks without a running lab.

## Design and license

The [design](docs/Dartex-Design.md), [impact model](docs/ATTACK-MAP.md), [threat model](docs/THREAT-MODEL.md), [lab options](docs/LOCAL-LAB.md) and [acceptance plan](docs/TESTING.md) describe the broader project. See the [roadmap](docs/ROADMAP.md) for work beyond this beta, including future risk hotspots. The standalone [project website](website/) uses static HTML, CSS and JavaScript. The [public lab wiki](https://dartex.r4dical.cloud/wiki) opens on the environment list and uses the same page renderer as the console. Run `go run ./scripts/wiki-demo` to regenerate the read-only sample from authored synthetic examples. The generator reads no local evidence.

Dartex is source-available under the [PolyForm Internal Use License 1.0.0](LICENSE). The license restricts distribution. Review its terms before using or modifying the software.

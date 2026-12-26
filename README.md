# Dartex

Dartex maps evidence about application access and dependencies for incident responders. In this local beta, you can trace a report from its Linux host to a PostgreSQL grant, change that grant and inspect the difference in a Git-backed wiki.

> **Beta software. Use at your own risk.** Dartex is provided as is, without warranty. To the fullest extent permitted by law, the licensor assumes no responsibility or liability for use of the software or resulting loss or damage. See the [PolyForm Internal Use License 1.0.0](LICENSE).

The beta runs a synthetic reporting environment on your machine, with an optional website preview environment. Keep the console on loopback. It has no multi-user authentication. Never supply live credentials or connect this lab to production. The incident exercise records decisions locally and performs no remediation.

![Reporting environment with web routes, data flow, host assignments and connected services](docs/screenshots/environments.png)

See the [environment list](docs/screenshots/environment-list.png), [impact map](docs/screenshots/console.png), [plugin controls](docs/screenshots/plugins.png), [locally saved report](docs/screenshots/report.png), [website](docs/screenshots/website.png) and [Mitigations wiki page](docs/screenshots/website-wiki.png).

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

**Environments** opens the data flow directly for one environment. To try the list view, run `./scripts/lab start preview`, reload the console and run mapping. **Website preview** serves the static website on [port 8743](http://127.0.0.1:8743). Both environments have an `edge-01` host. Each has independent evidence and wiki revisions. Run `./scripts/lab stop preview` and reload to return to a single environment. These two commands recreate the console with the new selection and keep the data volume.

**Plugins** keeps one row per type. Expand a row to see each instance’s environment, target, status, observation time and saved switch. The reporting lab has eight types and nine instances. Linux / SSH runs on both `app-01` and `edge-01`. The latter also runs NGINX. Preview adds a tenth instance of type NGINX.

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

## Where data lives

All application storage stays on local container volumes.

| Volume | Contents |
| --- | --- |
| `dartex-data` | Embedded PocketBase at `/data/pb_data` for observations, settings, incident state and activity. Git-backed Markdown at `/data/wiki` for reporting and `/data/wiki-preview` for website preview. |
| `dartex-reports` | The sample application replaces `/reports/daily.txt` atomically on successful report requests. |
| `dartex-pg` | Synthetic input rows and grants for the PostgreSQL exercise. |

**AWS Emulator is an optional read-only inventory source.** The collector permits an HTTPS bucket-list request to the fixed local emulator only and refuses redirects. An empty list is valid. The sample has no AWS credentials or SDK integration. Neither program creates buckets or uploads reports, state or backups. The emulator, SSH and Kubernetes fixtures use separate local volumes for their lab connection material. Keep those volumes private.

## What the eight plugins check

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

Run the browser suite against the running lab, with every collector enabled, emergency stop off and the sample grant restored. It uses Node.js 22+, npm and an installed Google Chrome.

```sh
npm ci --prefix tests/e2e
node tests/e2e/lab.mjs
node tests/e2e/environments.mjs
```

Start with only the reporting environment for the environments suite. It restarts the proxy and console, adds and removes the preview, and verifies instance controls, host grouping, partial outages and wiki isolation. With all nine reporting instances healthy, `node tests/e2e/screenshots.mjs` refreshes the screenshots and checks the website. Run `node tests/e2e/screenshots.mjs --website-only` to check just the homepage and lab wiki without starting the containers.

The suite changes the synthetic grant, restarts the console, temporarily removes the AWS emulator and records a sample incident. It checks dispatch counts, persistence, both report routes, local file output, wiki history, incident handling and mobile layout. A focused Go test checks the AWS request boundary with a fake transport. Run `go test ./...` with the toolchain in [go.mod](go.mod).

## Design and license

The [design](docs/Dartex-Design.md), [impact model](docs/ATTACK-MAP.md), [threat model](docs/THREAT-MODEL.md), [lab options](docs/LOCAL-LAB.md) and [acceptance plan](docs/TESTING.md) describe the broader project. See the [roadmap](docs/ROADMAP.md) for work beyond this beta, including future risk hotspots. The standalone [project website](website/) uses static HTML, CSS and JavaScript. The [lab wiki](website/wiki.html) opens on Mitigations. Its seven pages combine a curated snapshot of synthetic lab evidence with response options from the design. The website never connects to your console.

Dartex is source-available under the [PolyForm Internal Use License 1.0.0](LICENSE). The license restricts distribution. Review its terms before using or modifying the software.

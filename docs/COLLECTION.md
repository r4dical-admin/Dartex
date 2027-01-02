# Collection and Settings

The public demo continues to use static synthetic examples. The local console supports the following first implementation. The design and acceptance gates below describe the broader target.

## Running the beta

**Publication.** Dartex stores two baselines per environment in PocketBase. A completed run compares normalized evidence with the previous run for its history and with the published revision for pending work. Observation times, check counts and fact ordering do not affect this comparison. Runs can finish while inference is unavailable. When the evidence returns to its published state, the pending change clears. Until publication succeeds, the wiki keeps serving the previous wiki revision. If there is no prior revision, the run history remains available. User edits are independent.

**Inference.** The endpoint receives source IDs, previous published summaries and current summaries. Use a Chat Completions provider supporting JSON object responses. The returned message must contain a short plain-text `summary`, one changed `source` ID and an empty `follow_up` or `memory`. The server checks the source and response structure, then checks the current evidence and endpoint again before publishing. It renders typed evidence into the wiki and labels the model summary on the environment overview. A memory follow-up requires an operator to run another fixed script. Model output never runs as code. Use **Retry analysis** or wait 1, 2, 4, 8, 16 and then 32 minutes between retries. **Disconnect** stops new requests. A key is only sent to the exact deployment-pinned URL. Container administrators can inspect environment variables. Protect them and the data volume.

Configure the endpoint under **Settings → Inference** for the selected environment. Set the full HTTPS Chat Completions URL, model and timeout. For providers that require an additional routing header, fill in **Custom header name** and **Custom header value**. Use `cf-aig-gateway-id` with the gateway ID for the Cloudflare AI Gateway REST route using an AI Gateway Run token. Test the connection with synthetic evidence, then save to start processing pending changes. See [Cloudflare AI Gateway authentication](https://developers.cloudflare.com/ai-gateway/usage/rest-api/#authentication).

**Service health and asset inventory.** Register a deployment-approved HTTP or TCP health check to record service availability. For the local CTFd lab, an **Asset inventory upload** source adds container hosts and configured application accounts. Download the CTFd inventory script from **Scripts and results**, run it on the Podman host and upload the JSON. The selected environment publishes the individual host and user pages and links them to the associated service when a matching source exists. The health check contributes availability evidence. See the [service health](../README.md#collect-service-health) and [CTFd inventory](../README.md#import-the-local-ctfd-lab-inventory) setup instructions.

**MariaDB.** Register a console-approved MariaDB target under **Collection → Sources**. Use a dedicated login with access to schema counts and verified TLS for remote servers. An on-demand or scheduled run reads metadata for a single configured schema. The datastore page shows the server version, collector identity, secure transport policy and counts of base tables and views. Missing schema visibility appears as missing coverage. Register a TCP health check with the same target ID in the same environment to show both sources on one datastore page. See the [MariaDB target configuration and least-privilege SQL](../README.md#collect-mariadb-metadata).

**Hosts.** Use a dedicated test user and review the downloaded Python 3 script. A manual run prints one timestamped JSON object containing the source ID and disk health. The optional follow-up includes memory health. The only values are `ok`, `low` (under 15% available) and `critical` (under 5%). Host reports cannot create arbitrary wiki links. Manual files are operator-supplied. Direct submissions require a separate random bearer token per host. Reject unknown fields, reports over 24 hours old, timestamps over two minutes ahead, duplicates and out-of-order reports.

For recurring delivery, expose only **POST /api/report** through a trusted HTTPS reverse proxy. Forward the Authorization header and set the upstream Host to `127.0.0.1:8740`. Keep the admin console local. The launcher does not provision TLS or a proxy. Run `python3 <downloaded-file> install` on the host. The installer prompts for the URL and token, requests confirmation, submits a first report, then creates one user crontab entry at minute 17 each hour. No SSH login or installation password goes to Dartex. It retains a token hash. The host stores its reporting token in a mode 0600 file under `~/.local/share/dartex/<source-id>/`. Reinstall after rotation. Run `python3 <downloaded-file> remove` to remove the entry and local files, then revoke the token. Revocation blocks delivery immediately. A paused server cannot remove cron entries on disconnected hosts. Missed direct reports are not buffered.

**AWS.** The emulator remains independent. To test an additional read-only AWS source, the deployment must set `DARTEX_AWS_ROLE_ARN`, `DARTEX_AWS_REGION` and `DARTEX_WEB_IDENTITY_FILE` before creating the console. The launcher mounts the token file read-only. Supply the matching role and region in Add source. Configure trust for that workload identity and limit the role to listing buckets. Each run requests a 15-minute web identity session and retains only the bucket count. No AWS write or cloud persistence is used. Restart the console if the mounted identity file is replaced. The isolated browser suite uses no live AWS account.

**Scope.** One interval schedule per environment, with individual server-side instance selections. PocketBase cron checks the indexed schedule due dates once per minute and again at startup. A busy console resumes due work on a later check. Host cron jobs have their own fixed cadence. Assisted remote installation, general-purpose plugin deployment, signed offline bundles, broader asset discovery and more follow-up checks remain planned. Accounts use a PocketBase auth collection with username and password sign-in. Eight-hour sessions survive console restarts. Signing out or removing an account revokes its sessions. Keep the beta console on a trusted network.

### Alerting recommendations

An administrator can enable **Generate wiki alerting recommendations** in **Settings → Inference** for an environment. Dartex reviews existing evidence on activation and refreshes recommendations when changed evidence is ready for publication. Use **Refresh alerting recommendations** to review current evidence again without dispatching collectors. Regular unchanged runs skip model calls.

Each environment overview, host, cluster, user, datastore, service and network asset can show a signal to watch, a proposed trigger, suggested severity, a rationale and cited evidence. Asset reviews require current local facts. Relevant inherited identity and trust facts can add context. Environment reviews can cite representative facts from their child pages. A citation shows the source, scope and time observed. Entries stay with their wiki revision and appear alongside operator-edited Markdown. The published wiki also indicates telemetry gaps and incomplete reviews.

When enabled, alerting uses the same configured inference endpoint and sends small batches of scoped configuration facts and processed log summaries. The review uses a subset on pages with more evidence than fits in a batch. Dartex sends typed collector facts and their provenance. Raw logs, uploaded documents, credentials, private keys and operator-edited Markdown stay outside the alerting request. Dartex checks the returned page and evidence IDs and publishes recommendations for human review. A missing or invalid alerting response leaves the ordinary wiki publication available.

## Target design

## What an operator sees

Keep **Wiki** as the landing page. Replace the top-level **Plugins** link with **Collection**. Opening Collection shows **Sources**, with **Add source** as the primary action. Keep the selected environment across all four tabs. Each wiki page links back to the source and run that produced a finding. Each run links to the affected wiki pages and the exact revision it published.

| Collection tab | What the operator can do |
| --- | --- |
| Sources | Register a host, cloud account, cluster or integration. See who owns it, how it connects, its last successful report, active plugin instances, and any coverage gaps. Pause, revoke or retire a source. |
| Plugins | Keep the existing grouped list and global, type and instance switches. Show the source, approved version, required permissions and wiki fields for each instance. Preserve existing bookmarks to Plugins. |
| Scheduled collections | Set the target scope, plugin instances, cadence, time zone and collection window. Preview the next three runs. See last success, next due time, missed reports and pause reasons. Run once or pause a schedule without changing plugin selections. |
| Scripts and results | Download a reviewable collection package, upload results, or follow a direct submission. Show rejected fields, accepted evidence, resulting wiki changes and any requested follow-up. Keep each round in the same run history. |

**Settings** has two pages. **Inference** manages providers, model selection and environment data boundaries. **Dartex users** manages human sign-in, permissions, environment membership and session revocation. A user documented in a target's wiki is a distinct record from a person who can sign in to Dartex.

## Example journey

1. An operator opens **Collection → Sources → Add source** in Development and selects **Linux host**. The wizard proposes a scheduled install, shows the selected host identity, reviewed plugin versions, requested fields, cadence, destination and removal instructions. The operator can choose a single manual collection instead.
2. The operator installs the package locally or grants one-time access for assisted installation. The source initially shows **Awaiting first report**. A successful installation alone cannot establish collection coverage.
3. The first valid report queues inference. A successful review creates or updates the host page, with links to the source and its evidence. If the report identifies a service whose owner is missing, Dartex shows an open question with a link to the relevant wiki field.
4. The configured model recommends a specific approved check and explains which decision the answer would change. Dartex validates the recommendation against the source's grants. An operator can download the follow-up package, authorize an existing check where eligible, provide an owner declaration or leave the gap open.
5. The next report addresses that question and updates the same asset. The operator can compare the two revisions, see which facts remain unknown and inspect what was sent to inference. Operator-authored Markdown survives the update.

## Enrollment and recurring access

| Method | Setup | What makes later runs possible |
| --- | --- | --- |
| Scheduled Linux host, default | The owner reviews a versioned installer and its cron entry. They run it locally or grant temporary access for that installation and its selected plugins. | A revocable, host-specific identity stays on the host. Dartex stores the identity's public verification material, scope, status and expiry. |
| AWS role | Select an account, role ARN, regions and an authorized workload identity. Verify the account and role before enabling the source. | The workload identity obtains temporary, read-only sessions using the configured role. The role ARN alone cannot authenticate a run. [AWS AssumeRole](https://docs.aws.amazon.com/STS/latest/APIReference/API_AssumeRole.html) |
| Existing infrastructure or service integration | Use an approved management service or a scoped service identity supplied by the deployment. Show the supported plugins and test the connection. | Store a reference to externally managed credentials. Report an expired grant as a coverage gap. |
| Manual or disconnected host | Issue a reviewable package bound to one environment, source and request. Return a result file through an authenticated upload or use the direct submission option. | Each new request has its own scope and expiry. A disconnected host needs an operator to transfer each round. |

Installation credentials exist only for the active installation attempt. Exclude them from durable jobs, browser storage, command arguments, logs, error reports, the wiki and inference. On failure or restart, discard the attempt's credentials and ask for a fresh grant to retry. Record which approved components were installed so a retry can reconcile a partial installation without creating duplicate jobs. Offer an explicit uninstall and show whether the host confirmed removal.

For recurring host reports, the installer configures a visible cron entry and a fixed, reviewed collector. The host initiates outbound HTTPS to the organization's self-hosted Dartex ingestion address. Bind its identity to one environment and source. Keep wiki browsing, administration and access to other sources outside that identity's permissions. Provide identity rotation and immediate server-side revocation. A disconnected machine may still have a local cron entry after revocation. Show server acceptance and host removal as separate states.

### Scheduling

Use one schedule owner for each plugin instance. Cron determines when an installed collector wakes up. Dartex owns the desired schedule and eligible checks. Central integrations use the Dartex scheduler directly. Show the effective cadence and last configuration acknowledgment. A host-side schedule change may require a new installation acknowledgment. **Run once** on a host that checks in periodically shows **Waiting for host** until the host participates.

Check authorization and the global, source, plugin, instance and emergency-stop controls before each run. A scheduled host needs a current authorization for its fixed checks. If Dartex is unavailable, the online collector skips that run. Offline packages have a separate explicit approval and cannot be recalled once downloaded. Stop new issuance and isolate submissions that arrive after revocation or a stop. Audit the rejection without retaining raw content.

Persist the next due time and run status. Use the source, schedule and due time to deduplicate triggers. Avoid overlapping runs against the same instance. After downtime, coalesce missed runs into one eligible refresh. Track skipped, failed, partial and successful results independently. Use the last verified observation time for freshness.

## From results to wiki evidence

The beta uses a fixed [instance registry](../internal/lab/instances.go), [page catalog](../internal/wiki/catalog.go) and [source-to-asset mapping](../internal/wiki/snapshot.go). Migrate all three together. Preserve existing IDs, plugin selections, historical links, environment boundaries and Markdown edits. A new source must reach a new wiki page without an application rebuild.

| Record | Responsibility |
| --- | --- |
| Environment, asset and source | An asset is a wiki subject with a stable ID and parent scope. A source is the authorized origin of evidence. One cloud or directory source may describe many assets. Names alone never merge assets. |
| Plugin release, instance and grant | Define allowed asset types, fields, relationships, supported collection methods and output schema. Bind the instance to its source and approved scope. Version or permission changes require review. |
| Schedule, run and round | Track who initiated collection, when it was due, selected instances, outstanding questions, deadlines, retries and stop reason. A follow-up is a new round linked to the original question. |
| Submission and observation | Validate source identity, environment, request, schema, size, time, release and duplicate delivery. Retain normalized evidence, origin, observation time and coverage. Label manually supplied files with the uploader and their verification status. |
| Wiki publication | Link accepted facts and relationships to an environment revision. Follow the [page-generation instructions](Dartex-Design.md#page-generation-instructions): emit explicit target IDs for referenced assets, render outgoing links and derive incoming links from other pages’ local facts and declared relationships. Identity pages expose host-access evidence and where the identity is configured as a service account, with source, collection status and observation time. Preserve human edits, expose contradictions and leave unresolved fields unknown. A repeat delivery cannot create duplicate observations or revisions. |

Uploads and direct submissions use the same validation path. Treat file contents as data. Reject unexpected fields and sensitive material before persistence or inference. Keep the last coherent revision available if a publish fails. Keep operational records in local PocketBase and Markdown in the PocketBase protected file storage. AWS remains a read-only inventory source.

## Settings and inference

**Dartex users.** Bootstrap the first administrator locally, then require authenticated application sessions and check authorization on every API, including Markdown, revisions, exports and control endpoints. Proposed roles are administrator, environment operator, wiki editor and viewer. Grant roles by environment, reserve global controls for installation administrators and prevent removal of the final administrator. Audit role changes and revocations. Verify revocation against existing sessions. Use the embedded PocketBase authentication capabilities and application permissions. [PocketBase authentication](https://pocketbase.io/docs/authentication/)

**Inference.** Configure an endpoint URL, protocol, model ID, external secret reference, permitted environments, timeout, request limits and allowed data fields. Test connectivity and a structured response with synthetic input before enabling the endpoint. Show the last test, model and error. Use an explicitly selected endpoint for each environment and keep requests server-side. Never silently fall back to a different provider.

Pass only the open question, relevant sanitized facts, evidence IDs and available plugin capabilities. Require a structured response containing the evidence references, missing field, proposed check, reason and stopping condition. Core verifies references, scope, plugin version and budgets independently. The endpoint cannot authorize new access, supply executable commands or mark a fact verified. If the approved catalog has no matching check, create a request for plugin review.

Use the existing design's three-round default. Stop earlier when the question is answered, a result repeats, no eligible check is available, authorization expires or the budget is reached. Keep collection, validation and comparison available during inference outages. Defer automated wiki publication until a validated review succeeds. Mark unanswered questions as **Analysis pending** and recheck the evidence revision before resuming.

## Build sequence and acceptance gates

1. **Identity and registry.** Introduce authenticated users, scoped permissions and dynamic source, asset and plugin records. Migrate the existing lab. Verify that two environments can have a host with the same name and that a viewer in one cannot read, edit or schedule work in the other.
2. **One complete collection.** Move the existing controls under Collection. Enroll a disposable host, import a fixture manually, repeat by direct submission and inspect the exact wiki revision. Confirm duplicate, stale, oversized and wrong-environment submissions are rejected or deduplicated. Verify operator edits survive.
3. **Real inference.** Use a configured endpoint on synthetic evidence to produce a missing-field question, review a follow-up and close it with a second result. Verify outage behavior, unsupported requests and the round limit. Keep deterministic fixture tests for continuous integration and a separate integration check against a real approved endpoint.
4. **Scheduled installation.** Exercise the default cron installation on a disposable Linux host. Confirm one entry after reinstall, first report, recurring report, offline recovery, pause, emergency stop, revocation and uninstall. Check for a planted installation secret in persistent storage, logs, wiki history and model inputs.
5. **Additional sources.** Exercise temporary role sessions, expiry and denied access with a controlled AWS test adapter. Confirm inventory reads leave local storage as the sole destination for Dartex state. Test each service adapter against the same source registration and coverage contract.

Before a connected pilot, identify the internal HTTPS ingestion address and trust configuration, the first approved inference endpoint and model, the first administrator, and the credential provider for any cloud role. The static public site needs none of these values.

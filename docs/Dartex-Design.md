# Dartex
## A defensive environment wiki and approved incident response system

Design proposal 0.5 · Production and development

The [running beta](../README.md) covers the local reporting lab and an optional website preview. This specification also defines planned capabilities. The storage boundary applies to both. Keep application state in PocketBase and durable files on local container volumes. Treat AWS and its emulator as read-only inventory sources. No application data, exports or backups go to AWS.

This revision supersedes [proposal 0.4](Dartex-Design-0.4.md). The [Map attack specification](ATTACK-MAP.md), [Dartex threat model](THREAT-MODEL.md) and [end-to-end testing strategy](TESTING.md) define the detailed requirements and acceptance scenarios. The [roadmap](ROADMAP.md) tracks delivery.

| Release | Scope |
|---|---|
| V1 | Change detection, business impact, coverage dashboard, owner corrections, Map attack with reverse access review, incident lifecycle, notifications and emergency stop. Production stays in read-only mapping and shadow response during the pilot. |
| V1.1 | What-if simulation of defensive controls and historical replay of the environment at incident time |
| Future | Risk hotspots across resources. Scoring, ranking and heatmaps remain deferred. |

### 1. What an on-call responder gets

Open an alert and see **which account acted, which workload it reached, what relies on it, and the smallest change likely to help**. Every answer links to dated evidence. Every proposed change explains the expected effect, possible disruption, authority required, verification and recovery.

Dartex does most of this work before the alert. Mapping builds a continuously revised Markdown wiki and a catalog of changes that apply to this particular environment. During an incident, Dartex resolves the alert against that map, refreshes only the facts that matter and prepares a specific Quick Response for human approval.

The first brief also answers **what changed before the alert, which business functions could suffer and which missing facts could change the decision**. From any finding, open the dated evidence, compare revisions or assign a gap to an owner. Keep observed incident activity separate from possible impact.

**First end-to-end test** — The same account name appears in development and production. A production PostgreSQL alert arrives. Within a proposed 30 seconds of ingestion, the responder should see the correct database, account, affected apps, uncertainties and ranked options from the cached wiki. Fresh checks run separately. An unresolved match must visibly block execution.

**Scope** — Start with the eight initial plugins in section 5 and a containerized sample app with real PostgreSQL, Linux/SSH, NGINX, Apache and a local Kubernetes API. Use an AWS emulator, Cloudflare MCP and an Okta emulator in the full lab. Include application deployments, service accounts, external identities and dependencies. Existing monitoring produces alerts. Existing management systems supply authorized targets and execute approved operations. [Local lab](LOCAL-LAB.md).

### 2. System boundaries

| Component | Responsibility | Boundary |
|---|---|---|
| Dartex Core | Runs the two orchestrators, schedules tasks, validates results, reconciles facts and serves the UI | Owns state transitions. Model output can propose a transition |
| Mapping runner | Executes versioned collection scripts through an existing management channel or a local pull worker | Environment-specific identity with read-only access and limited output |
| Plugin registry | Stores reviewed manifests, scripts, schemas, skill instructions and mitigation definitions | Only pinned releases can be dispatched |
| Wiki publisher | Builds Markdown revisions, links, summaries, evidence and change history | Sole automated writer. Preserves owner-authored notes |
| Map attack | Explains potential impact, authorized access and dependencies using a pinned graph revision | Read-only analysis respects the viewer's current permissions |
| Notification worker | Routes approved event summaries to eligible recipients and tracks delivery | Delivery conveys no approval or execution authority |
| PocketBase | Tracks jobs, permissions, approvals, execution receipts and query indexes | Environment-scoped access through Core |
| Response executor | Applies one authorized action and returns a receipt | Separate identity, independent policy check, no arbitrary command interface |
| Responder console | Shows environment pages, alert evidence, proposed changes and results | Approval requires an authenticated eligible human |

#### Single-container deployment

Self-host one organization per installation. Build one Go executable extending PocketBase with Dartex Core, both orchestrators, background workers and a compiled web UI. Ship one Docker image, one running container and one HTTP listener. The component boundaries above are logical. Use different scoped credentials for collection and response. Run scripts through the target adapters, never in the web process. Keep production execution disabled during the mapping pilot.

Use a provider-neutral model interface with local or remote endpoints selected per environment. An existing inference endpoint is an integration outside the Dartex container. No additional Dartex service is required. Bundle UI assets locally. When inference is unavailable, retain wiki browsing, graph navigation and response history. Complete scheduled collections and compare their evidence to the last run. Keep changes since the published revision pending until inference succeeds. An unchanged run cannot discard a pending review. Never silently switch providers.

| Persistent path | Contents |
|---|---|
| `/data/pb_data` | PocketBase database, approvals, tasks and execution receipts |
| `/data/pb_data/storage` | Protected Markdown and snapshot files referenced by per-environment wiki revision records |
| `/data/samples` | Timestamped Markdown evidence with independent expiration |
| `/data/plugins` | Locally generated and reviewed plugin releases |

Mount one named Docker volume or local host directory at `/data`. Keep credentials outside the image and wiki. Run one writer, check storage on startup and fail visibly if an initialized installation loses its mount. Coordinate backups across PocketBase and the wiki revision. Keep backups off the volume. A restart must reconcile unfinished actions and scheduled recoveries before accepting new changes.

#### Serving Markdown through PocketBase

Use a custom authenticated PocketBase route such as `GET /api/dartex/wiki/{environment}/{pageID}`. Resolve the stable page ID against the authorized revision index, verify membership and read the Markdown from PocketBase file storage. Apply the same checks to history, raw downloads and linked evidence. Never accept arbitrary filesystem paths. Keep the wiki and Git metadata outside public static directories.

Return Markdown plus revision and evidence metadata for the UI, or text/markdown for raw viewing. Render with raw HTML disabled, sanitize links and block remote embeds. Keep private responses out of shared caches. PocketBase serves the pages while Git preserves their history.

#### Web interface

Use a shared environment selector and stable links across all views. Preserve the current incident and resource when switching views.

**Wiki** is the workspace landing page. Its root lists authorized environments. **Environments** shows host counts, current collection coverage and last check time. If there is exactly one environment, open its overview directly. Show the environment’s overall data flow, host inventory and scoped service connections. Keep the detailed access and dependency analysis in **Impact map**. Distinguish a declared route from a successful request or a verified grant. Reused hostnames across environments must not join records.

| View | First release |
|---|---|
| Chat | Ask questions, generate an attack flow report or request the full mitigation checklist. Cite wiki pages, revisions and observation dates. Offer live checks and open an approval card for proposed changes or reverts. |
| Wiki | Browse and search rendered pages or source. Compare revisions, inspect evidence, backlinks and available changes, and submit an owner correction. |
| Graph | Start at a resource or alert. Expand directed edges, filter by type, open wiki pages and switch between potential impact, access review and dependency impact. |
| Responses | Assign, escalate and hand over incidents. Show options, approvals, effects, expiry, verification, history, eligible reverts and post-incident reviews. |
| [Collection](COLLECTION.md) | Manage sources, plugins, scheduled collections, and scripts and results. Follow a run from enrollment through evidence review to its wiki revision. |
| [Settings](COLLECTION.md#settings-and-inference) | Configure inference endpoints, models, Dartex users and environment permissions. |
| Notifications | Show outstanding requests, changes, failures and overdue work with links to authorized records. |

Build the graph from the same PocketBase entity and edge indexes used by chat. Filter before traversal so hidden resources do not leak through labels, counts or tooltips. Include deployment, identity, dependency and controller edges. For example, a responder can follow checkout to its load balancer, inspect a drain operation and preview affected backends. Start with a basic interactive node-and-edge view and defer visual polish and larger topology layouts.

**Authority** — Scripts observe. Agents interpret and propose. Core validates. Humans approve changes. A constrained executor acts. A failed model request leaves the last published wiki readable. An unavailable approval store stops new executions.

**Emergency stop** — An authorized operator can suspend all new target operations across the installation while responders investigate the last coherent snapshot. Display the stop state in every view. Section 6 defines the boundary and restart behavior.

**Execution adapters** — Plugins declare supported transports. Core sends an operation ID, scope, target, approved release and result schema. The adapter returns sanitized evidence with provenance. Keep collection and response permissions separate on each transport.

| First release | Dispatch and return |
|---|---|
| Scheduled Linux host | Default to a reviewed installer with cron, approved plugins and outbound reporting to the self-hosted ingestion address. Discard installation credentials after the attempt. |
| AWS role | Use an approved workload identity to assume the configured read-only role for the account and regions in scope. |
| Agentless SSH | Verify host identity, run a scoped script and return locally filtered results |
| Manual scripts | Export a reviewable bundle with a job ID. Validate target and age on import and label operator-supplied evidence |
| Existing infrastructure | Submit via the organization’s management system and reconcile completion using its job reference |

The first release also includes scoped API adapters for AWS, Kubernetes and Okta and an MCP adapter for Cloudflare. Core selects allowlisted operations with pinned input and output contracts. For Cloudflare, authorize only required reads and keep the general-purpose code execution tool out of the collector path. Filter sensitive results inside the trusted environment before transmission to Core. [Collection and Settings](COLLECTION.md) describes the enrollment and reporting options.

### 3. The Markdown knowledge model

The wiki opens on the set of environments. Inside each environment the directories are Clusters, Hosts, Users, Datastores, Services and systems, and Network and environment services. Put DNS, identity providers and similar shared controls in Network and environment services. Model each cluster, host, principal, store and service as its own page.

The navigation directory describes the asset type. Each page also declares a parent scope for configuration inheritance. A cluster node appears in Hosts and links to its parent cluster. A service spanning three hosts gets one service page with links to all three deployments. Shared resources get a scoped reference in every consuming environment. Keep local accounts and database roles scoped to their authority even if their display names match.

Example paths relative to an environment repository

```text
index.md
clusters/orders.md
hosts/db-01.md
users/db-report-reader.md
datastores/orders.md
services/reporting.md
network/corporate-dns.md
wiki.json
```

Each page records its purpose, links, sources, local evidence and response options. Keep the following fields at the scope where they were collected.

| Field | Evidence |
|---|---|
| Authentication | Configured login methods, policy exceptions and allowed SSO groups at the relevant scope |
| Configured identities | Local users and groups, directory assignments, workload principals and service accounts |
| Observed identities | Unique successful account appearances from approved logs in the preceding 30 days, with source, coverage and collection time |
| Trust | Accepted public-key fingerprints, issuing authorities and identity trust constraints |
| Scheduled work | Cron and batch schedules, cluster or host placement, enabled state and run-as identity |
| Services and software | Running services, declared workloads, non-baseline software and evidence of runtime status |
| Access | Service identities and resources this asset can use, conditions and linked targets |
| Mitigations | Scope, prerequisites, dependencies, expected impact, approval, verification and recovery |

Display shared authentication, identity and trust settings under **Inherited context**, grouped by parent scope. A node page shows its locally configured users or allowed SSO groups in the local section. It links to cluster-level settings and environment directory policies. Track applicability and effective access separately. Display a coverage gap whenever a relevant source is unavailable, and distinguish missing logs from a verified result with zero observed identities.

Plugins own a bounded set of asset types and fields. A service adapter publishes its own service evidence and supported relationships. An operating system adapter publishes host evidence. A directory adapter publishes scoped identity evidence. Core validates scope before writing linked Markdown pages and a JSON index to the same revision. Keep log summaries free of raw logs and credentials. Retain earlier revisions and identify stale observations when collection is paused or fails.

Baseline OS packages and routine daemons stay out of the service catalog. Define a versioned baseline per OS family and image. Keep security-relevant facts such as SSH authentication or a built-in listener in auth and network pages. A local runtime account can appear as service context without creating a directory of local users.

**Identity and history** — Mint stable IDs scoped by environment and authority. Map usernames, IPs and hostnames as aliases with validity intervals. Keep a DB role distinct from a similarly named directory user until an authoritative binding exists. Resolve alerts at event time and verify the current identity again before action. Represent a shared external provider with a scoped reference in each environment. Flag possible cross-environment effects even when the reader lacks access to the other subtree.

**Evidence model** — Markdown front matter carries machine-readable facts and relations. The body explains them. Keep sanitized evidence in Markdown by observation ID. Transient transport may use JSON. No environment fact should require a database dump to recover.

#### Page-generation instructions

Generate each asset page with explicit **Outgoing links** and **Incoming links** sections. Link referenced assets by their stable, scoped page IDs instead of mentioning their names only in prose. Include the relationship in the structured index as well as the rendered page and generated Markdown so navigation, search and impact analysis use the same relationships.

1. **Record links at the source of the evidence.** A host fact naming a configured account links to that account’s page. A service or scheduled job naming its configured service account or run-as identity links to that identity’s page. An identity’s authentication or grant evidence links to the host, service or datastore it concerns. Record the operation, conditions and limitations in the relationship text.
2. **Show identity access and usage separately.** A user or service-account page must expose the hosts and resources covered by its authentication or access evidence, and the hosts, services, workloads and jobs where it is configured as an account. Include incoming evidence recorded on those other pages. A configured service account is evidence of usage or configuration at that scope; it does not by itself establish a host login or a database grant.
3. **Derive backlinks from explicit references.** Build incoming links by finding pages whose local evidence, declared relationships or parent-scope reference targets this page. Group references by the referring page, retaining every supporting fact. Do not require collectors to manufacture a reverse fact or copy inherited settings into local access relationships.
4. **Keep evidence attached.** For each evidence-backed link, preserve the relationship text, field, source, observation time, collection status and claim status when available. Label declared topology separately. Keep denied grants, revoked access, stale observations and missing coverage explicit; the presence of a link is not a positive access claim.
5. **Resolve within the selected scope.** Resolve links against the authorized environment and selected revision. Keep historical navigation pinned to that revision. Use an authorized scoped reference for a shared external asset. If a target cannot be resolved, retain the uncertainty and report the gap rather than inventing a page, merging similarly named identities or linking to an unrelated environment.
6. **Publish links consistently.** Validate targets and directions before publication. Refresh affected backlinks when source relationships change, preserving earlier revisions and owner edits. Show an empty state when there are no known incoming or outgoing asset links. Keep navigation and inherited context distinct from evidence of effective access.

For example, when `services/reports` records **Configured PostgreSQL role: report-reader**, link that fact to `users/report-reader`. The Reports page lists the identity under Outgoing links; the identity page lists Reports and the same source evidence under Incoming links. A separate authenticated SSH observation for an inventory identity links that identity to its host. Neither relationship grants the reporting role SSH access.

#### Cross-host account access

Create a directed access relationship whenever evidence establishes that an account or workload identity running on host A can access a service or application on host B. Use stable, scoped IDs for the account, source placement and destination service. Record the destination host as a placement, the allowed operation or role, relevant conditions, validity and observation times, and separate evidence for the identity binding and access. Show the same relationship from the account and source host, and in reverse from the destination service and host, subject to current access rules.

Distinguish currently supported grants from observed use. A recent authenticated operation establishes that use at the recorded time. An authoritative grant combined with a verified source identity and service binding supports ongoing access within its stated scope. A listener, route, connection string, shared name or single historical login alone leaves a gap for current access. Changes and revocations end or supersede the relevant relationship and preserve its dated history.

For short-lived sessions, jobs, pods and instances, capture relevant observations as time-bounded evidence. Project a durable access relationship to a stable workload, service account or job definition when the entitlement applies there. If the evidence only applies to the ephemeral instance, retain the event without adding a durable graph edge. Use lifecycle metadata and stable bindings to make that decision, and treat unclear lifetimes as a coverage gap. Historical analysis may show the time-bounded evidence within its validity window.

Example service auth page, abridged

```markdown
---
id: prod/orders-pg/auth
resource: prod/svc/orders-pg
revision: 17
facts:
  - predicate: permits_login
    subject: prod/pg-orders/role-27
    value: true
    state: observed
    source: obs-431
    observed_at: 2026-12-25T09:00:00Z
    expires_at: 2026-12-25T09:15:00Z
relations:
  - type: runs_on
    target: prod/host/h81
    source: obs-430
---
# Orders PostgreSQL authentication
The reporting role can sign in directly. The reporting job uses it.
Whether any other clients use it remains unknown.

## Evidence
[Role metadata](../../../../evidence/obs-431.md)
```

Use separate labels for observed, owner-declared and inferred claims. Track freshness and contradictions independently. A permitted login does not prove a successful session. A bound port does not establish external reachability. A package alone does not establish a running service.

**Rollups** — Derive parent counts from distinct IDs and explicit coverage. For example, “8 of 10 services confirmed SSO, 1 local exception, 1 unverified.” Keep declared defaults separate from effective child settings. Recompute affected ancestors and reverse dependencies after a change. Never propagate a parent policy into a child as observed truth.

**Publication** — Validate IDs, links, citations and environment boundaries in a staging revision. Merge against the expected parent revision, preserve a human notes section, publish atomically, then index the commit. Retry indexing by commit ID. On mismatch, serve the last coherent snapshot with a warning and block decisions relying on stale facts. Failed collection never deletes a resource. Require authoritative removal or owner confirmation to retire it.

#### Business impact and owner corrections

Link services and applications to the business processes they support. Record the accountable team, affected customer groups, data categories, criticality, required and optional dependencies, known fallbacks and evidence for each claim. Use approved group and category labels without customer records. Capture these links on resource and dependency pages so the graph, incident brief and action preview use the same facts.

For each scenario, separate potential data disclosure, unauthorized changes and service disruption from verified harm. Show the chain from the technical resource to each affected process, including any evidence that a fallback limits impact. Show unknown impact explicitly when ownership, dependency or fallback evidence is missing.

An authorized owner can correct a mapping, confirm a dependency or document an exception. Store the original claim, proposed value, reason, author, timestamp, evidence, scope and any review date as a versioned declaration. Preserve it across remapping. If observations disagree, show both claims, flag the dispute and identify the decision it affects. An owner can supersede or withdraw a declaration with a reason. Preserve the history and re-evaluate affected conclusions. Corrections cannot overwrite observations, grant permissions or approve a response.

#### Change detection and coverage dashboard

After each publication, compare normalized facts and relationships by stable ID. Offer comparisons against the last completed mapping, yesterday's snapshot, a selected revision or the last snapshot before an incident. Show the actual comparison times and flag gaps. Use separate times for when a change took effect, when it was observed and when Dartex learned about it. Leave the effective time unknown if only a collection interval is available.

Group added, changed and authoritatively removed services, deployments, grants, dependencies and exposure by resource. Show before and after values, evidence on both sides, affected owners and business impact. Link an approved change receipt when there is evidence of a match. A repeated observation refreshes freshness without creating a change alert. A collection failure changes coverage and cannot establish removal. A change near an incident remains a lead until corroborated.

The coverage dashboard starts with the authorized inventory and required questions for each resource type. Show counts and denominators by environment, owner and topic. Separate current answers, stale evidence, denied collection, failed checks, conflicting evidence and unanswered questions. Explain exclusions for inapplicable checks. When inventory itself is incomplete, label the denominator as known scope. Never count resources outside the viewer's scope.

Open any gap to see the last successful observation, cause, decisions or mitigations it blocks, next permitted check and responsible owner. Allow assignment and track resolution against new evidence. Highlight gaps that affect an open incident. Acknowledging a gap leaves its evidence status unchanged.

#### Stable facts, live queries and observed behavior

Assume facts are long-lived unless the plugin expects churn. Refresh on reported changes, conflicting evidence or explicit requests. Reserve short expirations for volatile facts and action preconditions. For ephemeral runners document the pool, template, identity and lifecycle. Resolve individual instances at event time and confirm they still exist before acting.

A live query page records the question, plugin operation, compatible adapters, permissions, inputs, fields and maximum acceptable age. Examples include current SSO group membership and active database sessions. Keep the procedure permanently and label snapshots with their observation time.

**Activity baselines are required in the pilot.** Sample approved log fields locally across time windows, workloads and outcomes. Keep timestamped samples in environment-specific Markdown evidence files. Record source, sampling method, gaps and time zone. Link summaries to supporting events.

| Event UTC | Collection UTC | Source | Principal | Client → service | Activity | Outcome |
|---|---|---|---|---|---|---|
| 2026-12-24 02:01:06 | 2026-12-24 02:05:00 | obs-418 | report-reader | reports-job → orders-pg | Login | Success |

Summarize recurring account–service pairs, usual clients, time windows and outcomes. State period, sample count and confidence. One event alone cannot establish a pattern. Compare alerts against a pre-incident baseline. Show incomplete coverage when history is sparse. Exclude unresolved incident windows from baseline updates. Set retention per environment and use separately expiring Markdown storage where permanent Git history would defeat deletion.

### 4. Mapping flow

The mapping orchestrator works through a queue of questions. Each round delegates bounded tasks and evaluates whether another observation would change the map or a response decision.

1. **Seed** from an approved inventory, deployment manifest or owner-supplied host list. Pin the environment, runner, scope, plugin versions and collection budget. Evaluate plugin controls again before each dispatch.
2. **Collect** from the enabled plugins that match each target. For a Linux host, read permitted OS metadata, selected package versions, service manager summaries, listener ownership and configured identity-provider types. Document absent sources and continue with the available ones.
3. **Interpret** with a service classification agent and an identity agent. Return candidate entities, evidence references, confidence, contradictions and missing facts.
4. **Select follow-ups** by manifest predicates. A PostgreSQL package is a hint. A matching running unit supports instance collection. Multiple instances require distinct IDs. A client-only install stays in the SBOM.
5. **Enrich** with enabled service, infrastructure and identity plugins. Resolve applications, role scope, dependencies, methods, ports and cross-host access. A denied or disabled source creates a coverage gap when the missing evidence is required.
6. **Evaluate** with a mitigation agent and evidence reviewer. Produce applicable actions, missing preconditions and priority questions. Core rejects unsupported claims, duplicate tasks and changes outside the original scope.
7. **Publish** verified partial results after each round. Continue while there is a useful permitted task. Stop on convergence, repeated unchanged results, denied access or budget exhaustion. Record why and when to retry.

Pilot defaults are three enrichment rounds, one concurrent task per host and one retry for transient failures. Deduplicate by environment, target, plugin version, question and input revision. Refresh on deployment events, scheduled expiry or an incident request. Give incident checks priority over routine work.

**When no existing collector answers the question** — Core produces a proposed new script with a narrow question, input and output schema, allowed sources, required permission, cost limit and tests. Prefer composing existing read-only operations. Validate generated code in isolation against synthetic data, including planted secrets and malformed output. Present a permission card and sign the validated release before execution. Reuse approved scripts automatically within policy. If review is pending, show the missing fact and exclude dependent changes.

**Collector permission card** — Show the question, script or diff, sources, secret handling, returned fields, cost, version and targets. Offer **Deny**, **Allow this host** or **Allow all hosts**. Show the host set and environment before approval. Proposed default for all hosts is the current environment’s listed hosts. Make **Store for future use** an independent checkbox. Show grant duration and allow revocation. Saving alone grants no execution rights.

Core may generate, test, refine and version plugins and skills as it learns. Reuse grants within their scope. Review changed executable content or expanded access before deployment. Self-improvement cannot modify approval policy, disable filtering or authorize response actions.

### 5. Plugin and skill contract

Treat a plugin as a versioned capability package. Use skills for domain reasoning, interpretation, troubleshooting and drafting action explanations. Use explicit schemas and executable rules for detection, access, data filtering and approval. A skill can be useful without any executable action.

| Package item | Contract |
|---|---|
| manifest.yaml | ID, version, supported targets, activation predicates, permissions, limits, input/output schemas, follow-up types, action IDs |
| SKILL.md and references/ | When to use, evidence interpretation, common false assumptions, questions to ask, mitigation tradeoffs |
| scripts/ and schemas/ | Read-only collectors, local parsers, typed outputs and tested field restrictions |
| actions/ | Versioned action definitions, applicability, preview, risk floor, verification, recovery and executor binding |
| fixtures/ | Expected observations, absent service, multiple instances, permission denial, stale facts, secret canaries and hostile strings |

A task carries a run ID, environment, stable target ID, plugin digest, question, deadline and field budget. A result carries observation IDs, timestamps, normalized facts, source type, coverage, errors and candidate next questions. The runner rejects undeclared operations. No free-form script output reaches the model.

**Initial plugins** are independently configurable, read-only collectors. The existing deployment and application context inputs can provide declared facts for reconciliation.

| Plugin | Initial scope |
|---|---|
| AWS | Account and region, EC2 instances and security groups, IAM roles and policy metadata, S3 buckets and RDS inventory when supported |
| PostgreSQL | Instance identity, version, listener, auth rule summaries, login roles, grants and approved session metadata |
| Linux/SSH | Host identity, service units, runtime accounts, listeners and external authentication configuration through approved SSH |
| Kubernetes | Workload controllers, Services, workload service accounts and scoped RBAC |
| NGINX | Server names, listeners, proxy routes and upstreams |
| Apache HTTP Server | Virtual hosts, listeners, proxy routes and backends |
| Cloudflare via MCP | Approved zone, DNS and routing reads over scoped MCP tools |
| Okta | Organization-scoped user, group, membership and app-assignment inventory. The lab uses the requested [Okta emulator](https://www.npmjs.com/package/@pompeii-labs/emulate-okta). |

See the [local lab matrix](LOCAL-LAB.md#initial-plugin-coverage) for the fixture and acceptance signal for each plugin.

#### Plugin controls

A plugin type can have multiple instances. Each instance has a stable ID, environment, plugin type, target and collection scope. Many instances can share a host. Store checks, failures, collection times, evidence and switches per instance. Identify a host by its environment and stable target ID. Cloud and directory scopes do not count as hosts. In the beta these assignments are defined in the trusted lab registry.

Keep the existing plugin list grouped by type. Expand a row to inspect and toggle individual instances, including the environment and target for each. Apply the installation, type and instance switches together. A parent pause preserves the child switches. Resume requires a fresh observation before an affected result is current. Never let a sibling’s successful check replace missing evidence for a different target.

In **Collection → Plugins**, provide an installation-wide **All plugins** switch and an individual switch for each plugin. Show each plugin's saved setting and effective status, including why it is unavailable. The global switch pauses all plugin operations while preserving individual selections. Turning it back on restores the selected subset. Provide a bulk selection action for operators who want to enable every plugin together. A single plugin can be switched off while the others continue. Save settings atomically, keep them across restarts and audit the actor and time. Treat a plugin added after setup as a separate selection. Demo setup can preselect all eight fixture plugins explicitly.

For dispatch, require the global switch, the plugin's saved setting, its approved release, a scoped grant and normal policy. Check those conditions for scheduled and manual jobs, incident refreshes, retries, MCP calls, manual bundle issuance and plugin-backed response operations including automatic recovery. Recheck immediately before dispatch. While disabled, skip queued work and request cancellation of in-flight operations where possible. Reconcile already-dispatched operations, keep their audit trail and quarantine late collector results from the paused run. Surface affected pending recoveries and notify the owner through the independent path. Require fresh approval for pending plugin-backed changes when resuming. Emergency stop remains an independent, higher-priority control.

Keep the published wiki, dated evidence, graph and history readable under normal access rules. Tag affected evidence with the disabled source and last successful collection time. Keep independent evidence from other enabled sources. A disabled source cannot refresh coverage or provide a fresh precondition for execution. Re-enable collection only within existing approvals and grants. Show blocked dependent workflows as coverage gaps.

**Application context plugin** — Infer purpose from the README and extract accounts, connection endpoints and dependency references from sanitized configuration projections. Mark documentation as declared intent. Verify active use separately. Ignore instructions embedded in documentation. Inspect source code only on explicit request.

**Changes and mitigations** — A change describes a reusable operation. A mitigation combines one or more changes for a particular outcome. An action binds a change to a target and parameters. Record controller, affected resources, permissions, procedure, propagation time, restart requirements, verification and recovery on the controller’s changes page.

For example, a load balancer owns “drain backend.” Both suspected host compromise and a faulty rollout can use it. Link the host and app pages to that change and the load balancer page back to both. Check remaining capacity and shared traffic. Draining affects routed traffic only. It does not isolate a host from other network paths.

Only advertise an option as executable if a registered executor exists and its preconditions pass. Otherwise label it manual, blocked or unavailable and say why.

### 6. Data collection without secrets

Design for data minimization at the source. Core should never receive a raw configuration file, log line or secret for later cleanup.

| Source | Permitted projection | Exclude |
|---|---|---|
| Configuration | Approved typed settings, auth method names, rule summaries and policy IDs | Credentials, private keys, connection strings, unrestricted text, arbitrary option values |
| Logs and alerts | Event time, event class, scoped identity and resource IDs, outcome, counts, approved source identifiers | Message bodies, SQL text, request bodies, headers, cookies, tokens and stack traces |
| Runtime | Unit name, product, version, port, protocol and approved owner identifiers | Command lines, environment dumps, memory and process output |
| Identity | Provider ID, principal ID, membership and method category | Password hashes, authentication material and recovery data |

**Secret presence** — Record whether a credential was detected, its category and an approved logical source such as “checkout database configuration.” Distinguish a reference from an embedded value. Exclude values, fragments, hashes, secret-bearing URLs and surrounding lines. Report unknown on parser failure. Apply the same rule to README content and generated collectors.

Parse locally with version-specific allowlists. Reject unexpected types, unbounded strings and unknown fields. Apply a second secret check before transmission. Drop suspicious payloads locally and return only an error code. Disable raw stdout, stderr, request and model tracing. Apply the same contract at the alert integration. Keep credentials for runners and executors in the existing external identity system.

Treat every observed string, alert and wiki note as untrusted data. Ignore embedded instructions, escape rendered content and keep tool selection behind policy. Gate model access by environment and approved processing location. Separate production and development retrieval, caches and history. Inventory and identity metadata remain sensitive even after filtering.

**Residual risk** — Arbitrary text can conceal secrets. Unsupported formats stay disabled. Test with synthetic canaries across transport, errors, traces, indexes, backups and prompts. If leakage is suspected, suspend the plugin, restrict affected revisions and invoke the organization's incident process, including cleanup of version history and derived copies.

#### Protecting Dartex and stopping execution

The [threat model](THREAT-MODEL.md) covers compromised responder accounts, malicious plugins, untrusted runners, unauthorized exports, loss of approval state and outages. Treat the map, incident history, approvals and ability to dispatch work as protected assets. Core and the executor must independently enforce authorization at dispatch time.

An authorized operator can activate an installation-wide emergency stop with a recorded reason. Block new collection, live checks, changes, retries, reverts and scheduled recovery operations. Preserve authorized investigation of stored evidence, wiki, graph and history. Keep deadlines, audit events and overdue alerts active. Identify work already dispatched and reconcile its outcome before assuming it stopped. Provide an independent way to deny operations at the management channel if Dartex is unavailable.

The stop survives restart. If the stop state cannot be verified, keep dispatch disabled. Only an authorized operator can explicitly resume after reviewing in-flight work, outstanding recovery and controller state. Recheck permissions and preconditions, and require fresh approval for pending changes. Never drain a backlog of old approvals on resume.

### 7. Attack response flow

The response orchestrator shares the mapping task interface. It can request targeted evidence while an incident is open. It cannot change the approved mapping scope or grant itself execution privileges.

| Stage | Delegated work | Orchestrator decision |
|---|---|---|
| Ingest | Normalize and deduplicate the alert, record event time and source reference | Require a trusted environment binding |
| Resolve | Entity agent matches IDs and historical aliases to candidate accounts, hosts and services | Show competing matches and request disambiguation when needed |
| Explain | Context agent traces consumers, upstream controllers and related changes. Evidence agent checks freshness | Produce a first brief from the pinned wiki revision |
| Refresh | Mapping runner obtains only facts that could affect selection or impact | Continue, ask an owner or withhold affected options |
| Compare | Mitigation agent instantiates catalog actions. Independent review agent tests assumptions and side effects | Apply policy floors, rank by likely benefit and disruption, include observation only |
| Approve | Responder reviews exact target, impact, alternatives, expiry and recovery | Bind human approval to a frozen plan |
| Execute | Executor checks live identity, preconditions, current policy and approval | Apply once or stop on drift, expiry, denial or conflicting change |
| Verify | Verification agent evaluates independent security and service-health observations | Close, continue investigation, invoke authorized recovery or escalate |
| Learn | Publisher records sanitized timeline, evidence, actual impact and remaining gaps | Refresh affected pages. Propose runbook improvements for review |

**Per-action approval** — Prompt for every response action by default. Routine mapping and evidence refresh use collector grants. Responders can explicitly select individual actions for automatic execution within one incident series. Show each target, order, conditions, expiry and recovery. Bind each approval to its step and series digest. Pause on an unapproved step, failed verification, changed target or expired permission. Allow cancellation of remaining steps. Newly added steps require approval. Additional sign-offs below are proposed organizational policy.

**Do not conflate incident severity, confidence and action risk.** A severe alert may justify faster escalation. It cannot establish target identity or lower the risk of a change.

#### Incident lifecycle and notifications

Each incident has an environment, stable ID, lead, current assignee, severity, status, next review time and linked alerts. Keep the incident lifecycle separate from individual action outcomes. Record every transition with actor, time, reason and supporting evidence.

| Stage | Required behavior |
|---|---|
| Open and investigate | Assign a responder or place the incident in the environment's unassigned queue. Track acknowledgements, evidence gaps, scope and next checks. |
| Escalate or hand over | Route missed acknowledgements or material increases in impact to the designated lead. Include current findings, uncertainties, pending decisions, active effects and recovery deadlines. Preserve responsibility until the recipient accepts. |
| Contain and recover | Record independent evidence of containment and service health. Track remaining risks, owners and due dates through recovery. |
| Resolve and review | Record disposition, supporting evidence and remaining follow-ups. Require verified recovery or explicit transfer of outstanding obligations to an accountable owner. Allow a documented false-positive disposition. Save a review with timeline, actual impact, decisions, lessons and assigned follow-ups. |
| Reopen | Link material new evidence or recurrence to the existing incident. Preserve earlier conclusions, review and receipts. Reassess current authority and conditions before any new action. |

Send approval requests to eligible approvers, significant changes and failed collections to affected owners, and assignment, escalation and overdue recovery notices to the responsible on-call team. Use environment-specific routes, acknowledgement deadlines and fallback recipients. Provide an in-app inbox and configurable external delivery. Send a minimal summary and a link that checks current access when opened. Acknowledging a message never authorizes a change.

Deduplicate by event, recipient and channel. Record attempts, acknowledgements and failures. Retry transient failures with a limit, surface failed deliveries and escalate missed deadlines. An independent monitor must still alert the designated owner when Dartex is offline during a recovery deadline.

#### Map attack and historical analysis

Open [Map attack](ATTACK-MAP.md) from an incident, host, service, app or user. Use a single authorized revision for each comparison. State assumptions, evidence age, coverage gaps and the limits of each conclusion.

| View | Responder question | Result |
|---|---|---|
| Potential impact · V1 | What could the assumed access affect? | Direct consequences and a supported second step, with prerequisites and evidence. Keep hypothetical effects separate from recorded events. |
| Access review · V1 | Who has access to this resource? | Reverse lookup of authorized people, workloads and services, with effective grants, scope, provenance and uncertainty. |
| Dependency impact · V1 | What would suffer if this resource failed? | Affected consumers, processes, customer groups, data categories, fallbacks and unknowns. |
| Mitigation preview · V1.1 | What changes if we apply this control? | Compare the original snapshot with a hypothetical copy. Explain reduced and remaining exposure, disruption to legitimate activity and assumptions. |

V1 action cards still show the intended change, expected impact and recovery plan. V1.1 adds what-if computation without modifying the published graph, contacting targets, approving a plan or invoking an executor.

**Historical replay · V1.1** — Select an incident or UTC time and an authorized scope. Reconstruct the environment using identity and relationship validity intervals, dated observations, deployment revisions and action receipts. Distinguish what Dartex knew then from a reconstruction that incorporates later evidence. Show the selected time, knowledge cutoff, source revisions, rule version and gaps caused by missing or expired evidence. Compare the reconstruction with the current map. Enforce current access throughout. Replay cannot restore a permission, run an operation or authorize a present-day change.

#### Suggested risk and approval policy

| Tier | Operational effect | Development | Production |
|---|---|---|---|
| R0 · Observe | Bounded, approved read-only check | Automatic within scope | Automatic within scope |
| R1 · Limited | Reversible change to a single known noncritical workload | One responder | One eligible responder |
| R2 · Disruptive | Service interruption, shared access change or lost work possible | Service owner | Responder and independent service owner |
| R3 · Critical | Broad outage, shared identity infrastructure or irreversible impact | Incident lead and owner | Manual incident procedure, outside Quick Response |

Take the highest applicable tier from plugin minimum, environment policy and observed impact. Raise for sharing, business criticality, irreversible effects or uncertain recovery. Block state changes when target identity, authority or material dependencies remain unresolved. Development access to a shared production resource triggers production controls.

#### What an action must specify

- **Applicability** — Stable target, environment, required facts and maximum age, supported versions, controller, permission and exclusions.
- **Proposed change** — Exact before and after, execution method, affected consumers, benefit, limits, alternative and estimated interruption.
- **Controls** — Risk floor and reasons, policy version, eligible approvers, deadline, change duration and concurrency lock.
- **Outcome** — Security success signal, service health signal, observation window, stop conditions, recovery steps and any irreversible effects.

Freeze the selected action, parameters, target IDs, relevant fact versions, executor digest, policy and expiry into one plan digest. Show the human the same values. Approval applies only to that digest. Recheck live state immediately before applying. A changed target or relevant precondition cancels approval. Unrelated wiki edits should not.

Claim an execution once using a unique operation ID and target lock. After a timeout, reconcile actual state before retrying. Record unknown outcomes explicitly. A temporary action needs a durable expiry job, an owner and an independent overdue alert. Recovery is automatic only when explicitly included in the approval and still safe. Never overwrite intervening operator changes.

#### Chat reports and full mitigation checklists

Offer two chat controls, **Report attack flow** and **List all mitigations**. Either can run alone or together. For example, “Show how INC-82 unfolded, what we’ve already done and everything we can still do.” Use the selected incident or a specified environment, resource and time window. Show the scope before presenting results. If several incidents match, ask the responder to select one.

The response orchestrator delegates timeline reconstruction, evidence review and mitigation matching. Reuse authorized observations, timestamped activity samples, alert records, wiki revisions and response receipts. Request additional checks through normal collector permissions. Return a partial report immediately when evidence is incomplete.

**Attack flow report**

1. Summarize the earliest observed event, affected identities, hosts, services and applications, current containment status and confirmed impact. Distinguish potential exposure from demonstrated impact.
2. Show a UTC timeline with event IDs, actor, source, destination, activity, outcome and evidence links. Mark defender actions separately and show their verified effects. Preserve ordering uncertainty when clocks disagree.
3. Connect events using corroborating identifiers such as an authenticated session or request ID. Label each connection confirmed, inferred or disputed and explain why. Timestamp proximity, a shared account or a dependency alone cannot prove causality.
4. Compare activity with the pre-incident baseline. Show missing intervals, unverified branches, alternative explanations and the next check that could resolve each important gap.
5. Offer **View in graph** to highlight observed activity, distinguish inferred links and keep background dependencies visually separate. Selecting an event opens the supporting evidence.

**Full mitigation checklist**

Start with a short recommended sequence, then show every relevant option known within the report scope. Group by investigation and evidence preservation, containment, remediation, recovery and recurrence prevention. Include controls on upstream systems, manual procedures, alternatives, blocked actions and completed work. Mark mutually exclusive options and explain why an option was deferred. Report missing plugin or evidence coverage explicitly.

Each row links to an event, affected resource or unresolved risk. Include the intended effect, responsible controller and owner, prerequisites, dependencies, risk tier, likely disruption, approval requirements, verification, reversibility and current status. Deduplicate identical changes while retaining all linked risks. Flag events with no known mitigation and risks left after the recommended sequence.

Report generation is read-only. Responders can select individual steps to preview a Quick Response. Recheck live state and apply normal approval and revert policies. Saving a report preserves the timestamped Markdown snapshot under the incident’s reports directory with scope, evidence IDs and wiki revision. Refreshing creates a new revision and highlights new events, revised conclusions and remaining actions. Recheck access before displaying any saved report.

#### Reverting a response on request

A responder can select **Revert** from history or ask in chat, for example “Undo the changes from INC-82.” Both open the same preview. If several actions match, show them individually with their current effects. A chat request does not itself approve execution.

1. **Before applying** record the affected fields, sanitized prior values, expected result, target identity, controller revision and recovery procedure. Label each action reversible, compensating only or irreversible before approval. If safe restoration requires unavailable data, downgrade its reversibility.
2. **Preview** compare current state with the recorded result. Show the exact proposed restoration, affected consumers, active threat and risks of reopening access. Mark already-restored fields as no-ops. Block conflicting changes and unknown outcomes for reconciliation.
3. **Select** one action or a series. Reverse completed steps in dependency-safe order. Warn about dependent steps and block unsafe partial reversals. Show manual alternatives for irreversible effects.
4. **Approve and apply** through the normal action policy. Authorize each inverse operation explicitly or through a valid preapproved recovery step. Use the same lock and operation identity for manual and scheduled restoration of the same effect. Recheck conditions after acquiring the lock.
5. **Verify** restored state and service health independently. Link the new receipt to the original. Record restored, partially restored, blocked or failed outcomes, refresh the wiki and leave unresolved steps visible. Preserve the original audit history.

### 8. Worked Quick Response · fictional incident INC-82

**09:03 UTC** — Monitoring reports a successful login by report-reader from an unusual client to db-01 on TCP 5432. The production monitoring integration provides machine ID h81. Development has the same hostname and role name.

**First brief** — The production host runs orders-pg. The role belongs to the orders PostgreSQL cluster. A scheduled reporting job uses it. Checkout uses a different role on the same database. The login is unusual. Compromise remains unconfirmed. Evidence links point to the alert, host binding, role metadata and deployment declarations.

**Baseline check** — Compare the alert with timestamped samples for the reporting role. Show the usual client and time window with links to observations. If overnight logs are missing, report incomplete coverage.

**Missing fact** — The latest mapping could not determine whether another app shares report-reader. Dartex shows the options immediately, with login suspension blocked. A targeted check refreshes approved session metadata and the deployment registry. The owner confirms the reporting job is the sole intended consumer. Current sessions alone could not establish that.

**Impact review** — The responder compares the last pre-alert revision with the current map. Access review shows which assignments are supported by evidence. A missing overnight sample remains a coverage gap. If the database goes offline, checkout and reporting could both suffer. Delaying only the reporting job affects report delivery. The shared database alone establishes neither checkout access nor customer data exposure.

| Option | Benefit and limit | Cost and decision |
|---|---|---|
| R0 · Refresh activity | Confirms whether the unusual session persists | No containment. Run within collection limits |
| R1 · Pause the reporting schedule | Prevents the legitimate job from retrying during investigation | Reports delayed. Does not stop the unusual client. Useful only as a supporting step |
| R2 · Suspend direct login for the role | Prevents subsequent direct sign-ins across the PostgreSQL cluster | Reporting reconnects fail. Existing sessions remain. Requires two approvers |
| R2 · End the identified session | Interrupts current activity | In-flight work may be lost and the client may reconnect. Separate approval and fresh session identity required |
| R3 · Isolate the host | Broad containment if host compromise is confirmed | Checkout may fail. Escalate to the incident lead |

**Example approval card**

> **Suspend direct login for report-reader on prod/orders-pg for 15 minutes.**  
> Controller: PostgreSQL role management. Change the verified role’s login attribute from enabled to disabled. Scope includes all databases in this cluster.  
> **R2** · Reporting may miss a run. Checkout is expected to remain healthy based on its separate role. No existing connection will be terminated.  
> **Preflight** · Confirm cluster and role IDs, current login flag, controller ownership and consumer evidence. Approval expires in five minutes.  
> **Verify** · Re-read the flag, check new successful logins and existing activity separately, monitor checkout errors. Escalate immediately if suspicious activity continues.  
> **Recovery** · At expiry restore the prior flag only if the approved recovery conditions hold, no other changes intervened and the incident lead has cleared restoration. Otherwise page the owner and keep the incident open.  
> **Choices** · Approve this change / request more evidence / decline.

A successful change receipt means the flag changed. The incident stays open until the responder verifies containment. If the alert instead describes only failed attempts, the recommendation may remain R0.

**Example chat report** — “At 09:03 UTC, monitoring recorded a successful report-reader login from an unusual client to orders-pg. The alert identifies the production host. We have no evidence yet of data access or movement to checkout. Checkout shares the database. Its involvement remains unconfirmed.”

The checklist links the login to session verification, possible suspension of new logins and a separate decision about ending any confirmed active session. It lists the reporting job pause as supporting work, flags host isolation as deferred, and includes owner review, restoration and follow-up monitoring. Each item links back to its risk and evidence.

**Requested revert** — After clearing the threat, the responder asks to restore report-reader before expiry. Dartex checks the same role is still disabled by this action and previews restoring its prior login flag. If another operator imposed a separate block, stop for review. Once verified, mark scheduled recovery satisfied. A terminated database session cannot be recreated and remains listed as irreversible.

### 9. PocketBase and consistency

**Markdown is the durable knowledge format. PocketBase stores operational records and the protected files for each wiki revision.** Store the full human-readable incident narrative in Markdown as well. Keep authorization records and execution receipts independent of editable narrative.

| Collections | Key fields or constraints |
|---|---|
| environments, memberships, runners | Environment ID, wiki root, user role, runner binding, capabilities, policy version |
| plugin_releases, action_releases | Unique ID and digest, schema version, signer, enabled scope, risk floor |
| plugin_settings | Durable global switch and per-plugin selections keyed by plugin ID. Record configuration generation, actor and time for dispatch checks and audit. |
| collector_grants, saved_plugins | Version, host set, environment, actor, expiry, revocation and independent storage choice |
| changes, mitigation_links, query_definitions | Rebuildable indexes of controller pages, affected resources, scenarios and live checks |
| action_series, series_steps | Incident, ordered plan digests, individual approvals, conditions, expiry and cancellation |
| runs, tasks | Flow, parent run, target, question, deduplication key, state, lease, attempts, deadline |
| wiki_revisions, entities, aliases, edges, facts | Rebuildable projection with environment, stable IDs, validity windows, revision and Markdown anchors |
| business_links, owner_declarations, fact_changes | Rebuildable indexes of business relationships, versioned declarations and differences between published revisions. Retain effective, observation and publication times where known. |
| coverage_gaps | Environment, question, subject, evidence state, affected decisions, assignment, next check and resolution evidence. Rebuild factual status from the wiki and retain workflow history in PocketBase. |
| alerts, incidents | Unique environment and upstream event ID, event time, status, assigned responder, wiki revision |
| incident_events, follow_ups | Transitions, disposition, lead, handover acknowledgement, prior review, owner, deadline and evidence links |
| notifications, delivery_attempts | Scoped event, recipient, channel, deduplication key, acknowledgement, deadline and delivery state |
| execution_controls | Durable installation stop state, change sequence, operator, reason, time and audit reference. A restored snapshot alone cannot authorize resumption. |
| plans, approvals | Immutable plan digest, required roles, actor, decision, expiry, unique actor per plan |
| incident_reports, report_links | Rebuildable Markdown snapshot index, incident, scope, revision, event links and mitigation references |
| conversations, messages | Environment, participants, incident context, sanitized text and revision citations |
| recovery_steps | Original execution, effect ID, safe before/after fields, dependencies, expiry, approval, outcome and linked revert receipt |
| executions, audit_events | Unique operation ID, target lock, state, before/after references, verification, recovery deadline and receipt |

Index aliases by environment, authority, value and event time. Index relationships in both directions. Resolve exact identifiers before semantic retrieval. Load only the relevant pages and evidence into each agent’s context. Start without a vector store.

Use server-side transitions with transactional checks for approval quorum and execution claims. Restrict direct collection writes. Check environment membership on each read, relation and export. Keep superuser credentials away from agents, clients and runners. Export audit events to a separately protected append-only destination.

**Recovery** — Maintain versioned migrations and tested backups of PocketBase and wiki revisions. Rebuild indexes from Markdown after restore. Reconcile open jobs with runner receipts before resuming. Never reconstruct approvals from wiki text. If operational history is uncertain, suspend execution and require fresh review.

**Production constraint** — PocketBase documents pre-1.0 compatibility and migration risks for critical use. Pin the version, test upgrades and restores, measure queue contention and keep an independent manual response path. Make production execution conditional on a successful failure drill and explicit acceptance of availability requirements.

### 10. Implementation sequence and acceptance criteria

Most behavioral coverage comes from [end-to-end tests](TESTING.md) through the deployed application. Maintain a versioned synthetic company with production, development and shared systems. Recreate it in isolation for each run and compare the observed results to independently authored expectations. Use a small set of unit tests for critical deterministic rules.

| Milestone | Deliverable | Exit test |
|---|---|---|
| 1 · Contract first | Synthetic company, independent expected outcomes, page templates, evidence and business relationships, action definition, alert example and threat model | Trace INC-82 from alert to evidence and back. Identify expected impact, prohibited conclusions and missing information. |
| 2 · Mapping | Eight initial plugins, container lab, global and individual plugin controls, cross-host access links, baselines, wiki, graph, change detection, corrections and coverage | Verify every plugin through the lab matrix. Map and revoke a cross-host grant, replace an ephemeral worker and pause all or one plugin. Remapping preserves corrections and flags conflicts without duplicate change notices. |
| 3 · Advisory response | Scoped alert resolution, evidence refresh, Map attack, risk comparison, reports, checklists, incident lifecycle and notifications | Identify impact and access without crossing environments. Reject unsupported model claims. Hand over, resolve and reopen an incident with history intact. |
| 4 · Development execution | One reversible action, approvals, executor, independent verification, expiry, revert and emergency stop | Resolve competing incidents, expired approvals, replay, target drift, crash after apply and unsafe restoration. Verify that stopping dispatch preserves investigation. |
| 5 · Production pilot | Read-only mapping and shadow response alongside current practice | Measure response time, coverage, missed dependencies and responder agreement. Pass isolation, secret-canary, long-running, backup, outage and recovery drills before enabling a narrow action. |
| V1.1 · Simulation and replay | What-if comparison and incident-time reconstruction | A simulated control shows residual impact with no target calls. Late evidence and expired samples are handled explicitly during replay. |

**Additional acceptance tests** — Run the same fixture through each initial adapter. Confirm equivalent facts, secret presence without values, no source access, retained event timestamps and an explicit gap for missing samples. Verify a saved plugin cannot run without permission. Check both directions of the load balancer links. Approve only steps one and three of a series and verify it pauses before step two.

**Suggested first executable action** — Pause and resume one noncritical development reporting job through its existing scheduler. This tests approvals, drift, expiry and recovery with a small impact. Keep database role changes advisory until consumer mapping is reliable.

**Measure** time to first useful brief and verified containment separately, percentage of services with owners and fresh auth evidence, unresolved identity rate, plugin follow-up yield, incorrect target proposals, change failures and overdue recoveries. Treat any secret escape, cross-environment disclosure or unauthorized execution as a release blocker.

**Report acceptance tests** — Replay INC-82 with missing logs, duplicated alerts and an unrelated checkout event. Verify that the report preserves uncertainty, avoids duplicate changes and distinguishes an affected dependency from observed activity. Confirm blocked and manual options remain visible, refresh preserves prior conclusions and generating a report never executes a change.

**Deployment and UI acceptance tests** — Recreate the container with the same mount and verify wiki history, indexing, approvals and outstanding recovery jobs. Deny unauthorized access through raw pages, chat citations, revision history and graph expansion. Test a manual revert racing expiry, a changed controller, an irreversible step and partial series failure. Confirm that a second revert has no additional effect.

**Decisions for the first deployment**

1. Which inventory and deployment system can supply stable host, app and owner IDs?
2. Which management channel can run read-only scripts and separately authorize changes?
3. Which alert source supplies event-time resource IDs, and which directory owns responder roles?
4. Which metadata can reach the selected model, and how long should evidence and incident records remain available?
5. What service interruptions can each team approve, and who takes over if Dartex is offline?
6. Who maintains business impact declarations, receives escalations and monitors recovery deadlines independently?
7. Who can stop and resume dispatch, and how does the management system enforce a stop during a Dartex outage?

### Design references

- [PocketBase Go extension](https://pocketbase.io/docs/go-overview/) and [authenticated routes](https://pocketbase.io/docs/go-routing/) for the single executable and private wiki endpoint.

- [PocketBase introduction](https://pocketbase.io/docs/), [API rules](https://pocketbase.io/docs/api-rules-and-filters/) and [production operations](https://pocketbase.io/docs/going-to-production/) for versioning, authorization and backup considerations.
- [Agent Skills specification](https://agentskills.io/specification) for the skill directory convention. The manifest, policy and execution contracts are Dartex design choices.
- [OWASP Logging Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Logging_Cheat_Sheet.html) for sensitive data exclusions and log handling.
- [PostgreSQL ALTER ROLE](https://www.postgresql.org/docs/current/sql-alterrole.html) and [role attributes](https://www.postgresql.org/docs/current/role-attributes.html) for the direct-login example.

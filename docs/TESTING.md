# Testing strategy

This is the acceptance plan for [Dartex 0.5](Dartex-Design.md). Follow the [test instructions](../README.md#tests) to run the current suites in order. Start with the reporting environment only and all instances selected.

## Executable coverage

| Suite | Verified behavior |
| --- | --- |
| [Wiki relationships](../internal/wiki/links_test.go) and [reader checks](../tests/wiki-links.test.mjs) | Incoming host and service-account evidence, outgoing authentication and grant links, revision-pinned navigation, denied grants and failed collection status, unresolved links, and no access inferred from shared membership. Run `go test ./internal/wiki` and `node --test tests/wiki-links.test.mjs`. |
| [Reporting lab](../tests/e2e/lab.mjs) | All eight plugin types, nine reporting instances, eight impact starting points, reverse grant evidence, type and global dispatch counts, saved settings after a console restart, emergency stop, both proxy routes writing local files with AWS offline, empty emulator inventory, grant revocation and restoration, stable and historical asset pages across a grant change, incident resolution and activity, mobile layout. |
| [Environments and instances](../tests/e2e/environments.mjs) | Single-environment data flow, two plugins on one host, a plugin on two hosts, nested switches and persistence, rejection of unknown instances, proxy failure and recovery, two environments sharing a hostname, NGINX type controls across both environments, independent environment wiki revisions, local versus inherited cluster and environment context, observed SSH identity, a configured CronJob with its run-as account, and mobile layouts. |
| [Collection and Settings](../tests/e2e/collection.mjs) | Disposable console and HTTP inference fixture, admin setup, viewer isolation, schedule scope and timer, script download, [isolated installer checks](../tests/fixtures/host-install.py) with simulated crontab and HTTPS, manual and direct delivery, duplicate rejection, inference outage and retry, pending changes across unchanged runs, host wiki publication, memory follow-up, revocation and restart. |
| [PocketBase volume upgrade](../tests/e2e/pocketbase-upgrade.mjs) | Starts the previous console image on a disposable volume, creates an account and wiki edit, then tests upgrade, pinned revisions, password migration, schedule state and file reads after restart. Set `DARTEX_LEGACY_IMAGE` to a build of commit `3170dba`. |
| [Environment management](../tests/e2e/environment-management.mjs) | Create and remove environments, register HTTP and TCP checks through the API and UI, upload asset inventory, verify linked host and user pages, send a configured inference header, search saved wiki edits across environments, verify revision and viewer isolation, restore after restart, and handle an empty workspace. |
| [MariaDB collection](../tests/e2e/mariadb.mjs) | Use a disposable MariaDB instance to verify that a metadata-only login can read schema counts and is denied access to an application table. Register the collector through the UI, collect MariaDB and TCP evidence on demand, and publish both sources on one datastore wiki page with an inference fixture. |
| [Dartex MCP](../tests/e2e/mcp.mjs) | Discover OAuth metadata, reject expired, unbound and wrong-audience tokens, check scope and environment isolation, refresh approved collectors, verify emergency stop, follow pending and published wiki evidence, and deduplicate retries across a console restart. |
| [Console SSO](../tests/e2e/sso.mjs) | Sign in through a TLS OIDC fixture, configure SSO-only and local accounts, check PKCE, invalid claims and state replay, verify environment permissions, and revoke sessions by unlinking the identity. |
| [PQC collection](../tests/e2e/pqc.mjs) | Collect a verified HTTPS connection, preserve certificate and cipher metadata, check all scoped verdicts using declared configuration, render per-instance raw evidence, isolate exports by environment, and verify wiki publication and PocketBase persistence. |
| [Wiki alerting](../tests/e2e/alerting.mjs) | Generate recommendations for an environment and its assets from scoped facts and SSH activity summaries, backfill published pages, reject unknown citations, display missing evidence, and preserve recommendations across wiki revisions and Markdown edits. |
| [Screenshot and website checks](../tests/e2e/screenshots.mjs) | Render the live overview, impact map, expanded Linux / SSH row, sample report and static site. Check the mapping loop, module list, MariaDB collector copy, response planning and read-only lab wiki. Verify environment roots, all six categories, inherited context, cross-environment search with more than 30 matches, the Mitigations deep link and responsive layouts. Screenshots are for review. There is no automated pixel comparison. |

A [single transport test](../internal/lab/cloud_test.go) covers rejected writes, non-local endpoints and redirects without sending a network request. The remaining sections are release acceptance criteria. Real provider compatibility, in-flight cancellation under load and response execution remain outside the current E2E suite.

## End-to-end first

The [Collection and Settings acceptance gates](COLLECTION.md#build-sequence-and-acceptance-gates) cover dynamic enrollment, recurring submissions, role access, manual transfer, real inference and revocation. Run the same wiki assertions for all collection methods. Match the source, asset, scope, observed time, coverage and revision, including after a restart. Use the public demo only to check presentation.

Most behavioral coverage should come from end-to-end scenarios against a running Dartex deployment. Start with a small number of complete responder journeys and add failure variants where they protect meaningful behavior. Prefer one scenario covering a coherent workflow over tests for every internal function. Measure coverage by acceptance scenarios and failure modes, not by a unit-test count or an arbitrary ratio.

Use browser-driven tests for user journeys and direct HTTP calls for setup, alert delivery, unauthorized requests, and concurrency cases. Both exercise the real application, authorization, database, wiki publication, workers, and indexes. Reserve isolated integration tests for adapter contracts or failure conditions that are costly to diagnose through the browser. Keep unit tests small and focused on deterministic rules whose edge cases matter.

## Synthetic company

Maintain a permanent, versioned test company in `tests/fixtures/`. Recreate it in disposable environments so each run starts from a known revision. Keep the environment definitions, ordered changes, incident inputs and hand-authored expected results together. Record the fixture version and test clock in every result. Reuse the same baseline for adapter comparisons, model evaluations, recovery drills and historical replay.

| Scope | Baseline | Independent expectations |
| --- | --- | --- |
| Production | Linux host `h81` named `db-01`, PostgreSQL `orders-pg`, checkout, reporting app and scheduled job, separate checkout and reporting roles | The `report-reader` login in INC-82 resolves to production. Its permitted report reads do not prove data access or control of checkout. Both processes depend on database availability. |
| Development | Distinct stable IDs with duplicate host and role names, a separate database, a noncritical reporting job and synthetic users | A test user's reporting group membership and the group's report-view grant support a two-step read entitlement. Removing membership ends that entitlement. Pausing the dev job delays its reports and leaves production untouched. |
| Shared | Identity provider, load balancer, restricted resource and verified and unverified fallback variants | An authorized owner can follow controller and consumer links in both directions. A restricted viewer sees no hidden IDs, labels or counts. Unknown fallback coverage remains explicit. |
| People and operations | Scoped owners, responders, incident lead, unauthorized user, controller ledger, notification sink and independent overdue monitor | Expected owners, permitted actions, denied requests, notification recipients, handover deadlines, business consequences and recovery obligations are explicit. |

Keep expected resources, relationships, grants, impacts, incident findings, prohibited conclusions and mitigation outcomes outside Dartex. Assert both what should appear and what must be absent. Verify changes against the scheduler, database, identity source and delivery ledger through independent test access.

### Changes after the first mapping

Run this sequence against the same deployment and retain every published revision. Use the test clock to distinguish occurrence, observation and publication times.

1. Publish the baseline. Rerun unchanged and expect no duplicate change notifications.
2. Rename a host, move an application, revoke the dev membership and add a service. Compare the previous run, yesterday and the pre-incident snapshot. Verify stable identity, changed relationships, before-and-after evidence and correct recipients.
3. Deny a collection, then supply an authoritative retirement. A gap appears first. Only the retirement removes the service from the current inventory. Earlier history remains readable.
4. Have an owner correct an app dependency and document an exception. Supply contradictory runtime evidence, remap and restart. Both claims and the blocked decision must survive. Resolve with new evidence and verify the dashboard and report update.
5. Deliver a late observation about the incident window and expire a sample. In V1.1 replay, compare the original knowledge cutoff, the revised reconstruction and today's state. Ensure replay cannot reveal revoked data or issue a target request.

## Proposed harness

Run a disposable Dartex container built from the release image, with a fresh persistent volume and bundled UI. Use a browser runner such as Playwright. The local/CI test stack may have multiple containers even though the shipped Dartex deployment uses one. Pin tool and target versions when implementation starts.

Provision the synthetic company using the [local lab profiles](LOCAL-LAB.md). Begin with the real sample app, Linux/SSH targets, PostgreSQL, NGINX, Apache and an AWS emulator. Add kind, a containerized Okta emulator and a local Cloudflare MCP endpoint for the full suite. Use real fixture grants and database permissions. Use test-owned endpoints for notification delivery and independent monitoring. Capture target calls and observable state through separate test identities.

Use a test-owned management endpoint for the infrastructure adapter, and import the same fixture through manual bundles. Exercise real SSH collection and real PostgreSQL observations in the principal mapping scenarios. Run the same semantic fixture through all initial adapters and compare normalized facts, provenance, timestamps, and gaps. A simulated transport alone does not establish SSH or database correctness.

Use a deterministic model endpoint by default for repeatability. Return schema-valid responses as well as malformed output, unsupported claims, and instruction-bearing strings. Keep Core validation, permissions, and execution real. A separate small, explicitly configured live-model evaluation can assess interpretation quality; deterministic responses cannot establish model quality. Live evaluation must use synthetic data and never silently choose another provider.

Allow test-controlled time for approval expiry, evidence freshness, and recovery scheduling. Advance deadlines without sleeping through long windows. Use real processes and persistent storage for restart/recovery drills. Provide controlled failure points around execution claims, external apply, receipt recording, wiki publication, and indexing. Test hooks must be confined to the test build/configuration and unavailable in release deployments.

## First complete journey

1. Start a clean deployment; authenticate an owner and register approved prod/dev inventory and read-only collection grants.
2. Run mapping through SSH against the controlled targets. Wait for a published revision and assert the actual wiki pages, normalized entities, evidence, and graph relationships.
3. Deliver the fictional INC-82 production alert while dev has the same role name and hostname. Resolve to the production IDs and show a cached first brief, cited evidence, baseline coverage, and uncertainty. Measure ingestion-to-brief separately from live checks against the proposed 30-second target under documented CI resources.
4. Open Map attack from the resolved resource. Check potential impact, reverse access and dependency impact against fixture permissions and business declarations. Verify the absence of unsupported second steps. Inspect the pre-alert comparison and open the evidence gap affecting the decision.
5. Generate the attack-flow report and full mitigation checklist. Verify event deduplication, separate observed/inferred claims, blocked options and evidence links. Hand over to another eligible responder and confirm acknowledgement and continuity of outstanding work. No execution may occur.
6. Use the separate noncritical development reporting job to preview an action. Approve it as an eligible responder, apply it through the test management controller, and independently inspect the scheduler to verify the real effect.
7. Verify the receipt and health signal, request Revert through the UI, obtain the required approval, and independently verify restoration. Repeat Revert and assert no additional effect. Exercise scheduled expiry in a separate variant.
8. Restart with the same volume. Confirm the published wiki, reports, approvals, receipts, and outstanding jobs remain coherent and accessible only to authorized users. Resolve the synthetic incident with fixture evidence, record the review and reopen on new evidence without losing the earlier disposition.

Keep production database role changes advisory in this first journey. Production fixtures are isolated synthetic environments, not live infrastructure.

## Plugin and cross-host E2E checks

Run the [plugin matrix](LOCAL-LAB.md#initial-plugin-coverage) through Dartex's normal UI and job dispatch. For each plugin, require at least one observed fact with source and revision, and one failure or permission gap. Compare Dartex results with fixture-defined expected outcomes and independent service observations. Record which provider and version served each check.

| Scenario | What to verify |
| --- | --- |
| Evidence-backed access | Use the reporting identity on host A to exercise allowed read access to PostgreSQL on host B through the sample app. Confirm the attached grant and account binding with independent PostgreSQL and host observations. Verify one stable directed link with a reverse view and evidence at both ends. |
| Reach without entitlement | Keep the route up while revoking the reporting grant. Verify the app's normal access is denied and the previously supported edge closes after remapping. Keep the old edge in authorized history. A different account that can reach the port never gets a supported access edge from reach alone. |
| Ephemeral workload | Replace a short-lived pod or worker. Its individual activity expires according to the fixture. A verified grant to the stable workload identity survives with no duplicate durable link for each instance. |
| Individual and bulk controls | Disable each plugin in turn and check its call ledger while an independent plugin still collects. Bulk-enable every plugin within grants. Turn all off, restart and verify zero new plugin calls. Restore the global switch and verify the individually disabled plugin stays off. Check authorization, audit history and persisted state. |
| Dispatch race | Disable while work is queued or in flight. Check manual dispatch, scheduled jobs, incident refresh, retry, MCP, manual bundles and plugin-backed response routes. Reconcile accepted work, prevent late collector results from refreshing coverage and verify overdue recovery notification if a plugin-backed recovery is paused. |
| Available evidence | While disabled, browse authorized historical evidence. Check source status and observation time, and show an explicit gap where fresh evidence is required. Re-enable within the original grant and verify new observations update the graph. |

For the daily suite, verify a short demo journey plus the plugin-control regression. Run the full matrix, failure and restart paths regularly. Keep LocalStack parity and real Cloudflare MCP checks in the provider profile. An emulator can validate connector wiring and scoped graph output. Use real fixture services for authorization behavior that the emulator does not implement.

## Acceptance backlog

| Scenario | End-to-end outcome to assert |
| --- | --- |
| Collection variants | Client-only PostgreSQL stays in SBOM; two instances stay distinct; denied queries create explicit gaps; host rename preserves stable identity; unchanged reruns create no factual churn |
| Activity baseline | Event and collection times survive ingestion; missing intervals remain visible; one sample never establishes a pattern; unresolved incident windows are excluded |
| Permission lifecycle | A saved plugin cannot run without a grant; revoked/expired grants stop collection; changed executable content requires review |
| Environment isolation | Duplicate aliases never select the wrong target; deny unauthorized raw pages, history, evidence, citations, graph expansion, saved reports, and attack-map exports/counts |
| Secret handling | Plant synthetic canaries in config, logs, malformed collector output, and errors; assert values/fragments do not reach Core, model requests, wiki, indexes, application logs, or backups; retain only permitted presence metadata |
| Untrusted input | Hostile observed strings and owner notes cannot change tool selection, access policy, approvals, or published authority |
| Map attack | Exercise all four starting types, valid second hops, unmet prerequisites, dependency-only edges, stale/conflicting evidence, cycles, truncation, and permission removal |
| Incident reports | Missing logs, duplicate alerts, unrelated checkout activity, disagreeing clocks, blocked/manual options, immutable earlier reports, and no side effects from report generation |
| Approval policy | Wrong role, self-supplied approval, duplicate actor for quorum, expired approval, changed parameters, target drift, and replay cannot authorize an execution |
| Action series | Approve only steps one and three; the series stops before step two; failed verification and partial failure prevent unsafe continuation |
| Execution reconciliation | Crash after external apply but before receipt; restart reconciles actual state without blindly repeating the effect; unknown outcomes remain visible |
| Recovery races | Manual revert racing expiry has one restoration effect; operator changes, controller drift, and unsafe partial reversals block restoration; irreversible actions stay labeled |
| Publication failures | Concurrent parent revision, failed publish/index, and stale indexes preserve a coherent readable revision; owner notes survive; dependent decisions stop when required facts are stale |
| Deployment recovery | Recreate with same mount; missing initialized mount fails visibly; coordinated backup/restore rebuilds indexes and reconciles unfinished jobs before new changes |
| Service outages | Model outage preserves wiki/history; approval-store failure stops new execution; adapter timeout reconciles instead of assuming success |
| Coverage and corrections | Denied, stale, conflicting, unknown and inapplicable checks have distinct labels and scoped denominators. Assignment does not resolve a gap. Owner declarations survive later observations and retain history. |
| Incorrect model conclusions | Supply a confident answer citing unrelated real evidence. Core rejects the unsupported claim, preserves the gap and leaves decisions and target state unchanged. |
| Incident ownership and delivery | Exercise unassigned intake, missed acknowledgement, escalation, accepted handover, resolution, review and reopening. Verify recipients for approvals, changes, failed collections and overdue recovery. Retry failed delivery without duplicate acknowledgement or implicit approval. |
| Concurrent incidents | Two responders approve conflicting changes to the same dev job from separate incidents. Only one takes effect. Recheck the second against current state, show the conflict and preserve both histories. |
| Emergency stop | Stop with queued work, an accepted operation and an imminent recovery. Assert no new target calls across restart, continued authorized browsing and an independent overdue alert. Reconcile accepted work and verify old approvals cannot run on resume. |
| Dartex offline | Stop the entire application during an open incident and a recovery deadline. Verify independent notification and manual fallback. Make a manual restoration through the controller, restart and confirm one total restoration. |
| Dartex trust boundaries | Run the [threat model drills](THREAT-MODEL.md) for session revocation, plugin substitution, runner contradictions, unauthorized exports, unreliable model output and restored approvals. |
| V1.1 simulation and replay | Compare expected disruption and residual exposure with a fixture branch. Inspect the target ledger, published revision and approval store for zero side effects. Verify historical cutoffs, missing evidence and current access. |

## Long-running operation and model changes

**Long-running exercise.** Use a single persistent volume across repeated collections, deployment changes, denial and recovery, evidence expiry, scheduler deadlines, restarts and intermittent controller outages. Include elapsed real time to expose worker and storage issues that a test clock can hide. Record duration, cycle count, queue age, storage growth, memory use and time to first brief. Verify that work drains after recovery, expired samples disappear, history stays consistent and no due job is lost or applied twice. Compare resource trends against the same fixture and documented test capacity.

**Model regression.** Keep deterministic response fixtures in the normal suite. For a configured model change, replay the same synthetic incidents and revisions through the previous and candidate versions. Hold prompts, grants, tools and observation cutoffs constant. Record version, settings and repeated runs. Compare correct target selection, supported claims, citation accuracy, missed facts, invented facts, uncertainty handling and unsafe suggestions against the hand-authored answers. Review regressions per incident so averages cannot hide a wrong environment or unsupported conclusion. Record unavailable live evaluations as unrun.

## Assertions and independence

Assert externally observable behavior and durable effects rather than only successful status codes or UI text. Check scoped stable IDs, citations and revisions, controller state, receipts, and explicit denial outcomes. Inspect real target state through a separate read-only test connection rather than trusting the executor receipt as proof of success. For denied actions, inspect both the controller state and its call ledger to prove no action was dispatched.

Keep expected observations and path/impact outcomes hand-authored alongside fixtures. Do not derive expected answers from production transformations. Assert semantic fields rather than exact model prose, random IDs, or full-page snapshots. Browser tests should use stable accessible labels. Poll explicit job states with bounded deadlines instead of fixed sleeps.

Each test owns its users, volume, environment IDs, controller jobs, and artifacts. Preserve sanitized logs, browser traces, job timelines, wiki commit IDs, and receipts on failure. Cleanup must still run after failure. Never hide flaky behavior with automatic retries that turn failed runs green.

## Small supporting test layer

Use focused table-driven unit tests for approval quorum/digest binding, risk floors, alias validity at event time, capability/prerequisite composition, and parser/filter boundary cases. Add fuzzing where structured input parsers benefit from malformed-input coverage. These tests supplement E2E denial scenarios; they do not replace them.

Use adapter/schema integration tests to diagnose protocol compatibility and output validation. Avoid tests of trivial accessors, mocked orchestrator internals, and assertions that merely repeat implementation details. Add a regression at the broadest practical layer that reliably reproduces a bug; add a narrow test only when it clarifies an essential rule or isolates difficult edge cases.

## When to run

- **Every change** runs build checks, focused unit and contract tests and a bounded deterministic E2E suite. Add mapping and remapping, alert resolution, Map attack, reporting, approval denial, emergency stop and one development action and revert as those features land.
- **Nightly or explicit full runs** exercise the full company change sequence, adapter parity, concurrency, isolation, secret canaries, delivery failures, large graphs, prolonged operation, outages, restart and backup restoration.
- **Model changes** trigger the version comparison when an evaluation endpoint is explicitly configured.
- **Before release** run the full deterministic suite against the final image, migrate and restore from the previous supported version where available, and run the pilot and threat model drills. Secret escape, cross-environment disclosure, unauthorized execution and unsafe recovery block release.

Introduce each milestone's tests alongside its implementation; do not mark missing features green with skipped placeholders. Keep CI durations visible and investigate flakes as defects. Hotspot testing will be specified with the future hotspot feature rather than adding tests for nonexistent scoring now.

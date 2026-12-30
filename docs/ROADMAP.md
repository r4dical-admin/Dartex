# Implementation roadmap

The [Dartex 0.5 specification](Dartex-Design.md) defines the release scope. Each milestone includes end-to-end acceptance scenarios from the [testing strategy](TESTING.md).

## Local beta

The [runnable lab](../README.md#quickstart) covers parts of milestones 1–3. It includes eight reporting lab plugin types with per-target instances, global and individual controls, emergency stop, a verified reporting account link, three impact views of that link and a synthetic incident exercise. The local console supports creating, archiving and restoring environments, with linked wiki pages and revision history in PocketBase.

[Collection and Settings](COLLECTION.md#running-the-beta) adds account roles, scheduled checks, local change tracking and inference review of changes before wiki publication. Registered environments support HTTP and TCP health checks, MariaDB schema metadata, host capacity reports, CTFd inventory uploads and a deployment-approved AWS role. The generalized graph, wider integrations, notifications and execution workflow remain planned.

## V1

The [Collection and Settings proposal](COLLECTION.md#build-sequence-and-acceptance-gates) breaks down the move from fixed lab collectors to authenticated enrollment, scheduled reporting, manual imports and inference-assisted follow-up.

1. **Contracts and test company.** Define evidence, timestamps, cross-host access, business relationships, owner declarations, page templates, an alert and a reversible action. Establish the [synthetic company](TESTING.md#synthetic-company) and [local lab](LOCAL-LAB.md) with independent expected outcomes and the browser harness. Trace INC-82 by hand. Define the [trust boundaries and emergency stop](THREAT-MODEL.md) before connecting target adapters.
2. **Mapping and change detection.** Deliver a first observable demo with the small containerized app, AWS Emulator, Linux/SSH, PostgreSQL, NGINX and Apache. Add Kubernetes, Cloudflare via MCP and Okta to complete the eight-plugin initial release. Deliver global and individual switches and verified cross-host account links. Build baselines, wiki, indexes, graph, business impact, revision comparisons, coverage and persistent corrections. Test remapping, conflicting sources and missing evidence.
3. **Advisory response and Map attack.** Add scoped alert resolution, evidence refresh, risk comparison, reports and mitigation checklists. Deliver [potential impact, reverse access review and dependency impact](ATTACK-MAP.md). Support assignment, escalation, handover, resolution, post-incident review, reopening and notifications. Check unsupported model claims and compare model versions on the same incidents.
4. **Development execution.** Pause and resume a noncritical development reporting job. Implement approvals, drift checks, independent verification, expiry, recovery and requested reverts. Extend emergency stop to every execution path. Test concurrent incidents, offline escalation and restart with pending actions.
5. **Production pilot.** Run read-only mapping and shadow response. Complete long-running operation, isolation, secret-canary, backup, outage, emergency stop and recovery drills before considering a narrow production action.

## V1.1

- [ ] **What-if simulation.** Compare the effects of a proposed defensive control on a temporary graph copy. Show remaining exposure, legitimate activity affected, assumptions and unknowns. Verify that the simulation leaves target systems, approvals and published facts untouched.
- [ ] **Historical replay.** Reconstruct the environment at incident time. Compare the original evidence cutoff, later corrections and current state. Enforce current access and respect evidence expiration.

## Future-version TODO

- [ ] **Risk hotspots** — Show concentrations of exposure and potential impact across hosts, services, apps, and identities. Build on the evidence and path model from Map attack. Defer scoring, ranking, visualization, and implementation to a future version; do not introduce a hotspot score in the first release. Before implementation, define how confidence, evidence coverage, shared dependencies, and business criticality affect results, and how users can inspect the evidence behind each hotspot.

## Deployment decisions still open

- Approved inventory and deployment sources for stable resource and owner IDs.
- Management channel and separate collection/execution identities.
- Alert source and directory for responder roles.
- Model processing location and evidence/incident retention.
- Permitted service interruptions, approvers, and manual fallback ownership.
- Business process owners, notification channels, acknowledgement deadlines and escalation routes.
- Authorized emergency operators, independent management controls and external monitoring of recovery deadlines.

The beta embeds its browser UI in the Go binary. Provider selection for production remains open.

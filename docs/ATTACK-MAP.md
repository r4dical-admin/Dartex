# Map attack

The [local beta](../README.md#quickstart) includes a scoped version in **Environment map**. The **Start from** selector covers the synthetic app, hosts, user, service account, database and proxies. It distinguishes direct evidence from second-step effects and keeps a user’s app assignment separate from the app’s database privilege. Access review and dependency impact center on the reporting database. The rest of this document describes the broader [Dartex specification](Dartex-Design.md) for V1 and a V1.1 mitigation preview.

## Responder workflow

Select an environment and open **Map attack** from a host, service, app, user or incident. Preserve the selected resource, revision and incident when switching views. Offer a graph and a table with the same evidence and filters. Each view answers a different question.

| View | Starting point | What the responder sees |
| --- | --- | --- |
| Potential impact · V1 | A resource and an explicit access assumption | Direct effects, supported second-step effects and the evidence needed to resolve uncertainty |
| Access review · V1 | A resource or data category | People, services and apps with authorized access, the operations permitted and the source of each grant |
| Dependency impact · V1 | A resource and a failure or degradation scenario | Consumers, service owners, business processes, customer groups, data categories, fallback coverage and unknown impact |
| Mitigation preview · V1.1 | A proposed defensive control and its scope | A before-and-after comparison of potential exposure, affected legitimate activity, remaining risk and unresolved assumptions |

### Potential impact

Ask for an assumed starting access level in this view. Controlling an application process, possessing a user's session and controlling a host imply different capabilities. Never assume administrative access by default.

Display the selected resource's direct impact, possible reachable resources, and what each reachable resource could enable in a subsequent step. Start with one hop and allow a second hop to be expanded. Every step explains its prerequisites, supporting evidence, observation time, uncertainty, affected owners, and relevant mitigations. Open the original wiki pages and evidence from the graph or a companion table.

### Access review

Start from a protected resource and follow authorized grants in reverse. Show direct and inherited assignments, scope, allowed operation, effective dates, last verification, authority and owner. Separate identities with verified grants from declared consumers and observed usage. A past login alone cannot establish a current grant. Where policy conditions, membership or revocation are unresolved, display the gap. State the bounds of the lookup and suppress hidden resource details.

### Dependency impact

Follow consumer relationships from the affected resource to the supported business processes. Separate required and optional dependencies and show whether failover has been verified. Explain which processes may stop, degrade or continue and why. Distinguish potential disruption from measured errors or downtime. Show owners, approved customer group labels and data categories without copying customer records. An outage scenario requires no assumption of attacker privileges.

### Mitigation preview and historical replay

V1 action cards describe expected consequences. In V1.1, apply the selected control's declared effects to a temporary copy of an authorized revision and recompute the affected relationships using the same rules. Compare exposure removed, exposure remaining, legitimate operations interrupted, fallbacks and uncertain outcomes. Show the scope, assumptions and source revision. If a control lacks a supported effect definition, explain which consequences cannot be simulated.

V1.1 historical replay lets a responder choose an incident time and compare the resulting map with today's state. Distinguish the evidence available at the time from later corrections or observations about that period. Show validity intervals, publication cutoff and unavailable evidence. Recheck current access even for old revisions. A replay or simulation never publishes facts, requests live checks, grants approval or dispatches a change. To act, open a new preview against current state and use the normal approval workflow.

## Meaning of a path

Keep these separate in the model and UI:

| Relationship or result | Meaning |
| --- | --- |
| Network reach | A supported route or policy permits communication; a listener alone is insufficient |
| Identity access | An authoritative grant allows an identified principal to perform a specified operation |
| Control | A principal or controller can change a resource or its deployment |
| Dependency | Disruption may affect a consumer; it does not establish attacker access |
| Potential next step | The capability gained at one hop satisfies documented prerequisites for a further hop |
| Observed activity | Corroborated incident evidence records an action; displayed separately from hypothetical paths |

For each hop, record the source capability, target ID, environment, relationship type, required conditions, capability potentially gained, security/business impact, evidence IDs, revision, freshness, and claim status. Use observed, owner-declared, inferred, disputed, and unknown labels where applicable. An observed permission can support a hypothetical path without proving it was used.

Show an evidence-backed cross-host access edge under both the account's source placement and the destination service. Use current, scoped evidence for the account binding and access claim. Model transient jobs, pods or sessions as dated observations and roll up to a stable workload identity only when its grant supports the relationship. Preserve revoked edges in authorized history. See [Cross-host account access](Dartex-Design.md#cross-host-account-access).

Only compose hops when the capability potentially gained from the first satisfies the next hop's requirements. Network access does not imply authentication. Read access does not imply write or execution. A dependency does not imply lateral access. A credential-presence flag does not prove that a credential is usable or expose its value. Missing facts produce a visible conditional or unknown branch, not an asserted path or a claim of safety.

Show confidentiality, integrity, availability, and business-service impact separately where evidence supports them. Distinguish resources directly accessible from downstream consumers that could suffer disruption. Describe the capability and consequence in plain language rather than providing attack commands.

## Example using synthetic data

Assume a session for the production `report-reader` database role. Evidence may establish read access to approved reporting tables on `orders-pg`. This supports a potential confidentiality impact on those tables. It does not establish OS access, write permission, or access to checkout's distinct role.

Access review should show the reporting role's verified grant and any independently verified app binding. Dependency impact for a database outage includes checkout and reporting. The shared database alone creates no second-step access path to checkout. If no evidence supports another capability, show “no further path established with current evidence” and list the relevant gaps.

For a simulated pause of the reporting schedule, show delayed reports and the continued validity of existing database grants. The preview must leave both the scheduler and published map unchanged.

## Component boundaries

- Read the same authorized, revision-pinned entity, fact, and edge indexes used by the wiki and graph. Do not build a competing inventory.
- Apply environment membership before traversal and aggregation, including counts, tooltips, exports, reports, and cached results. Show only a policy-approved generic shared-resource warning when needed, without disclosing hidden resources.
- Use typed capability and prerequisite rules for path composition. Model-generated explanations may summarize supported results but cannot invent edges or grant capabilities.
- Bound traversal depth, work, and result count; detect cycles and deduplicate paths. Show truncation and coverage limits. Begin with two-hop analysis, not unrestricted graph search.
- Pin results to a wiki revision, observation times, starting assumption, and analysis-rule version. Invalidate or recompute when relevant evidence or access changes. Recheck authorization before showing saved results.
- Link mitigations to affected paths and show the predicted effect of a proposed control as an assumption until independently verified.

## V1 acceptance criteria

Test through the deployed application and UI as described in [the E2E strategy](TESTING.md).

- [ ] Each starting type works: host, service, app, and user, with explicit starting capabilities.
- [ ] A fixture-supported two-hop path shows reach, capability gained at each step, impact, and evidence links.
- [ ] A reachable port with no identity grant does not imply service access.
- [ ] A first-hop read capability cannot satisfy a second-hop write/control prerequisite.
- [ ] A dependency-only link appears as possible disruption, not an access path.
- [ ] Duplicate prod/dev aliases resolve to the selected environment; unauthorized nodes never affect visible counts or paths.
- [ ] Missing, stale, and contradictory evidence stays visible and cannot become a confirmed path in a generated explanation.
- [ ] Cycles terminate, duplicate paths collapse, and traversal limits are disclosed.
- [ ] A verified permission removal changes the applicable paths after publication; earlier revision results remain labeled historical.
- [ ] Actual incident events remain visually distinct from potential paths; mapping alone never executes a change.
- [ ] Reverse review distinguishes a direct grant, an inherited grant, a revoked assignment and a former user's historical activity.
- [ ] A database outage shows the business impact on checkout and reporting. A verified fallback changes the affected process assessment. A gap remains visible when failover is unverified.
- [ ] An owner correction survives remapping. Conflicting evidence is visible in the table, graph and incident brief.

## V1.1 acceptance criteria

- [ ] Simulating a schedule pause predicts a reporting delay, retains database access and produces zero controller calls, approvals or new fact revisions.
- [ ] Replaying an incident before and after a late correction distinguishes what was known then from the revised reconstruction. Expired evidence remains missing and current authorization applies.

## Deferred

Risk hotspot scoring, ranking, and aggregate heatmaps are a [future-version TODO](ROADMAP.md#future-version-todo). Map attack provides the evidence-backed paths and impact inputs for that later work.

# Protecting Dartex

This is the V1 threat model for [design proposal 0.5](Dartex-Design.md). Dartex holds a detailed map of infrastructure and can request changes through external controllers. A compromise can expose that map, falsify a responder's evidence, authorize an unsafe change or leave a temporary action in place.

## Assets and trust boundaries

Protect inventory and identity relationships, dated observations, owner declarations, incident narratives, approval records, execution receipts, recovery deadlines and the ability to dispatch operations. Keep credentials in the existing identity and management systems.

| Boundary | What Dartex must verify |
|---|---|
| Responder or integration → Core | Authenticated identity, current membership, role, environment and requested operation. Derive alert scope from the trusted integration binding. |
| Runner or manual bundle → Core | Source, job ID, intended target, grant, pinned release, age, allowed fields and size. An accepted observation may still be false. |
| Wiki, alerts or model → decision | Evidence provenance and consistency. Only Core can validate a transition. Untrusted text carries no authority. |
| Core → executor → controller | Current stop state, scoped operation, approval, target lock, live preconditions and independent identity. Require a receipt and verify the effect separately. |
| Core → browser, model, export or notification | Apply current access and minimization to every result, including historical data, aggregates, cached responses, links and metadata. |
| Installation → backup, audit and monitoring systems | Restrict access independently, preserve recovery obligations and detect outages without relying on a running Dartex process. |

## Threats and end-to-end checks

| Failure or threat | Required behavior | Evidence in a drill |
|---|---|---|
| Compromised responder account | Limit access to current assignments and policy. Recheck approver eligibility before dispatch. Support session revocation and invalidate approvals that lose required authority. | Revoke a responder after approval. The open session loses access, the plan loses quorum and the controller records no change. |
| Malicious or replaced plugin | Pin reviewed content and scope. Reject changed releases, revoke affected grants and suspend results from suspect versions pending review. | Substitute an unapproved fixture release. No target runs it, and dependent decisions show the missing evidence. |
| Compromised runner or false observations | Bind results to jobs and environments. Quarantine mismatches and flag contradictions. Require independent verification before relying on disputed facts. | An out-of-scope result is rejected. A plausible conflicting observation stays disputed and cannot unblock a change. |
| Unauthorized wiki or incident export | Enforce membership before retrieval, traversal and aggregation. Protect raw pages, prior revisions, evidence, reports, backups and notification links. | A user who loses access cannot retrieve a saved export through Dartex or infer hidden nodes from counts. Record the denial without including private contents. |
| Untrusted model or document | Validate claims against the cited revision and allowed operations. Keep unverified proposals separate from authoritative state. | An unsupported answer with a real but irrelevant citation produces no accepted fact, permission or controller call. |
| Unavailable or restored approval state | Stop new response execution when authority is uncertain. Reconcile controllers, independent audit history and outstanding effects before accepting new changes. | A restored snapshot cannot revive a revoked approval, clear an active stop or cause a second application. |
| Dartex outage during a temporary action | Register the owner and deadline with independent monitoring before applying the temporary action. Provide a manual response procedure outside Dartex. | With Dartex down, the owner receives an overdue alert. After recovery, Dartex detects a manual restoration and avoids repeating it. |

## Emergency stop and recovery

1. **Stop.** An authorized operator records a reason. Persist the stop and audit event. Advertise the state to workers and require a fresh check before each dispatch, including retries and series steps. Deny dispatch when the state is unavailable. If Core cannot be trusted or reached, use the management system's independent deny control.
2. **Contain.** Suspend live collection, manual bundle issuance, changes, retries and automatic or requested reverts. Request cancellation of external work where supported. List accepted operations with their last known state and owner. A task already accepted by another system may still complete. Previously exported manual scripts cannot be recalled by Dartex.
3. **Investigate.** Preserve authorized access to stored wiki pages, graph, evidence, history and receipts. Keep timers and independent alerts active. Report overdue effects to the responsible owner for manual review. Where current read authorization cannot be established, withhold private data.
4. **Reconcile.** Match pending operation IDs with controller records and evidence supplied by authorized operators. Record externally completed work, unknown outcomes, changed targets and outstanding recoveries. Do not assume a timeout means failure or retry an unknown effect.
5. **Resume.** An authorized operator reviews the reconciliation, verifies the control state and records the reason for resuming. Require fresh approval for pending changes and recheck collector grants. Keep unresolved targets blocked. Verify the audit trail and independent monitor before resuming temporary actions.

The independent deny control, notification channel, operator roles and manual recovery owner are deployment choices. Include the choices and directions for using them in the organization's offline runbook. Test these behaviors using the [synthetic company](TESTING.md#synthetic-company).

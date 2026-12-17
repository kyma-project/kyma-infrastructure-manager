---
name: Decision record
about: Decision record
---
<!-- Follow the decision making process (https://kyma-project.io/community/governance) -->

Created on 2026-12-17 by Tobias Schuhmacher (@tobiscr).

## Decision Log

| Name | Description |
|-----------------------|------------------------------------------------------------------------------------|
| Title | Structuring the Kubernetes Audit Log Policy for Security Evidence and Incident Analysis |
| Due date | 2027-01-31 |
| Status | Proposed on 2026-12-17 |
| Decision type | Choice |
| Affected decisions | None |

## Context

The Kubernetes audit log policy controls which API server events are captured and forwarded to the SAP Audit Log Service (ALS). The policy serves two distinct purposes, each with competing requirements:

1. **Compliance and evidence**: Capturing system-critical changes as an auditable, tamper-evident record for SAP internal audits and customer security reviews. This requires completeness — missing a relevant event is worse than capturing too much.
2. **Security incident analysis**: Providing a signal-rich data stream that enables detection of malicious activities, privilege escalation, lateral movement, and attack patterns (exec/attach/proxy sessions, abnormal RBAC changes, etc.). This requires low noise — excessive irrelevant events bury real signals and inflate ALS costs.

These two purposes pull in opposite directions. A policy that captures everything satisfies compliance but produces unacceptable noise for analysis and may overload ALS. A policy tuned only for analysis might drop events required for the compliance record.

### Current State and Problems

The existing audit policy at `resources/gardener/prod/audit-policy.yaml` in `kyma/management-plane-config` has grown organically over time and suffers from several structural problems:

- **No clear ownership model**: Rules are not annotated with why they exist, making it unclear which rules serve compliance versus analysis goals, or which team added them.
- **Noise from high-frequency operations**: `list`, `watch`, and `get` operations on non-critical resources (Pods, ConfigMaps, Leases, etc.) from infrastructure accounts (Gardener system components, Kyma operators) are captured, generating high volumes of low-value events.
- **Potential sensitive data leakage**: Read operations on Secrets and ConfigMaps may capture request/response bodies containing credentials or sensitive configuration, in violation of data minimisation principles.
- **No capacity protection**: There is no feedback loop between audit event volume and the ALS capacity limit. A misconfigured rule can cause an unexpected spike that exhausts the ALS rate limit or storage quota silently.
- **No review cadence**: The policy is changed reactively (when a new resource is added or an incident reveals a gap) rather than proactively reviewed for accumulated noise.

### Requirements

The new policy structure must satisfy the following requirements:

**R1 — System-critical change coverage**: All create, update, patch, and delete operations on system-critical resources must be recorded with `RequestResponse` level (full request and response body).

**R2 — RBAC change coverage**: All modifications to RBAC resources (`ClusterRole`, `ClusterRoleBinding`, `Role`, `RoleBinding`) must be captured at `RequestResponse` level, including the full object body, to allow reconstruction of privilege changes.

**R3 — Attack pattern coverage**: Events that are strong indicators of active exploitation — `exec`, `attach`, `proxy`, and port-forward operations — must be captured regardless of which account triggers them.

**R4 — Sensitive data exclusion**: Read operations (`get`, `list`, `watch`) on Secrets and ConfigMaps must be recorded at `Metadata` level only (no request/response bodies) or omitted entirely for trusted infrastructure accounts. Response bodies of Secret reads must never be captured at `RequestResponse` level.

**R5 — Noise exclusion for high-frequency, low-trust reads**: `list`, `watch`, and `get` on non-critical resources issued by accounts with minimal trust (Gardener system accounts, Kyma operator accounts, monitoring scrapers) must be excluded or captured at `None`/`Metadata` level.

**R6 — ALS capacity protection**: Gardener exposes audit event throughput metrics per shoot. An alert must fire when any cluster produces audit events above a defined threshold (indicating a misconfigured or abused policy) before the ALS rate limit is reached.

**R7 — Noise reduction process**: The policy must be periodically reviewed against real event volumes retrieved via the ALS Retrieval API. High-volume, low-value rules must be suppressed in the policy itself, not just filtered at query time.

**R8 — PCI DSS compliance**: The audit policy must satisfy PCI DSS v4.0 Requirement 10.2, which mandates logging of: all individual user access to system components, all authentication events (successes and failures), all privilege escalation and use of privileged accounts, all changes to audit log configuration, and all creation/modification/deletion of system-critical resources. Within Kubernetes, this maps primarily to: authentication events at the API server (`RequestReceived` stage), RBAC mutations (R2), system-critical resource mutations (R1), and any direct manipulation of audit configuration itself. See Section 8 for the specific policy rules required by PCI.

### Terminology

| Term | Definition |
|------|-----------|
| ALS | SAP Audit Log Service — the external sink for Kubernetes audit events |
| Gardener | The cluster orchestration layer; its system accounts are trusted infrastructure but not implicitly trusted for audit purposes |
| `RequestResponse` | Kubernetes audit level that captures full request and response body |
| `Metadata` | Kubernetes audit level that captures only request metadata (verb, resource, user, timestamp), no body |
| `None` | Kubernetes audit level that suppresses the event entirely |
| System-critical resource | A Kubernetes resource whose unauthorised modification can materially affect the security or availability of the cluster (see Decision section for the full list) |

---

## Decision

### 1. Policy Structure: Three-Layer Rule Model

The audit policy is organised into three explicit layers, applied in order. Kubernetes evaluates rules top-to-bottom and stops at the first match; the layer ordering therefore determines precedence.

```
Layer 1: Exclusions (None / Metadata)
  └─ High-frequency, low-value operations that must not be recorded
  └─ Sensitive data reads for trusted infrastructure accounts

Layer 2: Security Signals (RequestResponse)
  └─ Attack patterns: exec, attach, proxy, portforward
  └─ RBAC changes
  └─ System-critical resource mutations

Layer 3: Default Catch-All (Metadata)
  └─ All remaining events not matched above
```

Each rule carries an inline comment stating its purpose (compliance, attack-pattern, noise-reduction, sensitive-data) so reviewers can quickly understand why the rule exists.

### 2. System-Critical Resources (Layer 2)

The following resources are classified as system-critical and must be audited at `RequestResponse` level for all mutating verbs (`create`, `update`, `patch`, `delete`, `deletecollection`):

**Core API group (`""`):**
- `namespaces` — creation or deletion changes the blast radius of a compromise
- `serviceaccounts` — identity used for RBAC grants
- `persistentvolumes` and `persistentvolumeclaims` — potential data exfiltration path
- `resourcequotas` — modification can enable resource exhaustion

**RBAC API group (`rbac.authorization.k8s.io`):**
- `clusterroles`, `clusterrolebindings`, `roles`, `rolebindings` — full `RequestResponse` on all mutating verbs (R2)

**Networking API groups (`networking.k8s.io`, `gateway.networking.k8s.io`):**
- `networkpolicies`, `gateways`, `httproutes` — changes can open unintended network paths

**Security API groups:**
- `certificatesigningrequests` (`certificates.k8s.io`) — abuse enables MITM attacks
- `mutatingwebhookconfigurations`, `validatingwebhookconfigurations` (`admissionregistration.k8s.io`) — webhook modification can silently intercept all API calls
- `customresourcedefinitions` (`apiextensions.k8s.io`) — CRD changes can alter resource schemas cluster-wide

**Gardener extension resources (`extensions.gardener.cloud`, `core.gardener.cloud`):**
- `shoots` — the top-level cluster definition; any mutation is security-relevant
- `operatingsystemconfigs` — OS-level changes on nodes
- `workers` — node pool modifications

**Secret creation/update** (`""`, `secrets`): creation and mutation are logged at `RequestResponse` level (but **read** operations are covered by Layer 1 exclusions).

### 3. Attack Pattern Coverage (Layer 2)

The following sub-resource operations are strong indicators of active exploitation and are always recorded at `RequestResponse` level, regardless of the account issuing the request:

| Sub-resource | Verb | Significance |
|---|---|---|
| `pods/exec` | `create` | Remote code execution in a container |
| `pods/attach` | `create` | Attaching to a running process |
| `pods/proxy` | `*` | Using a Pod as a network proxy |
| `pods/portforward` | `create` | Tunnelling traffic through a Pod |
| `services/proxy` | `*` | Using a Service as a network proxy |
| `nodes/proxy` | `*` | Direct kubelet access via API server proxy |

### 4. Sensitive Data and Noise Exclusions (Layer 1)

Layer 1 rules are matched before Layer 2. They suppress or downgrade events that would otherwise produce noise or capture sensitive content.

**4a. Secret and ConfigMap read suppression for infrastructure accounts**

The following accounts are classified as minimal-trust infrastructure accounts. Their read operations on Secrets and ConfigMaps carry no security signal value and are excluded (`None`):

- System users matching `system:serviceaccount:kube-system:*`
- System users matching `system:serviceaccount:gardener-system:*` (Gardener system components)
- System users matching `system:serviceaccount:kyma-system:*` (Kyma operators)
- The Gardener node agent service account group `system:nodes`

For all other accounts, reads of Secrets and ConfigMaps are captured at `Metadata` level only (no response body). This satisfies R4 — the existence of a read is recorded (who, when, from where) without capturing the secret value.

**4b. High-frequency low-value reads**

`list`, `watch`, and `get` operations on the following resource types are set to `None` when issued by infrastructure accounts (same list as 4a). For all other accounts they are set to `Metadata`:

- `endpoints`, `endpointslices`
- `events`
- `leases` (`coordination.k8s.io`)
- `pods` (read-only verbs only; mutations remain in Layer 2 defaults)
- `nodes` (read-only verbs only)
- `configmaps` (read-only verbs; writes remain at default)

**4c. Health and metrics probe exclusion**

Requests to `/healthz`, `/livez`, `/readyz`, and `/metrics` sub-paths are excluded at `None` level globally. These are issued by probes and monitoring scrapers at very high frequency and carry no audit value.

### 5. Default Catch-All (Layer 3)

Any event not matched by Layers 1 or 2 is captured at `Metadata` level. This ensures no event is silently dropped while keeping the payload size bounded (no request/response bodies in the default).

This is a deliberate conservative default: it is better to have event metadata available for a future incident investigation than to miss it entirely.

### 6. ALS Capacity Protection (R6)

Gardener exposes the metric `shoot:apiserver_audit_event_total` per shoot. The following alerting rule must be deployed as part of the Kyma monitoring stack:

```yaml
# Alert when any shoot produces more than N audit events per second sustained
# over a 5-minute window. Threshold calibrated to ~20 % below the ALS rate limit.
- alert: KubernetesAuditEventRateTooHigh
  expr: |
    rate(shoot:apiserver_audit_event_total[5m]) > <threshold_per_second>
  for: 5m
  labels:
    severity: warning
    team: kyma-security
  annotations:
    summary: "Shoot {{ $labels.shoot }} is generating audit events at {{ $value | humanize }}/s"
    description: >
      The audit event rate for shoot {{ $labels.shoot }} has exceeded the warning
      threshold for 5 minutes. This may indicate a misconfigured audit policy rule,
      an ongoing incident generating high API traffic, or an impending ALS capacity breach.
      Review the policy and investigate the event source.
```

The concrete threshold value must be derived from the ALS contract (requests per second per subaccount) and reviewed when the ALS contract is renegotiated. The threshold must be set to no more than 80% of the ALS rate limit to allow headroom before the limit is reached.

### 7. Noise Reduction Review Process (R7)


Audit policy quality degrades over time as new controllers are deployed, new resources are added, and behaviour patterns change. A quarterly review process is defined:

**Step 1 — Retrieve top event producers**

Using the ALS Retrieval API CLI ([`kyma-runtime-samples/retrieve-auditlog-data`](https://github.com/SAP-samples/kyma-runtime-samples/tree/main/retrieve-auditlog-data)):

```bash
# Retrieve events grouped by (user, verb, resource) for the past 30 days
# and sort by frequency descending
retrieve-auditlog-data \
  --start "$(date -v-30d +%Y-%m-%dT%H:%M:%SZ)" \
  --end "$(date +%Y-%m-%dT%H:%M:%SZ)" \
  --output json \
  | jq 'group_by(.user.username + " " + .verb + " " + .objectRef.resource)
        | map({key: .[0].user.username + "/" + .[0].verb + "/" + .[0].objectRef.resource, count: length})
        | sort_by(-.count)
        | .[:50]'
```

**Step 2 — Classify top producers**

For each of the top 50 `(user, verb, resource)` combinations, determine:
- Is this a known, expected high-frequency pattern (e.g., a Kyma operator doing list/watch)?
- Is this event providing a security signal that has been used in at least one investigation?
- Is this a compliance-required event?

If the answer to the last two questions is "no", the rule must be tightened (downgrade from `Metadata` to `None`, or add a user exclusion in Layer 1).

**Step 3 — Update the policy and document the change**

Policy changes driven by noise reduction must be tracked in a dedicated CHANGELOG section at the top of `audit-policy.yaml` with the date, the removed/changed rule, the event count before the change, and the rationale.

**Step 4 — Re-baseline the alert threshold**

After each noise-reduction cycle, re-evaluate the alert threshold defined in Section 6 against the new steady-state event rate across all production shoots.

The review is owned by the Kyma Security SIG and must be completed before the end of each calendar quarter.

### 8. Attacker Reconnaissance Signals: Permission-Checking APIs (Layer 2)

> **Source**: Kubernetes authorization API documentation ([kubernetes.io/docs/reference/access-authn-authz/authorization/#checking-api-access](https://kubernetes.io/docs/reference/access-authn-authz/authorization/#checking-api-access)); MITRE ATT&CK for Containers — Discovery tactic ([microsoft.github.io/Threat-Matrix-for-Kubernetes](https://microsoft.github.io/Threat-Matrix-for-Kubernetes/))

Kubernetes exposes three authorization self-inspection APIs:

| Resource | Group | What it does |
|---|---|---|
| `SelfSubjectAccessReview` | `authorization.k8s.io` | "Can **I** perform verb X on resource Y?" — the `kubectl auth can-i` backend |
| `SubjectAccessReview` | `authorization.k8s.io` | "Can **user/SA Z** perform verb X on resource Y?" — used by admission controllers and operators |
| `SelfSubjectRulesReview` | `authorization.k8s.io` | "List **all** verbs/resources I am allowed to use in namespace N" |

**Why these are pathognomonic for attackers**

Legitimate automation never needs to ask "what am I allowed to do?" at runtime — service accounts are granted explicit permissions upfront and simply attempt the operations they need. Querying permissions before acting is a human or attacker behaviour: an attacker who has compromised a pod token uses `kubectl auth can-i --list` (backed by `SelfSubjectRulesReview`) to map their blast radius before escalating.

A burst of `SelfSubjectAccessReview` or `SelfSubjectRulesReview` calls from a service account that has no prior history of making such calls is a high-confidence indicator of post-compromise reconnaissance. This maps to the MITRE ATT&CK Discovery tactic in the Kubernetes Threat Matrix.

**Current ADR gap**: These resources are not explicitly covered by Layer 2. They fall through to the Layer 3 catch-all at `Metadata` level, losing the full request body that would show which resources and verbs the attacker is probing.

**Required addition to Layer 2**:

```yaml
# Privilege discovery queries — pathognomonic for post-compromise reconnaissance.
# Legitimate operators declare permissions upfront; they do not query them at runtime.
# Source: kubernetes.io/docs/reference/access-authn-authz/authorization/#checking-api-access
- level: RequestResponse
  verbs: ["create"]
  resources:
  - group: "authorization.k8s.io"
    resources:
    - "selfsubjectaccessreviews"
    - "subjectaccessreviews"
    - "selfsubjectrulesreviews"
  omitStages: ["RequestReceived"]
```

This must be placed in Layer 2, **before** any Layer 3 catch-all, and must **not** be exempted for infrastructure accounts in Layer 1. Even a legitimate Gardener component querying `SelfSubjectAccessReview` unexpectedly is worth recording at full body level.

**RBAC enumeration reads**

For the same reason, `list` and `get` on RBAC resources by service accounts should be captured at `RequestResponse` for all accounts (not only infrastructure accounts), because RBAC enumeration is the discovery step that immediately precedes privilege escalation:

```yaml
# RBAC enumeration — reconnaissance step before privilege escalation.
# Covers discovery of escalation paths via ClusterRoleBinding → cluster-admin.
- level: RequestResponse
  verbs: ["list", "get"]
  resources:
  - group: "rbac.authorization.k8s.io"
    resources:
    - "clusterroles"
    - "clusterrolebindings"
    - "roles"
    - "rolebindings"
  omitStages: ["RequestReceived"]
```

### 9. Audit Log Boundary and Falco Responsibilities

The Kubernetes API server audit log is structurally unable to cover several attack-relevant signal categories. These gaps are **not deficiencies of this policy** — they are inherent architectural limitations. Falco must own detection for all signals in this section.

> **Source**: Kubernetes audit policy documentation — [kubernetes.io/docs/tasks/debug/debug-cluster/audit/](https://kubernetes.io/docs/tasks/debug/debug-cluster/audit/); Falco k8s_audit plugin — [github.com/falcosecurity/plugins/blob/main/plugins/k8saudit/README.md](https://github.com/falcosecurity/plugins/blob/main/plugins/k8saudit/README.md)

#### 9.1 Events the Kubernetes Audit Policy Cannot Capture

| Gap | Reason | Falco Coverage |
|-----|--------|----------------|
| **401 Unauthorized responses** | The audit policy filters by resource, verb, user, and namespace — not by HTTP response code. A request that fails authentication (401) has no authenticated user identity and no matching resource, so it cannot be targeted by any policy rule. The event is generated at `ResponseComplete` but is structurally invisible to policy-layer filtering. | Falco k8s_audit plugin: `ka.response.code = 401` on `ka.auth.decision = "deny"` |
| **403 Forbidden responses** (from non-infrastructure accounts) | Same limitation: policy rules cannot match on response codes. A 403 from an attacker probing a resource they lack permissions for is indistinguishable at the policy layer from an authorized `Metadata`-level event. | Falco k8s_audit plugin: `ka.response.code = 403` |
| **In-pod filesystem and process activity** | The API server has no visibility into what happens inside a running container: file reads (`/etc/shadow`, `/var/run/secrets/kubernetes.io/serviceaccount/token`), new process spawns, outbound network connections. These are syscall-level events invisible to the API server. | Falco syscall source: rules `Read sensitive file untrusted`, `Terminal shell in container`, `Outbound connection to C2` |
| **Direct kubelet API access** (port 10250) | Requests that bypass the API server and hit the kubelet directly (e.g., `GET /exec` on port 10250) are not routed through the API audit handler. | Falco network rules or kubelet-level audit (if enabled) |
| **Service account token theft from disk** | Reading `/var/run/secrets/kubernetes.io/serviceaccount/token` from within a pod via a compromised process does not generate any Kubernetes API event — it is a filesystem read. The token can then be used externally, and only the subsequent API calls with that token appear in the audit log. | Falco syscall rule: `Read K8s service account token file` |
| **Container escape attempts** | Exploits against the container runtime (runc, containerd) or kernel privilege escalation from within a pod are purely syscall-level events. | Falco syscall rules: `Container escape via runc`, `Privileged container spawned` |
| **Lateral movement via stolen tokens from external IPs** | An attacker who exfiltrates a token and uses it from outside the cluster generates normal API audit events attributed to the legitimate service account. The audit log cannot detect that the source IP is anomalous. | Falco or SIEM correlation: match service account name against known source IP baselines |

#### 9.2 Falco Mandatory Rules

The following Falco rules **must** be maintained as a complement to this audit policy. The audit log cannot substitute for them:

| Falco Rule | Trigger | Attack Signal |
|---|---|---|
| `K8s API Server 401/403 spike` | `ka.response.code in (401, 403)` rate above threshold per source IP | Brute-force credential probing or attacker exploring accessible endpoints |
| `K8s ServiceAccount token file read` | `evt.type=open` on `/var/run/secrets/kubernetes.io/serviceaccount/token` | In-pod token theft preceding API-level attack |
| `Terminal shell in container` | `proc.name in (bash, sh, zsh)` and `container.id != ""` | Interactive shell inside a production container |
| `Read sensitive file in container` | `open` on `/etc/shadow`, `/etc/passwd`, `/root/.ssh/*` | Credential harvesting inside a compromised container |
| `Outbound network from unexpected container` | `evt.type=connect` to non-cluster-internal IPs from containers that should not make external calls | C2 callback or data exfiltration |
| `Privileged container` | `container.privileged=true` creation | Privilege escalation setup (not all privileged containers are malicious, but all must be recorded) |

#### 9.3 PCI DSS Coverage Split Between Audit Log and Falco

PCI DSS v4.0 Requirement 10.2 mandates logging of **all authentication events** including failures. Because 401 Unauthorized responses cannot be captured at the Kubernetes audit policy layer (Section 9.1), **Falco must own the PCI coverage for failed authentication events**. This split must be explicitly documented in the compliance mapping maintained by the Kyma Security SIG:

| PCI DSS 10.2 Event Type | Covered by | Mechanism |
|---|---|---|
| Successful authentication (valid token / cert presented) | Kubernetes Audit Log | Layer 3 catch-all — every authenticated request generates a `Metadata` event |
| Failed authentication (401 — invalid/expired token or cert) | **Falco** | `ka.response.code = 401` rule |
| Access denied (403 — authenticated but not authorised) | **Falco** | `ka.response.code = 403` rule |
| Privilege/role changes | Kubernetes Audit Log | Layer 2 — RBAC mutations at `RequestResponse` |
| System-critical resource mutations | Kubernetes Audit Log | Layer 2 — Section 2 resource list |
| Audit log configuration changes | Kubernetes Audit Log | Changes to `audit-policy.yaml` are tracked via GitOps; direct API mutations of audit-related ConfigMaps/Secrets are captured at Layer 2 |

---

## Consequences

### What becomes easier

- **Auditability of the policy itself**: The three-layer model with inline comments makes it straightforward for a new team member or auditor to understand why any given rule exists and what security property it protects.
- **Compliance coverage**: Explicitly listing system-critical resources (Section 2) means compliance auditors have a clear mapping from "what must be logged" to "which rule logs it", removing ambiguity during audits.
- **Incident investigation**: Attack-pattern rules (exec/attach/proxy/portforward) and permission-discovery queries (Section 8) are always on and not suppressible by Layer 1 exclusions, guaranteeing that the signal is present regardless of which account triggers the event.
- **Capacity predictability**: The alert (Section 6) provides early warning before ALS rate limits are breached, allowing the team to react to policy misconfigurations or anomalous traffic before it causes data loss or service disruption.
- **Policy maintenance**: The quarterly review process (Section 7) with ALS Retrieval API tooling makes noise reduction systematic rather than reactive, reducing the risk of policy drift.

### What becomes harder or requires care

- **Policy changes require layer-awareness**: Contributors must understand the three-layer matching order. A rule added at the wrong position (e.g., a broad catch-all placed in Layer 2 before specific Layer 1 exclusions) can silently override exclusions and cause unexpected data capture or noise spikes. The CHANGELOG requirement in Step 3 of the review process mitigates this.
- **Infrastructure account list requires maintenance**: Layer 1 exclusions are tied to specific service account prefixes. When new Gardener or Kyma system components are introduced with new service account names, the exclusion list must be updated or those accounts will generate noise in Layer 3.
- **Secret read behaviour change**: Existing tooling or processes that relied on `RequestResponse`-level Secret reads for debugging or troubleshooting will no longer find response bodies in ALS. This is intentional (R4) but may require teams to use alternative debugging paths (e.g., direct cluster access via `kubectl` with appropriate RBAC).
- **Alert threshold calibration**: The ALS rate-limit threshold (Section 6) requires an initial calibration period to establish a production baseline before it can be set meaningfully. During initial rollout, the alert may fire for benign traffic spikes and will need to be tuned.
- **Quarterly review overhead**: The noise reduction process (Section 7) requires recurring engineering effort. If the process is skipped, the policy will accumulate noise over time, negating the benefit of the structured approach. The review must be tracked as a recurring SIG task to avoid being dropped.
- **Attack pattern rules cannot be excluded for infrastructure accounts**: Section 3 intentionally does not exempt Gardener or Kyma accounts from exec/attach/proxy/portforward recording. This means these events from legitimate automation (e.g., a Kyma operator that uses exec for health checks) will appear in ALS and may generate noise. The recommended mitigation is to refactor automation to avoid exec-based health checks rather than adding exclusions for attack patterns.
- **Falco rule set must be kept in sync**: The boundary defined in Section 9 creates a hard dependency on Falco covering specific gaps (401/403, in-pod events). If the Falco rule set drifts or Falco is unavailable, PCI coverage for failed authentication events (Section 9.3) is broken. The Falco rules listed in Section 9.2 must be treated as security controls co-owned with this ADR.
- **PCI compliance requires both systems**: PCI DSS Requirement 10.2 cannot be satisfied by the Kubernetes audit log alone (Section 9.3). Any compliance review must reference both the audit log policy and the Falco rule set as a combined control.

## References

- [Kubernetes Audit Policy documentation](https://kubernetes.io/docs/tasks/debug/debug-cluster/audit/)
- [Kubernetes Authorization API — checking access](https://kubernetes.io/docs/reference/access-authn-authz/authorization/#checking-api-access)
- [Gardener Audit Log documentation](https://gardener.cloud/docs/gardener/audit-logging/)
- [ALS Retrieval API CLI — `kyma-runtime-samples/retrieve-auditlog-data`](https://github.com/SAP-samples/kyma-runtime-samples/tree/main/retrieve-auditlog-data)
- [Falco k8saudit plugin](https://github.com/falcosecurity/plugins/blob/main/plugins/k8saudit/README.md)
- [MITRE ATT&CK Threat Matrix for Kubernetes](https://microsoft.github.io/Threat-Matrix-for-Kubernetes/)
- [PCI DSS v4.0 — Requirement 10: Log and Monitor All Access to System Components](https://www.pcisecuritystandards.org/)
- [Dedicated BTP Audit Logging Integration ADR](./004-dedicated-audit-logging.md)
- [Existing audit policy (internal)](https://github.tools.sap/kyma/management-plane-config/blob/main/resources/gardener/prod/audit-policy.yaml)

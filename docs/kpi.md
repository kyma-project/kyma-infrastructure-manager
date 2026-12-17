# KIM Key Performance Indicators (KPIs)

This document defines the Key Performance Indicators (KPIs) for Kyma Infrastructure Manager (KIM). It specifies what each KPI measures, why it was chosen, how it is measured technically, and what actions must be taken when a threshold is breached.

## Purpose and Principles

These KPIs serve the following purposes:

- Reflect technical performance, reliability, scalability, and product health in a way that maps directly to observable signals in production.
- Provide a shared understanding across the KIM team, stakeholders (Varban, Artur), and dependent teams (Kyma Environment Broker (KEB), SRE, L3 support) so that every person interprets a KPI the same way.
- Define operational action plans - not just thresholds, but concrete steps owners must take when a KPI is breached.
- Support continuous improvement and proactive issue identification by making degradation visible before it becomes a user-facing incident.

KPIs are reviewed quarterly and updated whenever architectural changes affect what is measurable or what matters to the business.

### Scope and Control

**Only KPIs that are fully under KIM's own control are included in this document.** A KPI is considered fully under KIM's control when:

- Its value is determined exclusively by KIM's behaviour, code, and configuration.
- It cannot be meaningfully influenced by external systems (such as Gardener API behaviour, third-party services), by external teams (such as label assignments in an issue tracker), or by organizational processes outside the KIM team's direct responsibility.

KPIs that reflect the behaviour of external dependencies or rely on data owned by other teams are intentionally excluded. Including such KPIs would create ambiguity about accountability and could cause the team to report against targets they cannot influence. Where KIM's health is affected by external factors, those are captured as context in the action plans of the relevant internal KPIs.

KPIs are reviewed quarterly and updated whenever architectural changes affect what is measurable or what matters to the business.

## KPI Overview

The table below gives a concise overview of all KPIs. The ID in each row links to the full definition, thresholds, and action plans in the KPI Details section below.

- **What is measured** – the technical signal being tracked.
- **What it represents** – the operational or product-level meaning of that signal.
- **Business value** – why this matters from a customer and business perspective.

| ID | KPI Name | Category | What is measured | What it represents | Business value |
|----|----------|----------|------------------|--------------------|----------------|
| [KPI-1](#kpi-1--kim-processing-duration) | KIM Processing Duration | Performance | p50 and p95 time spent in KIM-controlled provisioning steps (Shoot submission, bootstrapper, configuration) | How long KIM itself takes to process a provisioning request, excluding Gardener reconciliation time | Identifies slowdowns in KIM's own logic — queue saturation, slow bootstrapper installation, or rate-limited API calls — independently of Gardener's speed. |
| [KPI-2](#kpi-2--gardener-shoot-reconciliation-duration) | Gardener Shoot Reconciliation Duration | Performance | p50 and p95 time Gardener takes to reconcile a Shoot from submitted to ready | How long KIM waits for Gardener to provision the cloud infrastructure and cluster control plane | Tracks Gardener-side performance independently of KIM. A rising p95 signals Gardener seed saturation or regional capacity constraints, enabling prompt escalation with concrete data. |
| [KPI-3](#kpi-3--pending-runtime-duration) | Pending Runtime Duration | Performance | Number of Runtime CRs stuck in `Pending` state longer than 40 minutes | "Silent failures" — runtimes not reporting errors but also not making progress | Catches the scenario where KIM is not reporting a failure but the customer's cluster remains unavailable. Proactive detection prevents prolonged invisible outages. |
| [KPI-4](#kpi-4--kubeconfig-rotation-success-rate) | Kubeconfig Rotation Success Rate | Security | Number of kubeconfigs approaching or past expiry without successful rotation | Whether KIM is fulfilling its security obligation to rotate credentials before they expire | An expired kubeconfig means the corresponding cluster is inaccessible from the control plane. This is a direct security and availability violation with regulatory implications. |
| [KPI-5](#kpi-5--work-queue-depth) | Work Queue Depth | Scalability | Number of items waiting in the reconciliation work queues for the `runtime` and `gardenercluster` controllers | Whether KIM's controller workers can keep up with the incoming workload | A growing queue means new provisioning requests are being delayed. This KPI drives capacity planning and informs scaling decisions before customers are impacted. |
| [KPI-6](#kpi-6--kim-pod-availability) | KIM Pod Availability | Availability | Percentage of time during which at least one KIM Pod passes its readiness probe | Whether KIM is running and capable of processing requests | KIM is the single point of automation for all Kyma cluster provisioning. Zero pod availability means zero provisioning throughput and no kubeconfig rotations — directly halting the business. |
| [KPI-7](#kpi-7--test-coverage) | Test Coverage | Code Quality | Percentage of KIM Go code covered by unit and integration tests (CI measurement) | The team's ability to detect regressions before they reach production | Regressions in KIM's FSM logic or error-recovery paths can silently break provisioning for customers. Coverage is a leading indicator of software quality and long-term maintainability. |
| [KPI-8](#kpi-8--gardener-attributed-provisioning-failure-rate) | Gardener-Attributed Provisioning Failure Rate | Reliability | Share of terminal `Failed` Runtime CRs whose last condition reason is `GardenerErr` or `SeedNotFound`, as a percentage of all terminal outcomes | How often provisioning failures are caused by Gardener infrastructure issues rather than KIM | Separates Gardener-side failures from KIM-side failures in the overall provisioning picture. Without this split, the team cannot distinguish problems it owns from problems it must escalate. |
| [KPI-9](#kpi-9--kim-attributed-provisioning-failure-rate) | KIM-Attributed Provisioning Failure Rate | Reliability | Share of terminal `Failed` Runtime CRs whose last condition reason is a KIM-owned error code (`ConversionErr`, `CreationErr`, `AuditLogErr`, `OidcConfigurationErr`, `ConfigMapErr`, `KubernetesErr`, `CustomAuditLogErr`, `CredentialsCopyErr`, bootstrapper and registry-cache errors), as a percentage of all terminal outcomes | How often provisioning failures are caused by KIM's own code, configuration, or dependencies it manages directly | Holds the KIM team directly accountable for the failures it can fix. A rising KIM-attributed rate is an unambiguous signal to look inward — at code bugs, configuration gaps, or missing test coverage. |

¹ `infrastructure_manager_provisioning_duration_seconds` does not yet exist. See the gap documented in §9.1 of the [Reconciliation Observability Reference](./reconciliation-observability.md). Until it is implemented, KIM Processing Duration (KPI-1) and Gardener Shoot Reconciliation Duration (KPI-2) are approximated from KIM log timestamps and Kubernetes Events.

## KPI Details

### KPI-1 - KIM Processing Duration

**Definition:** The p50 and p95 time spent exclusively in KIM-controlled provisioning steps — from when KIM first receives a Runtime CR to when the Shoot creation request is accepted by Gardener, plus the time KIM spends after Gardener confirms the Shoot is ready (bootstrapper installation, OIDC configuration, ConfigMap application, audit-log setup, registry cache configuration) — until the Runtime CR reaches `Ready` state. Excludes the time Gardener spends reconciling the Shoot (see KPI-2).

**Why this KPI:** End-to-end provisioning time mixes Gardener's reconciliation duration (outside KIM's control) with time spent in KIM's own processing steps (fully within KIM's control). Separating them makes it possible to identify whether a slowdown is caused by KIM's own logic — for example, work queue saturation, slow bootstrapper installation, or rate-limited API calls — versus Gardener infrastructure delays. This KPI tracks only the time the team can directly improve.

**KIM-controlled phases:**

| Phase | Expected duration |
|-------|------------------|
| Shoot spec conversion and submission | < 1 min |
| Waiting for Shoot acceptance (KIM → Gardener handoff) | ~1 min |
| Bootstrapper installation | 2–5 min |
| OIDC, ConfigMap, audit-log, registry-cache configuration | < 2 min |
| **Total KIM processing (expected)** | **~5–8 min** |

**How to measure:**

Once `infrastructure_manager_provisioning_duration_seconds{result, provider, phase}` is implemented with a `phase` label distinguishing KIM steps from Gardener wait time, use:
```promql
# p50 KIM processing time (seconds)
histogram_quantile(0.50, sum by (le) (rate(infrastructure_manager_provisioning_duration_seconds_bucket{result="success", phase="kim"}[1h])))

# p95 KIM processing time (seconds)
histogram_quantile(0.95, sum by (le) (rate(infrastructure_manager_provisioning_duration_seconds_bucket{result="success", phase="kim"}[1h])))
```

Until the metric is available, approximate by measuring time between FSM state transitions in KIM logs: from `state=Pending` (Shoot submitted) to `ShootCreationCompleted`, and from `ShootReady` to `ConfigurationCompleted`.

**Thresholds:**

| Level | p50 | p95 |
|-------|-----|-----|
| Target | ≤ 8 min | ≤ 15 min |
| Warning | 8–15 min | 15–25 min |
| Critical | > 15 min | > 25 min |

**Actions when Warning threshold is breached:**
1. Check `workqueue_depth{name="runtime"}` — sustained high depth means KIM workers are saturated; consider increasing `--runtime-ctrl-workers-cnt`.
2. Check whether the bootstrapper is slow: look for runtimes with `RuntimeBootstrapperInstallationInProgress` state lasting > 10 minutes.
3. Check `rate(rest_client_requests_total{code=~"4.."}[5m])` for rate-limiting from the KCP Kubernetes API.
4. Identify if the slowdown is concentrated on a specific provider or region using the Runtime CR states table in the Plutono dashboard.

**Actions when Critical threshold is breached:**
1. If work queue saturation is the cause, increase `--runtime-ctrl-workers-cnt` and restart KIM Pods as a temporary mitigation.
2. If the bootstrapper is stalling consistently, check bootstrapper component logs on the affected runtimes and open a tracking issue.
3. If configuration steps (OIDC, audit-log) are slow, check KIM's converter config for missing mappings causing retries.

### KPI-2 - Gardener Shoot Reconciliation Duration

**Definition:** The p50 and p95 time Gardener takes to reconcile a Shoot from submitted to ready — the period KIM spends waiting after handing off the Shoot creation request to Gardener, until Gardener signals the Shoot is reconciled and the cluster is accessible.

**Why this KPI:** Gardener Shoot reconciliation (provisioning the cloud infrastructure, control plane, and worker nodes) accounts for the largest share of end-to-end provisioning time. KIM cannot speed up this phase, but it must observe it: a rising p95 is a signal of Gardener seed saturation, regional capacity constraints, or Gardener-side performance regressions. Tracking this separately from KIM processing time (KPI-1) lets the team report accurately on where time is being spent and escalate to the Gardener team with concrete data.

**Gardener-controlled phase:**

| Phase | Expected duration |
|-------|------------------|
| Gardener Shoot reconciliation (infra + control plane + workers) | 10–20 min |

**How to measure:**

Once `infrastructure_manager_provisioning_duration_seconds{result, provider, phase}` is implemented with a `phase=gardener` label, use:
```promql
# p50 Gardener reconciliation time (seconds)
histogram_quantile(0.50, sum by (le) (rate(infrastructure_manager_provisioning_duration_seconds_bucket{result="success", phase="gardener"}[1h])))

# p95 Gardener reconciliation time (seconds)
histogram_quantile(0.95, sum by (le) (rate(infrastructure_manager_provisioning_duration_seconds_bucket{result="success", phase="gardener"}[1h])))
```

Until the metric is available, approximate by measuring the time a Runtime CR spends in the `ShootCreationCompleted` → waiting-for-Shoot-ready window, using KIM logs filtered by shoot name and state transitions.

**Thresholds:**

| Level | p50 | p95 |
|-------|-----|-----|
| Target | ≤ 20 min | ≤ 35 min |
| Warning | 20–30 min | 35–50 min |
| Critical | > 30 min | > 50 min |

**Actions when Warning threshold is breached:**
1. Check whether the slowdown is global (all providers/regions) or isolated (single seed or region).
2. Check Gardener seed status for the affected regions using the Gardener dashboard or SRE contacts.
3. Identify if a burst of provisioning requests arrived simultaneously — Gardener queues can back up under load.
4. Open a tracking issue against the Gardener team with affected shoot names, regions, and observed durations.

**Actions when Critical threshold is breached:**
1. Contact the Gardener team with the evidence (shoot names, regions, duration data).
2. Coordinate with KEB to stagger new provisioning requests in the affected regions to reduce Gardener queue pressure.
3. Track whether the issue resolves after Gardener team intervention and document in the post-incident review.

### KPI-3 - Pending Runtime Duration

**Definition:** The number of Runtime CRs that have been in `status.state = Pending` for longer than the expected provisioning window (> 40 minutes).

**Why this KPI:** A Runtime stuck in `Pending` for an abnormally long time is either waiting on a slow Gardener operation or has encountered a state from which it cannot progress but has not yet entered `Failed`. This is the "silent failure" scenario - KIM is not reporting an error, but the customer's cluster is not ready. This KPI catches these cases proactively.

**How to measure:**

Currently approximated by correlating log timestamps (when `state=Pending` was first set) against the current time. Once the end-to-end duration metric (KPI-1) is available, use the following query:

```promql
# Runtimes stuck in Pending > 40 minutes (derived once duration metric exists)
infrastructure_manager_runtime_pending_duration_seconds > 2400
```

Until then: alert on Runtimes in `Pending` state combined with absence of recent log activity for that runtimeID over a 40-minute window.

**Thresholds:**

| Level | Stuck Runtimes | Meaning |
|-------|----------------|---------|
| Target | 0 | All provisioning within expected duration |
| Warning | ≥ 1 Runtime Pending > 40 min | Potentially stuck; investigate |
| Critical | ≥ 1 Runtime Pending > 90 min | Definitely stuck; incident |

**Actions when Warning threshold is breached:**
1. Identify the stuck Runtime from the Plutono dashboard "Runtime CR states" table.
2. Run `kubectl describe runtime <name> -n kcp-system` and check the last condition transition time and reason.
3. Check the corresponding Gardener Shoot: `kubectl get shoot <shoot-name> -n <project-namespace> -o jsonpath='{.status.lastOperation}'`.
4. Check whether the reconciliation suspension annotation is present: `operator.kyma-project.io/suspend-patch-reconciliation`.
5. If the Shoot is stuck in Gardener, escalate to the Gardener team.
6. If the bootstrapper is stuck (`RuntimeBootstrapperInstallationInProgress` > 30 min), check bootstrapper logs on the Kyma runtime.

**Actions when Critical threshold is breached:**
1. Follow the investigation steps listed for the Warning threshold.
2. If Gardener has no information about the Shoot or the Shoot is in `Error` state, consider deleting the Runtime CR and re-provisioning (coordinate with KEB team).

### KPI-4 - Kubeconfig Rotation Success Rate

**Definition:** The percentage of kubeconfigs that are successfully rotated before their expiry deadline, measured as the proportion of kubeconfigs that never reach an expiration state.

**Why this KPI:** Kubeconfig rotation is a core security requirement (QS-S1). An expired kubeconfig means the corresponding Kyma cluster is inaccessible from the control plane. This is a direct security and availability violation. The GardenerCluster controller must rotate kubeconfigs before expiry; failure to do so within the rotation window is a KIM defect.

**How to measure:**

Monitor kubeconfigs approaching expiry without having been rotated:
```promql
# Kubeconfigs expiring within the next 2 hours (warning)
count(infrastructure_manager_im_kubeconfig_expiration < (time() + 7200))

# Kubeconfigs already expired
count(infrastructure_manager_im_kubeconfig_expiration < time())
```

Rotation health is also visible using `infrastructure_manager_im_gardener_clusters_state`:
```promql
# GardenerClusters not in a healthy state
sum(infrastructure_manager_im_gardener_clusters_state) by (state)
```

**Thresholds:**

| Level | Condition | Meaning |
|-------|-----------|---------|
| Target | 0 kubeconfigs expiring within rotation window | All rotations on schedule |
| Warning | ≥ 1 kubeconfig expiring within 2 hours | Rotation delayed; investigate |
| Critical | ≥ 1 kubeconfig expired (`expiration < time()`) | Security violation; immediate action |

**Actions when Warning threshold is breached:**
1. Identify the affected runtimes: `infrastructure_manager_im_kubeconfig_expiration < (time() + 7200)` - note the `runtimeId` and `shoot` labels.
2. Check the GardenerCluster CR for the affected runtime: `kubectl describe gardenercluster <name> -n kcp-system`.
3. Check KIM logs for GardenerCluster controller errors: filter by shoot name.
4. Check whether the GardenerCluster controller workers are saturated: `workqueue_depth{name="gardenercluster"}`.
5. If a specific GardenerCluster CR is stuck, trigger manual re-reconciliation by patching an annotation.

**Actions when Critical threshold is breached:**
1. Manually trigger kubeconfig rotation by adding the `operator.kyma-project.io/force-kubeconfig-rotation: "true"` annotation to the affected GardenerCluster CR. This uses the controller's normal reconciliation path to fetch and publish the replacement, avoiding credential gaps that could occur from deleting the Secret directly.
2. Conduct a post-incident review to understand why the rotation window was missed.

### KPI-5 - Work Queue Depth

**Definition:** The number of items waiting in the reconciliation work queue for the `runtime` and `gardenercluster` controllers at any given moment.

**Why this KPI:** Queue depth is the primary scalability signal. When the queue grows faster than workers can drain it, new provisioning requests are delayed and customer-visible latency increases. A persistently non-zero queue depth means KIM is operating above its steady-state processing capacity. This KPI directly informs scaling decisions.

**How to measure:**
```promql
workqueue_depth{name="runtime"}
workqueue_depth{name="gardenercluster"}
```

Also consider queue wait latency:
```promql
rate(workqueue_queue_duration_seconds_sum{name="runtime"}[5m])
/ rate(workqueue_queue_duration_seconds_count{name="runtime"}[5m])
```

**Thresholds:**

| Level | Depth | Meaning |
|-------|-------|---------|
| Target | 0–5 | Normal; small transient bursts acceptable |
| Warning | 6–25 | Growing backlog; monitor closely |
| Critical | > 25 | Workers saturated; provisioning is delayed |

**Actions when Warning threshold is breached:**
1. Monitor whether the queue is draining (transient burst) or growing (sustained saturation).
2. Check `controller_runtime_max_concurrent_reconciles` - verify worker count matches expectations.
3. Check CPU and memory usage of KIM Pods. If resource-constrained, adjust Pod resource limits.
4. Check whether a specific provider or region is contributing a disproportionate number of items (burst provisioning event).

**Actions when Critical threshold is breached:**
1. If the queue does not drain within 30 minutes of mitigation, increase `--runtime-ctrl-workers-cnt` and restart KIM Pods.
2. If a batch provisioning event is the cause, coordinate with KEB to stagger requests.

### KPI-6 - KIM Pod Availability

**Definition:** The percentage of the rolling 24-hour window during which at least one KIM Pod passes its readiness probe.

**Why this KPI:** KIM is a single-point-of-automation for all Kyma cluster provisioning and kubeconfig rotation. If all KIM Pods are unavailable, no new clusters can be provisioned, no kubeconfigs are rotated (introducing a security risk over time), and no cluster updates are applied. Pod availability is the foundation on which all other KPIs depend.

**How to measure:**

Compute availability from a recording rule that tracks whether any KIM Pod is ready:
```promql
# Rolling 24-hour availability (requires a recording rule: kim_any_pod_ready)
avg_over_time(kim_any_pod_ready[24h:]) * 100
```

Use the instantaneous readiness query separately for outage alerting:
```promql
# Instantaneous: 1 = at least one pod ready, 0 = full outage
max(kube_pod_status_ready{namespace="kcp-system", pod=~"infrastructure-manager-.*", condition="true"})
```

The recording rule `kim_any_pod_ready` should evaluate `max(kube_pod_status_ready{namespace="kcp-system", pod=~"infrastructure-manager-.*", condition="true"})` at a 1-minute interval.

**Thresholds:**

| Level | Condition | Meaning |
|-------|-----------|---------|
| Target | ≥ 1 Pod ready at all times | Full availability |
| Warning | Brief gap < 5 min (for example, rolling update) | Expected; monitor |
| Critical | No ready Pod for > 5 min | Full outage; immediate action |

**Actions when Warning threshold is breached:**
1. Check Pod status: `kubectl get pods -n kcp-system -l control-plane=infrastructure-manager`.
2. Check Pod logs for crash reasons: `kubectl logs -n kcp-system <pod-name> --previous`.
3. Check whether a rolling update is in progress - expected disruption is acceptable.
4. Verify liveness probe endpoint `:8081/healthz` responds.

**Actions when Critical threshold is breached:**
1. Check node health for the nodes hosting KIM Pods.
2. Check for OOMKill events: `kubectl describe pod -n kcp-system <pod-name>`.
3. If the Pod cannot start, roll back to the last known-good image.
4. Notify all dependent teams (KEB, SRE) that provisioning is suspended until recovery.

### KPI-7 - Test Coverage

**Definition:** Percentage of KIM Go code (excluding generated files and test files themselves) covered by unit and integration tests.

**Why this KPI:** KIM's FSM-based reconciler has complex branching across provisioning, patching, deletion, and error-recovery paths. Low coverage in these areas means regressions ship silently. This KPI tracks progress in closing test gaps - particularly in error recovery, deletion paths, and FSM state transitions - and maintains the discipline needed to keep the codebase maintainable long-term.

**How to measure:**

Run in CI on every pull request:
```bash
go test ./... -coverprofile cover.out
go tool cover -func cover.out
```

Coverage is reported per package and as an aggregate. Tracked as a trend over releases.

**Thresholds:**

| Level | Value | Meaning |
|-------|-------|---------|
| Target | ≥ 80% | Healthy coverage |
| Warning | 70% – 79% | Coverage slipping; add tests before next feature |
| Critical | < 70% | Coverage too low; freeze new features until restored |

**Actions when Warning threshold is breached:**
1. Review recent PRs that reduced coverage - identify which paths are untested.
2. Prioritize covering error paths: FSM permanent failure transitions, deletion/finalizer cleanup, Gardener API error handling.
3. Add missing tests before merging the next feature PR.

**Actions when Critical threshold is breached:**
1. Freeze new feature work until coverage is restored above 70%.
2. Identify and resolve the largest uncovered blocks as explicit sprint tasks.
3. Treat as a quality incident - assign an owner and due date.

### KPI-8 - Gardener-Attributed Provisioning Failure Rate

**Definition:** The share of terminal `Failed` Runtime CRs whose last condition reason is `GardenerErr` or `SeedNotFound`, expressed as a percentage of all provisioning attempts that reached a terminal state (`Ready` or `Failed`) in the measurement window.

**Why this KPI:** The overall provisioning success rate mixes Gardener-caused and KIM-caused failures, making it impossible to attribute accountability or trigger the right escalation path. When provisioning degrades, the team needs to know immediately whether to look inward (KIM bug or misconfiguration) or escalate outward (Gardener infrastructure issue). Without this split, root-cause analysis is slower and accountability is blurred. This KPI tracks the Gardener-caused share so the team can escalate promptly and correctly.

**Attribution boundary — Gardener-caused reasons:**

| Condition Reason | Meaning |
|-----------------|---------|
| `GardenerErr` | Gardener API returned an error when KIM submitted or updated a Shoot resource |
| `SeedNotFound` | Gardener has no suitable seed available for the requested region or provider |

All other `Failed` condition reasons are attributed to KIM (see KPI-9).

**How to measure:**

This KPI requires the `reason` label on `infrastructure_manager_im_runtime_state`. Once available (see Missing Metrics section), use:

```promql
# Gardener-attributed failure rate
sum(infrastructure_manager_im_runtime_state{state="Failed", reason=~"GardenerErr|SeedNotFound"})
/
(
  sum(infrastructure_manager_im_runtime_state{state="Failed"})
  + sum(infrastructure_manager_im_runtime_state{state="Ready"})
)
* 100
```

Until the `reason` label is available, derive attribution from the condition `reason` field on the Runtime CR:

```bash
kubectl get runtimes -n kcp-system -o json \
  | jq '[.items[] | select(.status.state=="Failed")
         | .status.conditions[-1].reason]
         | group_by(.) | map({reason: .[0], count: length})'
```

**Thresholds:**

| Level | Value | Meaning |
|-------|-------|---------|
| Target | < 1% | Gardener infrastructure is stable |
| Warning | 1–5% | Elevated Gardener failures; monitor and escalate if persisting |
| Critical | > 5% | Systemic Gardener issue; escalate immediately |

**Actions when Warning threshold is breached:**
1. Identify the specific reason distribution: how many are `GardenerErr` vs `SeedNotFound`?
2. For `SeedNotFound`: check Gardener seed availability for the affected regions. Coordinate with the Gardener team.
3. For `GardenerErr`: check the Gardener API server health and review KIM logs for the specific API error responses.
4. Open a tracking issue against the Gardener team with the affected shoot names, regions, and error details.
5. Monitor whether the rate is rising or stable — a stable rate may reflect a known Gardener capacity constraint; a rising rate indicates an ongoing incident.

**Actions when Critical threshold is breached:**
1. Contact the Gardener team immediately with a list of affected shoots, regions, and the specific error messages from KIM logs.
2. Coordinate with KEB to suspend new provisioning requests in the affected regions until Gardener confirms recovery.
3. Track the duration and resolution in the post-incident review.

### KPI-9 - KIM-Attributed Provisioning Failure Rate

**Definition:** The share of terminal `Failed` Runtime CRs whose last condition reason is a KIM-owned error code, expressed as a percentage of all provisioning attempts that reached a terminal state (`Ready` or `Failed`) in the measurement window.

**Why this KPI:** This is the counterpart to KPI-8. Where KPI-8 measures failures the team must escalate, this KPI measures failures the team must fix. A rising KIM-attributed rate is an unambiguous signal to look inward — at code defects, configuration gaps, or missing audit-log/OIDC mappings. Because this rate is entirely within the team's accountability, it has no external excuse: every percentage point here is a problem the team owns and must resolve.

**Attribution boundary — KIM-caused reasons:**

| Condition Reason | Meaning |
|-----------------|---------|
| `ConversionErr` | KIM's converter failed to produce a valid Shoot spec from the Runtime CR |
| `CreationErr` | KIM failed to submit a valid Shoot creation request (not a Gardener-side rejection) |
| `AuditLogErr` | Missing or invalid audit-log tenant mapping in KIM's configuration |
| `CustomAuditLogErr` | Custom audit-log shoot configuration could not be applied |
| `CredentialsCopyErr` | KIM failed to copy audit-log read credentials |
| `OidcConfigurationErr` | KIM failed to apply OIDC configuration to the shoot |
| `ConfigMapErr` | KIM failed to apply a required ConfigMap to the shoot |
| `KubernetesErr` | KIM encountered a Kubernetes API error on the KCP cluster (not Gardener) |
| `RuntimeBootstrapperInstallationFailed` | The runtime bootstrapper installation managed by KIM failed |
| `RuntimeBootstrapperUpgradeFailed` | The runtime bootstrapper upgrade managed by KIM failed |
| `RuntimeBootstrapperConfigurationFailed` | The runtime bootstrapper configuration managed by KIM failed |
| `RegistryCacheError` | KIM failed to configure the registry cache extension |
| `RegistryCacheGardenClusterConfigurationFailed` | KIM failed to configure the registry cache on the Gardener cluster |

**How to measure:**

This KPI requires the `reason` label on `infrastructure_manager_im_runtime_state`. Once available (see Missing Metrics section), use:

```promql
# KIM-attributed failure rate (complement of Gardener-attributed failures)
sum(infrastructure_manager_im_runtime_state{state="Failed", reason!~"GardenerErr|SeedNotFound"})
/
(
  sum(infrastructure_manager_im_runtime_state{state="Failed"})
  + sum(infrastructure_manager_im_runtime_state{state="Ready"})
)
* 100
```

Until the `reason` label is available, derive attribution from the condition `reason` field on the Runtime CR (same approach as KPI-8, selecting for non-Gardener reasons).

**Thresholds:**

| Level | Value | Meaning |
|-------|-------|---------|
| Target | < 0.5% | KIM's own logic is functioning correctly |
| Warning | 0.5–2% | Elevated KIM-caused failures; investigate root cause |
| Critical | > 2% | Systemic KIM defect or misconfiguration; incident |

**Actions when Warning threshold is breached:**
1. Identify which reason codes are driving the failures using the attribution table above.
2. For configuration errors (`AuditLogErr`, `OidcConfigurationErr`, `ConfigMapErr`): check KIM's converter config and tenant mappings; apply the missing configuration and re-trigger the affected Runtime CRs.
3. For code errors (`ConversionErr`, `CreationErr`, `KubernetesErr`): review KIM logs and recent deployments; if a new release introduced the regression, evaluate rollback.
4. For bootstrapper or registry-cache errors: check the respective component logs on the affected runtime; determine whether the issue is in KIM's installation logic or in the component itself.
5. Assign an owner and open a tracking issue within 4 hours.

**Actions when Critical threshold is breached:**
1. If the rate spiked after a recent KIM deployment, roll back immediately.
2. For configuration-class failures affecting many runtimes (for example, a missing audit-log mapping), apply the fix to KIM's config and restart the controller to re-trigger all affected CRs.
3. Prepare a post-incident review and add regression test coverage for the failure path.

## Review Process and Stakeholder Alignment

### Regular KPI Review

The team conducts a quarterly KPI review covering the following:

- **Status review** - traffic-light status for all KPIs against their targets.
- **Trend analysis** - which KPIs are improving, stable, or degrading over time?
- **Action item follow-up** - were action items from the previous quarter completed?
- **Stakeholder session** - Varban and Artur are invited to the quarterly review to:
   - Validate that the KPIs still reflect business objectives and management expectations.
   - Raise new requirements or adjust thresholds based on customer feedback.
   - Review open incidents and their resolution quality.

In addition, a weekly dashboard review is conducted during the team sync to catch emerging issues early.

| Activity | Frequency | Owner |
|----------|-----------|-------|
| KPI dashboard review | Weekly (team sync) | KIM team lead |
| Quarterly KPI review (full) | Quarterly | KIM team + Varban + Artur |
| Threshold review | Quarterly | KIM team + Varban + Artur |
| Alert rule validation | Each KIM release | On-call engineer |
| KPI document update | As architecture changes | PR author + reviewer |

### Stakeholders

| Stakeholder | Role | Interest |
|-------------|------|---------|
| Varban | Management | Business impact, escalation thresholds, customer SLA alignment |
| Artur | Management | Product health, roadmap prioritization, incident response expectations |
| KIM team | Engineering | Technical accuracy, measurability, operational feasibility |
| KEB team | Dependent service | Provisioning success rate and duration directly affect KEB's own SLA |
| SRE / Platform Ops | Operations | Alert fatigue, actionability, on-call response clarity |
| L3 Support | Incident response | Failure breakdown, runbook availability, signal-to-noise ratio |

### Feedback Loop

This document is a living specification. Changes to KPI definitions, thresholds, or action plans must proceed as follows:

- Proposed as a pull request to this file.
- Reviewed by at least one team member and one stakeholder (Varban or Artur) before merging.
- Announced to the team at the next standup after merging.

### Continuous Improvement Commitment

The KPIs defined here support continuous improvement in the following ways:

- **Proactive issue identification:** Real-time alerting on warning thresholds catches degradation before it becomes customer-visible.
- **Transparency across teams:** The shared dashboard and quarterly review ensure reliability and quality are visible to all stakeholders, not just engineers.
- **Learning from incidents:** KIM Pod availability tracking (KPI-6) and post-mortems feed directly into improvements to runbooks, alerting, and architecture.
- **Shared understanding:** KPI definitions, measurement methods, and action plans are documented here so any team member can interpret a metric consistently and act without ambiguity.

KPI thresholds marked as "Target" represent the agreed operating standard. Breaching a "Warning" threshold does not require escalation to management unless the condition persists beyond the stated action window. Breaching a "Critical" threshold triggers the standard incident process; stakeholder communication is handled by the on-call engineer on a case-by-case basis.

## Missing Metrics - Implementation Priority

Several KPIs in this document reference metrics that do not yet exist. Their implementation is tracked in [Reconciliation Observability Reference](./reconciliation-observability.md).

| Missing Metric | Affects KPIs | Priority |
|----------------|-------------|----------|
| `infrastructure_manager_provisioning_duration_seconds` with `phase` label | KPI-1, KPI-2 | High |
| `reason` label on `infrastructure_manager_im_runtime_state` | KPI-8, KPI-9 | High |
| `infrastructure_manager_runtime_pending_duration_seconds` | KPI-3 | Medium |

Until these metrics are implemented, the affected KPIs are measured through log analysis or approximated using available signals as described in each KPI section.

## References

- [Reconciliation Observability Reference](./reconciliation-observability.md)
- [KIM Configuration Parameters](./operator/kim-configuration.md)
- [Quality Requirements](./contributor/architecture/01-100-quality-requirements.md)
- [Introduction and Goals](./contributor/architecture/01-10-introduction-and-goals.md)
- [Plutono Dashboard: Infrastructure Manager](https://plutono.cp.kyma.cloud.sap/d/R0wzpHTSk/infrastructure-manager) (internal, requires SAP access)
- [Metrics source: internal/controller/metrics/metrics.go](../internal/controller/metrics/metrics.go)

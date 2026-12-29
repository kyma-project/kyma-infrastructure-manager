# System Scope and Context

## Business Context

Kyma Infrastructure Manager (KIM) sits between Kyma Environment Broker (KEB) and the Gardener infrastructure provisioning system. The diagram below shows the system boundary and all external communication partners.

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                         Kyma Control Plane (KCP cluster)                    │
│                                                                             │
│   ┌─────────────────┐     Runtime CR      ┌────────────────────────────┐    │
│   │  Kyma           │ ──────────────────> │                            │    │
│   │  Environment    │                     │   Kyma Infrastructure      │    │
│   │  Broker (KEB)   │ <────────────────── │   Manager (KIM)            │    │
│   └─────────────────┘  status.state /     │                            │    │
│                          conditions       └────────────┬───────────────┘    │
│                                                        │                    │
└────────────────────────────────────────────────────────│────────────────────┘
                                                         │
              ┌──────────────────────────────────────────┼──────────────────┐
              │                                          │                  │
              ▼                                          ▼                  ▼
  ┌───────────────────────┐          ┌────────────────────────┐  ┌──────────────────┐
  │  Gardener API Server  │          │  Kyma Cluster          │  │  Runtime Watcher │
  │  (Garden cluster)     │          │  (Shoot Kubernetes     │  │  (event source   │
  │                       │          │   Runtime)             │  │   for Kyma CRs)  │
  │  - Shoot resources    │          │                        │  └──────────────────┘
  │  - SecretBindings     │          │  - RegistryCacheConfig │
  │  - Kubeconfig secrets │          │  - kyma-system NS      │
  └───────────────────────┘          │  - ClusterRoleBindings │
                                     │  - OIDC ConfigMaps     │
                                     └────────────────────────┘
```

| Communication Partner        | Input to KIM                                                   | Output from KIM                                                          |
|------------------------------|----------------------------------------------------------------|--------------------------------------------------------------------------|
| KEB | Runtime custom resource (CR) (create / update / delete) in `kcp-system` namespace    | `Runtime.status.state`, `status.conditions`, kubeconfig Secret           |
| Gardener API Server          | Shoot status, shoot last operation, Shoot errors               | Shoot CR (create / patch / delete), deletion confirmation annotation     |
| Kyma cluster                  | `RegistryCacheConfig` CR, bootstrap deployment status          | `kyma-system` namespace, ClusterRoleBindings, OIDC ConfigMaps, kubeconfig Secret, Runtime Bootstrapper manifests |
| Runtime Watcher              | Change notifications for Kyma resources                         | (none; used as a trigger to re-reconcile the Runtime CR)                 |

## Technical Context

KIM communicates with the following distinct Kubernetes API servers using different client configurations:

| Channel                          | Protocol / Transport                        | Authentication                           | Rate Limiting                          |
|----------------------------------|---------------------------------------------|------------------------------------------|----------------------------------------|
| KCP cluster (own namespace)      | Kubernetes in-cluster config                | ServiceAccount (mounted token)           | Default controller-runtime limits       |
| Gardener project namespace       | REST over HTTPS; kubeconfig from file/Secret| kubeconfig provided using `--gardener-kubeconfig-path` | Configurable QPS (`--gardener-ratelimiter-qps`, default 5) and burst (`--gardener-ratelimiter-burst`, default 10) |
| Kyma cluster                      | REST over HTTPS; dynamic kubeconfig         | Admin kubeconfig from Garden-generated Secret | Per-reconciliation client, no shared pool |

**Feature flag channels:**

| Flag                                        | Default | Effect                                                           |
|---------------------------------------------|---------|------------------------------------------------------------------|
| `--registry-cache-config-controller-enabled`| `false` | Enables the Registry Cache Config Controller and Kyma cluster polling     |
| `--runtime-bootstrapper-enabled`            | `false` | Enables the Runtime Bootstrapper installer step in the FSM       |
| `--runtime-bootstrapper-kcp-cluster-trust-bundle` | `""` | When set (with `--runtime-bootstrapper-enabled`), copies the ClusterTrustBundle to Kyma clusters and enables the `ClusterTrustBundle` and `ClusterTrustBundleProjection` feature gates and the `certificates.k8s.io/v1beta1/clustertrustbundles` API on the Shoot. The kubelet `ClusterTrustBundle` feature gate is enabled only for Kubernetes >= 1.35 (the effective Shoot version: the Runtime CR version or the default version, or the current Shoot version if auto-update has advanced it) |
| `--api-server-acl-enabled`                  | `false` | Enables API server ACL configuration in the FSM patch step       |
| `--audit-log-mandatory`                     | `true`  | Causes provisioning to fail if no audit log config is found      |
| `--falco-enabled`                           | `false` | Enables configuring the `shoot-falco-service` extension on the Shoot         |

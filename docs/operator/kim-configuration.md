# Kyma Infrastructure Manager Configuration

| Parameter | Description | Default |
|-----------|-------------|---------|
| **-api-server-acl-enabled** | Enables the Shoot API server ACL extender, which restricts access to the API server to a defined set of CIDRs. | `false` |
| **-audit-log-mandatory** | Enables strict mode for audit log configuration. When this feature is enabled, a Shoot cluster is only created when an audit-log tenant exists (this is defined in the audit-log mapping configuration file). | `true` |
| **-converter-config-filepath string** | File path to the Gardener Shoot converter configuration. | `/converter-config/converter_config.json` |
| **-dedicated-audit-logging-enabled** | Enables dedicated BTP audit logging infrastructure for provisioned Kyma runtimes. When this feature is enabled, it integrates with the Kyma Audit Log Manager to provide self-service access to runtime audit logs. | `false` |
| **-gardener-cluster-ctrl-workers-cnt int** | Number of workers running in parallel for Gardener Cluster Controller. The number of parallel workers has an impact on the number of requests sent to the Gardener cluster. | `25` |
| **-gardener-ctrl-reconcilation-timeout duration** | Timeout duration for reconciling a kubeconfig for Gardener Cluster Controller. The reconciliation of a kubeconfig is cancelled when this timeout is reached. | `1m0s` |
| **-gardener-kubeconfig-path string** | Path to the kubeconfig file that KIM uses to access the Gardener cluster. | `/gardener/kubeconfig/kubeconfig` |
| **-gardener-project-name string** | Name of the Gardener project that is used for storing Shoot definitions. | `gardener-project` |
| **-gardener-ratelimiter-burst int** | Gardener client rate limiter burst for Runtime Controller. The burst value allows for more requests than the QPS limit for short periods (see https://cloud.google.com/config-connector/docs/how-to/customize-controller-manager-rate-limit). | `5` |
| **-gardener-ratelimiter-qps int** | Gardener client rate limiter QPS (queries per second) for Runtime Controller. QPS has a direct impact on the load produced for the Gardener cluster (see https://cloud.google.com/config-connector/docs/how-to/customize-controller-manager-rate-limit). | `5` |
| **-gardener-request-timeout duration** | Timeout duration for Gardener client for Runtime Controller. Requests to the Gardener cluster are cancelled when this timeout is reached. | `3s` |
| **-health-probe-bind-address string** | The address the probe endpoint binds to. Kubernetes uses the probe endpoint to determine the health state of the application process. | `:8081` |
| **-kubeconfig string** | Paths to a kubeconfig. Only required if out-of-cluster. | None |
| **-kubeconfig-expiration-time duration** | Expiration time is the maximum age of a Shoot kubeconfig until it is considered invalid. | `24h0m0s` |
| **-leader-elect** | Enable leader election for the controller manager to ensure there is only one active controller manager. | `false` |
| **-metrics-bind-address string** | The address the metric endpoint binds to. Monitoring and alerting tools can use this endpoint to collect application-specific metrics during runtime. | `:8080` |
| **-minimal-rotation-time float** | The ratio determines the minimal time that must pass to rotate the kubeconfig of Shoot clusters. For example, if **kubeconfig-expiration-time** is set to `24h` and **minimal-rotation-time** is set to `0.5`, then the next reconciliation after 12 hours triggers the rotation. | `0.6` |
| **-network-restriction-enabled** | Enables network restriction on the project scope. | `true` |
| **-registry-cache-config-controller-enabled** | Enables Registry Cache config controller. | `false` |
| **-registry-cache-listener-port string** | Port for the Registry Cache listener to listen on. | `8082` |
| **-registry-cache-reconcile-period duration** | Time-based reconciliation period for Registry Cache Controller. | `1h0m0s` |
| **-runtime-bootstrapper-enabled** | Enables Runtime Bootstrapper. | `false` |
| **-runtime-bootstrapper-kcp-cluster-trust-bundle string** | Name of the cluster trust bundle to be copied to Kyma runtime. | None |
| **-runtime-bootstrapper-kcp-config-name string** | Name of the Runtime Bootstrapper ConfigMap to be copied to Kyma runtime. | `rt-bootstrapper-config` |
| **-runtime-bootstrapper-kcp-pull-secret-name string** | Name of the pull Secret to be copied to Kyma runtime. | None |
| **-runtime-bootstrapper-manifests-config-map-name string** | Name of the ConfigMap with Runtime Bootstrapper manifests. | `runtime-bootstrapper-manifests` |
| **-runtime-bootstrapper-skr-cluster-trust-bundle string** | Name of the cluster trust bundle on Kyma runtime. | None |
| **-runtime-bootstrapper-skr-config-name string** | Name of the Runtime Bootstrapper ConfigMap on Kyma runtime. | `rt-bootstrapper-config` |
| **-runtime-bootstrapper-skr-deployment-name string** | Name of the Deployment to be observed to verify if the installation succeeded. | `rt-bootstrapper-controller-manager` |
| **-runtime-bootstrapper-skr-namespace string** | Name of the Runtime Bootstrapper namespace on Kyma runtime. | `kyma-system` |
| **-runtime-bootstrapper-skr-pull-secret-name string** | Name of the pull Secret on Kyma runtime. | `registry-credentials` |
| **-runtime-ctrl-workers-cnt int** | Number of workers running in parallel for Runtime Controller. The number of parallel workers has an impact on the number of requests sent to the Gardener cluster. | `25` |
| **-status-requeue-delay duration** | Delay applied when the FSM re-enqueues itself after writing Runtime status. A small non-zero value lets the informer cache observe the status write before the next reconcile, avoiding 409 conflicts caused by reading a stale resourceVersion. Must be greater than zero: setting this to 0 disables re-enqueue and stalls the FSM. | `1s` |
| **-zap-devel** | Development Mode defaults (encoder=consoleEncoder, logLevel=Debug, stackTraceLevel=Warn). Production Mode defaults (encoder=jsonEncoder, logLevel=Info, stackTraceLevel=Error). | `false` |
| **-zap-encoder value** | Zap log encoding (one of `json` or `console`). | None |
| **-zap-log-level value** | Zap Level to configure the verbosity of logging. Can be one of `debug`, `info`, `error`, or any integer value > 0, which corresponds to custom debug levels of increasing verbosity. | None |
| **-zap-stacktrace-level value** | Zap Level at and above which stacktraces are captured (one of `info`, `error`, `panic`). | None |
| **-zap-time-encoding value** | Zap time encoding (one of `epoch`, `millis`, `nano`, `iso8601`, `rfc3339`, or `rfc3339nano`). | `epoch` |

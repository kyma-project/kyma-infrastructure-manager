/*
Copyright 2023.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/gardener/gardener/pkg/apis/core/v1beta1"
	gardenerapis "github.com/gardener/gardener/pkg/client/core/clientset/versioned/typed/core/v1beta1"
	"github.com/go-logr/logr"
	validator "github.com/go-playground/validator/v10"
	configctrl "github.com/kyma-project/infrastructure-manager/internal/controller/configreload"
	"github.com/kyma-project/infrastructure-manager/internal/rtbootstrapper"
	"github.com/kyma-project/infrastructure-manager/pkg/gardener/shoot/extender/extensions"
	"github.com/pkg/errors"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	k8slabels "k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	_ "k8s.io/client-go/plugin/pkg/client/auth"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/util/flowcontrol"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/cache"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/healthz"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"

	gardeneroidc "github.com/gardener/oidc-webhook-authenticator/apis/authentication/v1alpha1"
	infrastructuremanagerv1 "github.com/kyma-project/infrastructure-manager/api/v1"
	kubeconfigcontroller "github.com/kyma-project/infrastructure-manager/internal/controller/kubeconfig"
	"github.com/kyma-project/infrastructure-manager/internal/controller/metrics"
	registrycachecontroller "github.com/kyma-project/infrastructure-manager/internal/controller/registrycache"
	runtimecontroller "github.com/kyma-project/infrastructure-manager/internal/controller/runtime"
	"github.com/kyma-project/infrastructure-manager/internal/controller/runtime/fsm"
	"github.com/kyma-project/infrastructure-manager/pkg/auditlog"
	auditlogv1 "github.com/kyma-project/infrastructure-manager/pkg/auditlog/v1beta1"
	"github.com/kyma-project/infrastructure-manager/pkg/config"
	"github.com/kyma-project/infrastructure-manager/pkg/gardener"
	"github.com/kyma-project/infrastructure-manager/pkg/gardener/kubeconfig"
	"github.com/kyma-project/infrastructure-manager/pkg/gardener/shoot/extender/token"
	kyma "github.com/kyma-project/lifecycle-manager/api/v1beta2"
	registrycacheapi "github.com/kyma-project/registry-cache/api/v1beta1"
	apiextensions "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
)

var (
	scheme   = runtime.NewScheme()        //nolint:gochecknoglobals
	setupLog = ctrl.Log.WithName("setup") //nolint:gochecknoglobals
)

func init() {
	utilruntime.Must(clientgoscheme.AddToScheme(scheme))
	utilruntime.Must(infrastructuremanagerv1.AddToScheme(scheme))
	utilruntime.Must(rbacv1.AddToScheme(scheme))
	utilruntime.Must(auditlogv1.AddToScheme(scheme))
	//+kubebuilder:scaffold:scheme
}

// Default values for the Runtime controller configuration
const (
	defaultControlPlaneRequeueDuration        = 10 * time.Second
	defaultGardenerRequestTimeout             = 3 * time.Second
	defaultGardenerRateLimiterQPS             = 5
	defaultGardenerRateLimiterBurst           = 5
	defaultMinimalRotationTimeRatio           = 0.6
	defaultExpirationTime                     = 24 * time.Hour
	defaultGardenerReconciliationTimeout      = 60 * time.Second
	defaultGardenerRequeueDuration            = 15 * time.Second
	defaultShootCreateRequeueDuration         = 60 * time.Second
	defaultShootDeleteRequeueDuration         = 90 * time.Second
	defaultShootReconcileRequeueDuration      = 30 * time.Second
	defaultRuntimeCtrlWorkersCnt              = 25
	defaultGardenerClusterCtrlWorkersCnt      = 25
	defaultStatusRequeueDelay                 = 1 * time.Second
	defaultRegistryCacheListenerComponentName = "infrastructure-manager-registry-cache"
	defaultRegistryCacheReconcilePeriod       = 60 * time.Minute
	defaultControlPlaneSystemNamespace        = "kcp-system"
)

func main() {
	var metricsAddr string
	var enableLeaderElection bool
	var probeAddr string
	var gardenerKubeconfigPath string
	var gardenerProjectName string
	var minimalRotationTimeRatio float64
	var expirationTime time.Duration
	var gardenerCtrlReconciliationTimeout time.Duration
	var runtimeCtrlGardenerRequestTimeout time.Duration
	var runtimeCtrlGardenerRateLimiterQPS int
	var runtimeCtrlGardenerRateLimiterBurst int
	var runtimeCtrlWorkersCnt int
	var gardenerClusterCtrlWorkersCnt int
	var converterConfigFilepath string
	var auditLogMandatory bool
	var dedicatedAuditLoggingEnabled bool
	var registryCacheConfigControllerEnabled bool
	var registryCacheListenerPort string
	var apiServerAclEnabled bool
	var networkRestrictionGlobalEnabled bool
	var runtimeBootstrapperEnabled bool
	var falcoEnabled bool
	var runtimeBootstrapperKCPConfigName string
	var runtimeBootstrapperKCPPullSecretName string
	var runtimeBootstrapperManifestsConfigMapName string
	var runtimeBootstrapperKCPClusterTrustBundle string
	var runtimeBootstrapperSKRDeploymentName string
	var runtimeBootstrapperSKRConfigName string
	var runtimeBootstrapperSKRPullSecretName string
	var runtimeBootstrapperSKRClusterTrustBundle string
	var runtimeBootstrapperSKRNamespace string
	var registryCacheReconcilePeriod time.Duration
	var statusRequeueDelay time.Duration

	//Kubebuilder related parameters:
	flag.StringVar(&metricsAddr, "metrics-bind-address", ":8080", "The address the metric endpoint binds to. Monitoring and alerting tools can use this endpoint to collect application specific metrics during runtime")
	flag.StringVar(&probeAddr, "health-probe-bind-address", ":8081", "The address the probe endpoint binds to. Kubernetes is using the probe endpoint to determine the health state of the application process")
	flag.BoolVar(&enableLeaderElection, "leader-elect", false,
		"Enable leader election for controller manager. "+
			"Enabling this will ensure there is only one active controller manager.")
	//Gardener related parameters:
	flag.StringVar(&gardenerKubeconfigPath, "gardener-kubeconfig-path", "/gardener/kubeconfig/kubeconfig", "Path to the kubeconfig file by KIM to access the for Gardener cluster")
	flag.StringVar(&gardenerProjectName, "gardener-project-name", "gardener-project", "Name of the Gardener project which is used for storing Shoot definitions")

	// Kubeconfig Controller specific parameters:
	flag.Float64Var(&minimalRotationTimeRatio, "minimal-rotation-time", defaultMinimalRotationTimeRatio, "The ratio determines what is the minimal time that needs to pass to rotate the kubeconfig of Shoot clusters. "+
		"The ratio determines what is the minimal time that needs to pass to rotate the kubeconfig of Shoot clusters. "+
		"For example if `kubeconfig-expiration-time` is set to `24hs` and `minimal-rotation-time` is set to `0.5`, then the next reconciliation after 12 hours will trigger the rotation")
	flag.DurationVar(&expirationTime, "kubeconfig-expiration-time", defaultExpirationTime, "Expiration time is the maximum age of a Shoot kubeconfig until it is considered as invalid")
	flag.DurationVar(&gardenerCtrlReconciliationTimeout, "gardener-ctrl-reconcilation-timeout", defaultGardenerReconciliationTimeout, "Timeout duration for reconiling a kubeconfig for Gardener Cluster Controller. The reconciliation of a kubeconfig is cancelled when this timeout is reached")
	flag.IntVar(&gardenerClusterCtrlWorkersCnt, "gardener-cluster-ctrl-workers-cnt", defaultGardenerClusterCtrlWorkersCnt, "Number of workers running in parallel for Gardener Cluster Controller. The number of parallel workers has an impact on the amount of requests send to the Gardener cluster")

	// Runtime Controller specific parameters:
	flag.DurationVar(&runtimeCtrlGardenerRequestTimeout, "gardener-request-timeout", defaultGardenerRequestTimeout, "Timeout duration for Gardener client for Runtime Controller. Requests to the Gardener cluster are cancelled when this timeout is reached")
	flag.IntVar(&runtimeCtrlGardenerRateLimiterQPS, "gardener-ratelimiter-qps", defaultGardenerRateLimiterQPS, "Gardener client rate limiter QPS (queries per seconds) for Runtime Controller. The queries per second has direct impact on the load produced for the Gardener cluster (see https://cloud.google.com/config-connector/docs/how-to/customize-controller-manager-rate-limit)")
	flag.IntVar(&runtimeCtrlGardenerRateLimiterBurst, "gardener-ratelimiter-burst", defaultGardenerRateLimiterBurst, "Gardener client rate limiter burst for Runtime Controller. The burst value allows for more requests than the qps limit for short periods (see https://cloud.google.com/config-connector/docs/how-to/customize-controller-manager-rate-limit)")
	flag.IntVar(&runtimeCtrlWorkersCnt, "runtime-ctrl-workers-cnt", defaultRuntimeCtrlWorkersCnt, "Number of workers running in parallel for Runtime Controller. The number of parallel workers has an impact on the amount of requests send to the Gardener cluster")
	flag.StringVar(&converterConfigFilepath, "converter-config-filepath", "/converter-config/converter_config.json", "File path to the gardener shoot converter configuration.")
	flag.DurationVar(&statusRequeueDelay, "status-requeue-delay", defaultStatusRequeueDelay, "Delay applied when the FSM re-enqueues itself after writing Runtime status. A small non-zero value lets the informer cache observe the status write before the next reconcile, avoiding 409 conflicts caused by reading a stale resourceVersion. Must be greater than zero: setting this to 0 disables re-enqueue and stalls the FSM.")

	// Registry cache specific parameters:
	flag.StringVar(&registryCacheListenerPort, "registry-cache-listener-port", "8082", "Port for the registry cache listener to listen on")
	flag.DurationVar(&registryCacheReconcilePeriod, "registry-cache-reconcile-period", defaultRegistryCacheReconcilePeriod, "Time base reconciliation period for Registry Cache Controller.")

	//Feature flags:
	flag.BoolVar(&auditLogMandatory, "audit-log-mandatory", true, "Feature flag to enable strict mode for audit log configuration. When enabled this feature, a Shoot cluster will only be created when an auditlog tenant exists (this is defined in the auditlog mapping configuration file)")
	flag.BoolVar(&dedicatedAuditLoggingEnabled, "dedicated-audit-logging-enabled", false, "Feature flag to enable dedicated BTP audit logging infrastructure for provisioned Kyma Runtime. When enabled, this feature integrates with the Kyma Audit Log Manager to provide self-service access to runtime audit logs")
	flag.BoolVar(&registryCacheConfigControllerEnabled, "registry-cache-config-controller-enabled", false, "Feature flag to enable registry cache config controller")
	flag.BoolVar(&runtimeBootstrapperEnabled, "runtime-bootstrapper-enabled", false, "Feature flag to enable runtime bootstrapper")
	flag.BoolVar(&apiServerAclEnabled, "api-server-acl-enabled", false, "Feature flag to enable the shoot API server ACL extender which restricts access to the API server to a defined set of CIDRs")
	flag.BoolVar(&networkRestrictionGlobalEnabled, "network-restriction-enabled", true, "Feature flag to enable network restriction on the project scope")
	flag.BoolVar(&falcoEnabled, "falco-enabled", false, "Feature flag to enable Falco integration")

	// Runtime bootstrapper configuration
	flag.StringVar(&runtimeBootstrapperManifestsConfigMapName, "runtime-bootstrapper-manifests-config-map-name", "runtime-bootstrapper-manifests", "Config map with Runtime Bootstrapper manifests.")

	flag.StringVar(&runtimeBootstrapperKCPConfigName, "runtime-bootstrapper-kcp-config-name", "rt-bootstrapper-config", "Name of the the runtime bootstrapper config map to be copied to SKR.")
	flag.StringVar(&runtimeBootstrapperKCPPullSecretName, "runtime-bootstrapper-kcp-pull-secret-name", "", "Name of the pull secret to be copied to SKR.")
	flag.StringVar(&runtimeBootstrapperKCPClusterTrustBundle, "runtime-bootstrapper-kcp-cluster-trust-bundle", "", "Name of the cluster trust bundle to be copied to SKR.")

	flag.StringVar(&runtimeBootstrapperSKRConfigName, "runtime-bootstrapper-skr-config-name", "rt-bootstrapper-config", "Name of the runtime bootstrapper config map on SKR.")
	flag.StringVar(&runtimeBootstrapperSKRPullSecretName, "runtime-bootstrapper-skr-pull-secret-name", "registry-credentials", "Name of the pull secret on SKR.")
	flag.StringVar(&runtimeBootstrapperSKRClusterTrustBundle, "runtime-bootstrapper-skr-cluster-trust-bundle", "", "Name of the cluster trust bundle on SKR.")
	flag.StringVar(&runtimeBootstrapperSKRNamespace, "runtime-bootstrapper-skr-namespace", "kyma-system", "Name of the the runtime bootstrapper namespace on SKR.")

	flag.StringVar(&runtimeBootstrapperSKRDeploymentName, "runtime-bootstrapper-skr-deployment-name", "rt-bootstrapper-controller-manager", "Name of the deployment to be observed to verify if installation succeeded.")

	opts := zap.Options{}
	opts.BindFlags(flag.CommandLine)
	flag.Parse()

	logger := zap.New(zap.UseFlagOptions(&opts))
	ctrl.SetLogger(logger)

	if statusRequeueDelay <= 0 {
		setupLog.Error(nil, "invalid --status-requeue-delay; must be greater than zero", "value", statusRequeueDelay)
		os.Exit(1)
	}

	restConfig := ctrl.GetConfigOrDie()

	mgr, err := ctrl.NewManager(restConfig, ctrl.Options{
		Metrics: metricsserver.Options{
			BindAddress: metricsAddr,
		},

		Scheme:                 scheme,
		HealthProbeBindAddress: probeAddr,
		LeaderElection:         enableLeaderElection,
		LeaderElectionID:       "f1c68560.kyma-project.io",
		Cache:                  restrictWatchedNamespace(dedicatedAuditLoggingEnabled),
		// LeaderElectionReleaseOnCancel defines if the leader should step down voluntarily
		// when the Manager ends. This requires the binary to immediately end when the
		// Manager is stopped, otherwise, this setting is unsafe. Setting this significantly
		// speeds up voluntary leader transitions as the new leader don't have to wait
		// LeaseDuration time first.
		//
		// In the default scaffold provided, the program ends immediately after
		// the manager stops, so would be fine to enable this option. However,
		// if you are doing or is intended to do any operation such as perform cleanups
		// after the manager stops then its usage might be unsafe.
		// LeaderElectionReleaseOnCancel: true,
	})
	if err != nil {
		setupLog.Error(err, "unable to start manager")
		os.Exit(1)
	}

	gardenerNamespace := fmt.Sprintf("garden-%s", gardenerProjectName)
	gardenerClient, shootClient, dynamicKubeconfigClient, err := initGardenerClients(gardenerKubeconfigPath, gardenerNamespace, runtimeCtrlGardenerRequestTimeout, runtimeCtrlGardenerRateLimiterQPS, runtimeCtrlGardenerRateLimiterBurst)

	if err != nil {
		setupLog.Error(err, "unable to initialize gardener clients", "controller", "GardenerCluster")
		os.Exit(1)
	}

	kubeconfigProvider := kubeconfig.NewKubeconfigProvider(
		shootClient,
		dynamicKubeconfigClient,
		gardenerNamespace,
		int64(expirationTime.Seconds()))

	rotationPeriod := time.Duration(minimalRotationTimeRatio*expirationTime.Minutes()) * time.Minute
	metrics := metrics.NewMetrics()
	if err = kubeconfigcontroller.NewGardenerClusterController(
		mgr,
		kubeconfigProvider,
		logger,
		rotationPeriod,
		minimalRotationTimeRatio,
		gardenerCtrlReconciliationTimeout,
		metrics,
	).SetupWithManager(mgr, gardenerClusterCtrlWorkersCnt); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "GardenerCluster")
		os.Exit(1)
	}

	// load converter configuration
	getReader := func() (io.Reader, error) {
		return os.Open(converterConfigFilepath)
	}
	var config config.Config
	if err = config.Load(getReader); err != nil {
		setupLog.Error(err, "unable to load converter configuration")
		os.Exit(1)
	}

	validate := validator.New(validator.WithRequiredStructEnabled())
	if err = validate.Struct(config); err != nil {
		setupLog.Error(err, "invalid converter configuration")
		os.Exit(1)
	}

	if apiServerAclEnabled {
		if config.ConverterConfig.Kubernetes.KubeApiServer.ACL.ConfigMapName == "" {
			setupLog.Error(fmt.Errorf("acl configMap name need to be set when API server ACL is enabled"), "invalid API server ACL configuration")
			os.Exit(1)
		}
	}

	auditLogSharedConfig, err := auditlog.LoadConfiguration(config.ConverterConfig.AuditLog.TenantConfigPath)
	if err != nil {
		setupLog.Error(err, "invalid audit log tenant configuration")
		os.Exit(1)
	}

	// Create audit log data provider
	auditLogDataProvider := auditlog.NewDataProvider(
		mgr.GetClient(),
		auditLogSharedConfig,
		logger,
		defaultControlPlaneSystemNamespace,
	)

	_, err = token.ValidateTokenExpirationTime(config.ConverterConfig.Kubernetes.KubeApiServer.MaxTokenExpiration)
	if err != nil {
		setupLog.Error(err, "invalid token expiration format in converter configuration")
		os.Exit(1)
	}

	// build a shared scheme used for runtime clients to avoid concurrent AddToScheme calls
	prebuiltRuntimeScheme := CreateRuntimeScheme()

	// create a RuntimeClientGetter that uses the prebuilt scheme
	runtimeClientGetter := fsm.NewRuntimeClientGetterWithScheme(mgr.GetClient(), prebuiltRuntimeScheme)

	var runtimeBootstrapperInstaller *rtbootstrapper.Installer

	if apiServerAclEnabled || runtimeBootstrapperEnabled {
		var secretPredicates []configctrl.ObjectUpdatedPredicate
		var configMapPredicates []configctrl.ObjectUpdatedPredicate
		var clusterTrustBundlePredicate *configctrl.ObjectUpdatedPredicate
		var kcpClient client.Client

		kcpClient, err = client.New(restConfig, client.Options{Scheme: scheme})
		if err != nil {
			setupLog.Error(err, "unable to create client")
			os.Exit(1)
		}

		if runtimeBootstrapperEnabled {
			if runtimeBootstrapperKCPClusterTrustBundle != "" {
				// ClusterTrustBundle is a beta feature and needs to be explicitly enabled in the converter config
				// When the feature is generally available, this code can be removed
				// As of the time of writing (December 2025) there is no GA release date announced
				// Details: https://kubernetes.io/docs/reference/access-authn-authz/certificate-signing-requests/#cluster-trust-bundles
				enableClusterTrustBundleFeatureForSKR(&config.ConverterConfig)
			}

			rtbConfig := rtbootstrapper.Config{
				KCPConfig: rtbootstrapper.KCPConfig{
					PullSecretName:         runtimeBootstrapperKCPPullSecretName,
					ClusterTrustBundleName: runtimeBootstrapperKCPClusterTrustBundle,
					ConfigName:             runtimeBootstrapperKCPConfigName,
					ManifestsConfigMapName: runtimeBootstrapperManifestsConfigMapName,
				},
				SKRConfig: rtbootstrapper.SKRConfig{
					Namespace:              runtimeBootstrapperSKRNamespace,
					PullSecretName:         runtimeBootstrapperSKRPullSecretName,
					ClusterTrustBundleName: runtimeBootstrapperSKRClusterTrustBundle,
					ConfigName:             runtimeBootstrapperSKRConfigName,
					DeploymentName:         runtimeBootstrapperSKRDeploymentName,
				},
			}

			runtimeBootstrapperInstaller, err = configureRuntimeBootstrapper(rtbConfig, runtimeClientGetter, kcpClient)
			if err != nil {
				setupLog.Error(err, "unable to initialize runtime bootstrapper installer")
				os.Exit(1)
			}

			rtBootstrapperCfgNN := types.NamespacedName{
				Name:      runtimeBootstrapperKCPConfigName,
				Namespace: defaultControlPlaneSystemNamespace,
			}
			rtBootstrapperManifestsNN := types.NamespacedName{
				Name:      runtimeBootstrapperManifestsConfigMapName,
				Namespace: defaultControlPlaneSystemNamespace,
			}

			configMapPredicates = append(configMapPredicates,
				configctrl.ObjectUpdatedPredicate{NamespacedName: rtBootstrapperCfgNN},
				configctrl.ObjectUpdatedPredicate{NamespacedName: rtBootstrapperManifestsNN},
			)

			if runtimeBootstrapperKCPClusterTrustBundle != "" {
				clusterTrustBundlePredicate = &configctrl.ObjectUpdatedPredicate{NamespacedName: types.NamespacedName{
					Name: runtimeBootstrapperKCPClusterTrustBundle}}
			}

			if runtimeBootstrapperKCPPullSecretName != "" {
				secretPredicates = append(secretPredicates, configctrl.ObjectUpdatedPredicate{NamespacedName: types.NamespacedName{
					Name:      runtimeBootstrapperKCPPullSecretName,
					Namespace: defaultControlPlaneSystemNamespace,
				}})
			}
		}

		if apiServerAclEnabled {
			configMapPredicates = append(configMapPredicates, configctrl.ObjectUpdatedPredicate{NamespacedName: types.NamespacedName{
				Name:      config.ConverterConfig.Kubernetes.KubeApiServer.ACL.ConfigMapName,
				Namespace: defaultControlPlaneSystemNamespace,
			}})
		}

		if err = (&configctrl.ConfigReloadWatcher{
			KcpClient:                   kcpClient,
			Namespace:                   defaultControlPlaneSystemNamespace,
			ConfigMapPredicates:         configMapPredicates,
			SecretPredicates:            secretPredicates,
			ClusterTrustBundlePredicate: clusterTrustBundlePredicate,
			RuntimePredicate: func(configObject types.NamespacedName, runtime infrastructuremanagerv1.Runtime) bool {
				if configObject.Name == config.ConverterConfig.Kubernetes.KubeApiServer.ACL.ConfigMapName {
					return extensions.AclNeedsToBeEnabled(apiServerAclEnabled, runtime)
				}
				return true
			},
		}).SetupWithManager(mgr); err != nil {
			setupLog.Error(err, "unable to create controller", "controller", "ConfigReloadWatcher")
			os.Exit(1)
		}
	}

	cfg := fsm.RCCfg{
		GardenerRequeueDuration:              defaultGardenerRequeueDuration,
		RequeueDurationShootCreate:           defaultShootCreateRequeueDuration,
		RequeueDurationShootDelete:           defaultShootDeleteRequeueDuration,
		RequeueDurationShootReconcile:        defaultShootReconcileRequeueDuration,
		ControlPlaneRequeueDuration:          defaultControlPlaneRequeueDuration,
		StatusRequeueDelay:                   statusRequeueDelay,
		Finalizer:                            infrastructuremanagerv1.Finalizer,
		ShootNamesapace:                      gardenerNamespace,
		Config:                               config,
		AuditLogMandatory:                    auditLogMandatory,
		DedicatedAuditLoggingEnabled:         dedicatedAuditLoggingEnabled,
		ApiServerAclEnabled:                  apiServerAclEnabled,
		NetworkRestrictionGlobalEnabled:      networkRestrictionGlobalEnabled,
		Metrics:                              metrics,
		AuditLogDataProvider:                 auditLogDataProvider,
		RegistryCacheConfigControllerEnabled: registryCacheConfigControllerEnabled,
		RuntimeBootstrapperEnabled:           runtimeBootstrapperEnabled,
		RuntimeBootstrapperInstaller:         runtimeBootstrapperInstaller,
		FalcoEnabled:                         falcoEnabled,
	}

	runtimeReconciler := runtimecontroller.NewRuntimeReconciler(
		mgr,
		gardenerClient,
		runtimeClientGetter,
		runtimeBootstrapperInstaller,
		logger,
		cfg,
	)

	if err = runtimeReconciler.SetupWithManager(mgr, runtimeCtrlWorkersCnt); err != nil {
		setupLog.Error(err, "unable to setup controller with Manager", "controller", "Runtime")
		os.Exit(1)
	}

	//+kubebuilder:scaffold:builder

	if err = mgr.AddHealthzCheck("healthz", healthz.Ping); err != nil {
		setupLog.Error(err, "unable to set up health check")
		os.Exit(1)
	}
	if err = mgr.AddReadyzCheck("readyz", healthz.Ping); err != nil {
		setupLog.Error(err, "unable to set up ready check")
		os.Exit(1)
	}

	refreshRuntimeMetrics(restConfig, logger, metrics)

	ctx := ctrl.SetupSignalHandler()

	if registryCacheConfigControllerEnabled {
		// use closure that creates runtime client with prebuilt scheme
		runtimeClientClosure := func(secret corev1.Secret) (client.Client, error) {
			return gardener.GetRuntimeClientWithScheme(secret, prebuiltRuntimeScheme)
		}

		registryCacheConfigReconciler := registrycachecontroller.NewRegistryCacheConfigReconciler(mgr, logger, defaultControlPlaneSystemNamespace, runtimeClientClosure, registryCacheReconcilePeriod)
		if err = registryCacheConfigReconciler.SetupWithManager(ctx, mgr, 1, registryCacheListenerPort, defaultRegistryCacheListenerComponentName); err != nil {
			setupLog.Error(err, "unable to setup registry cache config controller with Manager", "controller", "Runtime")
			os.Exit(1)
		}
	}

	setupLog.Info("Starting Manager", "kubeconfigExpirationTime", expirationTime, "kubeconfigRotationPeriod", rotationPeriod)

	if err := mgr.Start(ctx); err != nil {
		setupLog.Error(err, "problem running manager")
		os.Exit(1)
	}
}

func CreateRuntimeScheme() *runtime.Scheme {
	prebuiltRuntimeScheme := runtime.NewScheme()
	// register the types used by runtime clients
	utilruntime.Must(clientgoscheme.AddToScheme(prebuiltRuntimeScheme))
	utilruntime.Must(registrycacheapi.AddToScheme(prebuiltRuntimeScheme))
	utilruntime.Must(kyma.AddToScheme(prebuiltRuntimeScheme))
	utilruntime.Must(gardeneroidc.AddToScheme(prebuiltRuntimeScheme))
	utilruntime.Must(apiextensions.AddToScheme(prebuiltRuntimeScheme))
	return prebuiltRuntimeScheme
}

func initGardenerClients(kubeconfigPath string, namespace string, timeout time.Duration, rlQPS, rlBurst int) (client.Client, gardenerapis.ShootInterface, client.SubResourceClient, error) {
	restConfig, err := gardener.NewRestConfigFromFile(kubeconfigPath)
	if err != nil {
		return nil, nil, nil, err
	}

	restConfig.Timeout = timeout
	restConfig.RateLimiter = flowcontrol.NewTokenBucketRateLimiter(float32(rlQPS), rlBurst)

	gardenerClientSet, err := gardenerapis.NewForConfig(restConfig)
	if err != nil {
		return nil, nil, nil, err
	}

	gardenerClient, err := client.New(restConfig, client.Options{})
	if err != nil {
		return nil, nil, nil, err
	}

	err = v1beta1.AddToScheme(gardenerClient.Scheme())
	if err != nil {
		return nil, nil, nil, errors.Wrap(err, "failed to register Gardener schema")
	}

	shootClient := gardenerClientSet.Shoots(namespace)
	dynamicKubeconfigAPI := gardenerClient.SubResource("adminkubeconfig")

	return gardenerClient, shootClient, dynamicKubeconfigAPI, nil
}

func refreshRuntimeMetrics(restConfig *rest.Config, logger logr.Logger, metrics metrics.Metrics) {
	k8sClient, err := client.New(restConfig, client.Options{})
	if err != nil {
		setupLog.Error(err, "Unable to set up client for refreshing runtime CR metrics")
		os.Exit(1)
	}

	err = infrastructuremanagerv1.AddToScheme(k8sClient.Scheme())
	if err != nil {
		setupLog.Error(err, "unable to set up client")
		os.Exit(1)
	}

	logger.Info("Refreshing runtime CR metrics")
	metrics.ResetRuntimeMetrics()
	rl := infrastructuremanagerv1.RuntimeList{}
	if err = k8sClient.List(context.Background(), &rl, &client.ListOptions{Namespace: "kcp-system"}); err != nil {
		setupLog.Error(err, "error while listing unable to list runtimes")
		os.Exit(1)
	}

	for _, rt := range rl.Items {
		metrics.SetRuntimeStates(rt)
	}
}

func restrictWatchedNamespace(dedicatedAuditLoggingEnabled bool) cache.Options {
	cacheOptions := cache.Options{
		ByObject: map[client.Object]cache.ByObject{
			&corev1.ConfigMap{}: {
				Label: k8slabels.Everything(),
				Namespaces: map[string]cache.Config{
					defaultControlPlaneSystemNamespace: {},
				},
			},
			&corev1.Secret{}: {
				Label: k8slabels.Everything(),
				Namespaces: map[string]cache.Config{
					defaultControlPlaneSystemNamespace: {},
				},
			},
			&infrastructuremanagerv1.Runtime{}: {
				Namespaces: map[string]cache.Config{
					defaultControlPlaneSystemNamespace: {},
				},
			},
			&infrastructuremanagerv1.GardenerCluster{}: {
				Namespaces: map[string]cache.Config{
					defaultControlPlaneSystemNamespace: {},
				},
			},
		},
	}

	if dedicatedAuditLoggingEnabled {
		cacheOptions.ByObject[&auditlogv1.AuditLog{}] = cache.ByObject{
			Namespaces: map[string]cache.Config{
				defaultControlPlaneSystemNamespace: {},
			},
		}
	}

	return cacheOptions
}

func configureRuntimeBootstrapper(config rtbootstrapper.Config, runtimeClientGetter fsm.RuntimeClientGetter, kcpClient client.Client) (*rtbootstrapper.Installer, error) {
	err := rtbootstrapper.NewValidator(config, kcpClient).Validate(context.Background())
	if err != nil {
		return nil, err
	}

	return rtbootstrapper.NewInstaller(config, kcpClient, runtimeClientGetter, fsm.NewRuntimeDynamicClientGetter(kcpClient)), nil
}

func enableClusterTrustBundleFeatureForSKR(converterConfig *config.ConverterConfig) {
	if converterConfig.Kubernetes.KubeApiServer.FeatureGates == nil {
		converterConfig.Kubernetes.KubeApiServer.FeatureGates = make(map[string]bool)
	}

	if converterConfig.Kubernetes.KubeApiServer.RuntimeConfig == nil {
		converterConfig.Kubernetes.KubeApiServer.RuntimeConfig = make(map[string]bool)
	}

	// Feature gates docs: https://kubernetes.io/docs/reference/command-line-tools-reference/feature-gates/
	converterConfig.Kubernetes.KubeApiServer.FeatureGates["ClusterTrustBundle"] = true
	// Runtime Bootstrapper requires ClusterTrustBundleProjection to be enabled as well to mount the trust bundle into pods
	converterConfig.Kubernetes.KubeApiServer.FeatureGates["ClusterTrustBundleProjection"] = true
	converterConfig.Kubernetes.KubeApiServer.RuntimeConfig["certificates.k8s.io/v1beta1/clustertrustbundles"] = true

	if converterConfig.Kubernetes.Kubelet.FeatureGates == nil {
		converterConfig.Kubernetes.Kubelet.FeatureGates = make(map[string]bool)
	}

	converterConfig.Kubernetes.Kubelet.FeatureGates["ClusterTrustBundleProjection"] = true

	// Applied only to shoots with K8S >= 1.35 (filtered out per Runtime in the feature gates extender)
	// See note here: https://v1-35.docs.kubernetes.io/docs/concepts/storage/projected-volumes/#clustertrustbundle
	converterConfig.Kubernetes.Kubelet.FeatureGates["ClusterTrustBundle"] = true
}

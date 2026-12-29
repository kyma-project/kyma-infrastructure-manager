package extensions

import (
	"context"
	"encoding/json"
	"os"

	registrycacheext "github.com/gardener/gardener-extension-registry-cache/pkg/apis/registry/v1alpha3"
	"github.com/kyma-project/infrastructure-manager/pkg/gardener/shoot/hyperscaler"
	registrycache "github.com/kyma-project/registry-cache/api/v1beta1"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	"sigs.k8s.io/yaml"

	"testing"

	gardener "github.com/gardener/gardener/pkg/apis/core/v1beta1"
	imv1 "github.com/kyma-project/infrastructure-manager/api/v1"
	"github.com/kyma-project/infrastructure-manager/pkg/config"
	"github.com/kyma-project/infrastructure-manager/pkg/gardener/shoot/extender/auditlogs"
	"github.com/stretchr/testify/assert"
)

func TestNewExtensionsExtenderForCreate(t *testing.T) {
	config := config.ConverterConfig{
		DNS: config.DNSConfig{
			SecretName:   "test-dns-secret",
			DomainPrefix: "test-domain",
			ProviderType: "test-provider",
		},
		Kubernetes: config.KubernetesConfig{
			KubeApiServer: config.KubeApiServer{
				ACL: config.ACL{
					ConfigMapName: "acl-ip-list",
				},
			},
		},
	}

	newAuditLogData := auditlogs.AuditLogData{
		TenantID:   "test-auditlog-tenant",
		ServiceURL: "test-auditlog-service-url",
		SecretName: "doesnt matter",
	}

	for _, testcase := range []struct {
		name                      string
		inputAuditLogData         auditlogs.AuditLogData
		enableNetworkFilter       bool
		networkRestrictionEnabled bool
		apiServerACL              []string
		apiServerACLEnabled       bool
		enableNvidiaOpenshell     *bool
		extensionOrderMap         map[string]int
		providerType              string
		falcoEnabled              bool
	}{
		{
			name:                      "Should create all extensions for new Shoot in the right order, network filter is enabled",
			inputAuditLogData:         newAuditLogData,
			enableNetworkFilter:       true,
			networkRestrictionEnabled: true,
			apiServerACL:              []string{"1.1.1.1/32", "2.2.2.2/32"},
			apiServerACLEnabled:       true,
			enableNvidiaOpenshell:     nil,
			extensionOrderMap:         getExpectedExtensionsOrderMapForCreate(),
			providerType:              hyperscaler.TypeAWS,
		},
		{
			name:                      "Should create all extensions for new Shoot in the right order, network filter is disabled",
			inputAuditLogData:         newAuditLogData,
			enableNetworkFilter:       false,
			networkRestrictionEnabled: true,
			apiServerACL:              []string{"1.1.1.1/32", "2.2.2.2/32"},
			apiServerACLEnabled:       true,
			enableNvidiaOpenshell:     nil,
			extensionOrderMap:         getExpectedExtensionsOrderMapForCreate(),
			providerType:              hyperscaler.TypeAzure,
		},
		{
			name:                      "Should not include Network filter extension for new Shoot when network restriction is globally disabled",
			inputAuditLogData:         newAuditLogData,
			enableNetworkFilter:       true,
			networkRestrictionEnabled: false,
			apiServerACL:              []string{"1.1.1.1/32", "2.2.2.2/32"},
			apiServerACLEnabled:       true,
			enableNvidiaOpenshell:     nil,
			extensionOrderMap:         getExpectedExtensionsOrderMapForCreateWithoutNetworkFilter(),
			providerType:              hyperscaler.TypeAWS,
		},
		{
			name:                      "Should not include AuditLog extension for new Shoot when input auditLogData is empty",
			inputAuditLogData:         auditlogs.AuditLogData{},
			networkRestrictionEnabled: true,
			enableNvidiaOpenshell:     nil,
			extensionOrderMap:         getExpectedExtensionsOrderMapForCreateWithoutOptional(),
			providerType:              hyperscaler.TypeAWS,
			apiServerACLEnabled:       false,
		},
		{
			name:                      "Should not include ACL extension for new Shoot when feature flag in disabled",
			inputAuditLogData:         auditlogs.AuditLogData{},
			networkRestrictionEnabled: true,
			apiServerACL:              []string{"1.1.1.1/32", "2.2.2.2/32"},
			apiServerACLEnabled:       false,
			enableNvidiaOpenshell:     nil,
			extensionOrderMap:         getExpectedExtensionsOrderMapForCreateWithoutOptional(),
			providerType:              hyperscaler.TypeAWS,
		},
		{
			name:                      "Should not include ACL extension for new Shoot when ACL is empty on Runtime CR",
			inputAuditLogData:         auditlogs.AuditLogData{},
			networkRestrictionEnabled: true,
			apiServerACL:              []string{},
			apiServerACLEnabled:       true,
			enableNvidiaOpenshell:     nil,
			extensionOrderMap:         getExpectedExtensionsOrderMapForCreateWithoutOptional(),
			providerType:              hyperscaler.TypeAWS,
		},
		{
			name:                      "Should not include ACL extension for new Shoot when hyperscaler type is not supported",
			inputAuditLogData:         auditlogs.AuditLogData{},
			networkRestrictionEnabled: true,
			apiServerACL:              []string{"1.1.1.1/32", "2.2.2.2/32"},
			apiServerACLEnabled:       true,
			enableNvidiaOpenshell:     nil,
			extensionOrderMap:         getExpectedExtensionsOrderMapForCreateWithoutOptional(),
			providerType:              hyperscaler.TypeGCP,
		},
		{
			name:                      "Should include ACL extension for new Shoot on OpenStack",
			inputAuditLogData:         newAuditLogData,
			enableNetworkFilter:       true,
			networkRestrictionEnabled: true,
			apiServerACL:              []string{"1.1.1.1/32", "2.2.2.2/32"},
			apiServerACLEnabled:       true,
			enableNvidiaOpenshell:     nil,
			extensionOrderMap:         getExpectedExtensionsOrderMapForCreate(),
			providerType:              hyperscaler.TypeOpenStack,
		},
		{
			name:                      "Should include NvidiaOpenshell extension when enabled",
			inputAuditLogData:         auditlogs.AuditLogData{},
			networkRestrictionEnabled: true,
			enableNvidiaOpenshell:     ptr.To(true),
			extensionOrderMap:         getExpectedExtensionsOrderMapForCreateWithNvidiaOpenshell(),
			providerType:              hyperscaler.TypeAWS,
			apiServerACLEnabled:       false,
		},
		{
			name:                      "Should not include NvidiaOpenshell extension when disabled",
			inputAuditLogData:         auditlogs.AuditLogData{},
			networkRestrictionEnabled: true,
			enableNvidiaOpenshell:     ptr.To(false),
			extensionOrderMap:         getExpectedExtensionsOrderMapForCreateWithoutOptional(),
			providerType:              hyperscaler.TypeAWS,
			apiServerACLEnabled:       false,
		},
		{
			name:                      "Should include Falco extension when feature flag is enabled",
			inputAuditLogData:         auditlogs.AuditLogData{},
			networkRestrictionEnabled: true,
			enableNvidiaOpenshell:     nil,
			extensionOrderMap:         getExpectedExtensionsOrderMapForCreateWithFalco(),
			providerType:              hyperscaler.TypeAWS,
			apiServerACLEnabled:       false,
			falcoEnabled:              true,
		},
		{
			name:                      "Should not include Falco extension when feature flag is disabled",
			inputAuditLogData:         auditlogs.AuditLogData{},
			networkRestrictionEnabled: true,
			enableNvidiaOpenshell:     nil,
			extensionOrderMap:         getExpectedExtensionsOrderMapForCreateWithoutOptional(),
			providerType:              hyperscaler.TypeAWS,
			apiServerACLEnabled:       false,
			falcoEnabled:              false,
		},
	} {
		t.Run(testcase.name, func(t *testing.T) {
			providerType := testcase.providerType
			testRuntime := fixRuntimeCRForExtensionExtenderTests(testcase.enableNetworkFilter, nil, testcase.apiServerACL, providerType, testcase.enableNvidiaOpenshell)

			configMapGetCalled := false
			fakeClient := buildFakeClientWithACLConfigMap(t, &configMapGetCalled)

			shoot := &gardener.Shoot{
				ObjectMeta: metav1.ObjectMeta{
					Name: "test-shoot-name",
				},
			}

			extender := NewExtensionsExtenderForCreate(context.Background(), CreateExtendersParams{
				KcpClient:                           fakeClient,
				Config:                              config,
				AuditLogData:                        testcase.inputAuditLogData,
				ApiServerAclEnabled:                 testcase.apiServerACLEnabled,
				NetworkingRestrictionsGlobalEnabled: testcase.networkRestrictionEnabled,
				FalcoEnabled:                        testcase.falcoEnabled,
			})

			err := extender(testRuntime, shoot)
			assert.NoError(t, err)
			assert.NotNil(t, shoot.Spec.Extensions)
			assert.Equal(t, AclNeedsToBeEnabled(testcase.apiServerACLEnabled, testRuntime), configMapGetCalled)

			orderMap := testcase.extensionOrderMap
			require.Len(t, shoot.Spec.Extensions, len(orderMap))

			for idx, ext := range shoot.Spec.Extensions {
				assert.NotEmpty(t, ext.Type)
				assert.Equal(t, orderMap[ext.Type], idx)

				switch ext.Type {
				case NetworkFilterType:
					verifyNetworkFilterExtension(t, ext, testcase.enableNetworkFilter)

				case CertExtensionType:
					verifyCertExtension(t, ext)

				case DNSExtensionType:
					verifyDNSExtension(t, ext)

				case OidcExtensionType:
					verifyOIDCExtension(t, ext)

				case ApiServerACLExtensionType:
					mergedACL := testcase.apiServerACL
					mergedACL = append(mergedACL, "2.2.2.2/29", "3.3.3.3/29", "4.4.4.4/29")
					mergedACL = append(mergedACL, "1.1.1.1/32")

					verifyACLExtension(t, &ext, mergedACL)
				case NvidiaOpenshellExtensionType:
					verifyNvidiaOpenshellExtension(t, ext)
				case FalcoExtensionType:
					verifyFalcoExtension(t, ext)
				}
			}
		})
	}
}

func TestNewExtensionsExtenderForPatch(t *testing.T) {
	config := config.ConverterConfig{
		DNS: config.DNSConfig{
			SecretName:   "test-dns-secret",
			DomainPrefix: "test-domain",
			ProviderType: "test-provider",
		},
		Kubernetes: config.KubernetesConfig{
			KubeApiServer: config.KubeApiServer{
				ACL: config.ACL{
					ConfigMapName: "acl-ip-list",
				},
			},
		},
	}

	oldAuditLogData := auditlogs.AuditLogData{
		TenantID:   "test-auditlog-tenant",
		ServiceURL: "test-auditlog-service-url",
		SecretName: "doesnt matter",
	}

	newAuditLogData := auditlogs.AuditLogData{
		TenantID:   "test-auditlog-new-tenant",
		ServiceURL: "test-auditlog-new-service",
		SecretName: "doesnt matter",
	}

	oldCaches := []imv1.ImageRegistryCache{
		{
			Config: registrycache.RegistryCacheConfigSpec{Upstream: "quay.io"},
		},
	}

	newCaches := []imv1.ImageRegistryCache{
		{
			Config: registrycache.RegistryCacheConfigSpec{Upstream: "gcr.io"},
		},
	}

	for _, testCase := range []struct {
		name                      string
		previousExtensions        []gardener.Extension
		inputAuditLogData         auditlogs.AuditLogData
		expectedAuditLogData      auditlogs.AuditLogData
		registryCaches            []imv1.ImageRegistryCache
		enableNetworkFilter       bool
		networkRestrictionEnabled bool
		apiServerACL              []string
		apiServerACLEnabled       bool
		enableNvidiaOpenshell     *bool
		providerType              string
		expectedInternalDNS       bool
		removedExtensionTypes     []string
		falcoEnabled              bool
	}{
		{
			name:                      "Should add AuditLog extension at the end without changing order and data of other extensions",
			previousExtensions:        []gardener.Extension{fixNetworkExtension(), fixDNSExtension(), fixCertExtension(), fixOIDCExtensions()},
			inputAuditLogData:         oldAuditLogData,
			expectedAuditLogData:      oldAuditLogData,
			registryCaches:            nil,
			enableNetworkFilter:       false,
			networkRestrictionEnabled: true,
		},
		{
			name:                      "Should not add AuditLog extension to existing shoot extensions when input auditLogData is empty",
			previousExtensions:        []gardener.Extension{fixNetworkExtension(), fixDNSExtension(), fixCertExtension(), fixOIDCExtensions()},
			inputAuditLogData:         auditlogs.AuditLogData{},
			expectedAuditLogData:      auditlogs.AuditLogData{},
			registryCaches:            nil,
			enableNetworkFilter:       false,
			networkRestrictionEnabled: true,
		},
		{
			name:                      "Should add Network filter extension at the end without changing order and data of other extensions",
			previousExtensions:        []gardener.Extension{fixDNSExtension(), fixCertExtension(), fixOIDCExtensions()},
			inputAuditLogData:         auditlogs.AuditLogData{},
			expectedAuditLogData:      auditlogs.AuditLogData{},
			registryCaches:            nil,
			enableNetworkFilter:       true,
			networkRestrictionEnabled: true,
		},
		{
			name:                      "Should not add Network filter extension when network restriction is globally disabled and none exists",
			previousExtensions:        []gardener.Extension{fixDNSExtension(), fixCertExtension(), fixOIDCExtensions()},
			inputAuditLogData:         auditlogs.AuditLogData{},
			expectedAuditLogData:      auditlogs.AuditLogData{},
			registryCaches:            nil,
			enableNetworkFilter:       true,
			networkRestrictionEnabled: false,
		},
		{
			name:                      "Should leave existing Network filter extension untouched when network restriction is globally disabled",
			previousExtensions:        []gardener.Extension{fixNetworkExtension(), fixDNSExtension(), fixCertExtension(), fixOIDCExtensions()},
			inputAuditLogData:         auditlogs.AuditLogData{},
			expectedAuditLogData:      auditlogs.AuditLogData{},
			registryCaches:            nil,
			enableNetworkFilter:       false,
			networkRestrictionEnabled: false,
		},
		{
			name:                      "Should add RegistryCache extension at the end without changing order and data of other extensions",
			previousExtensions:        []gardener.Extension{fixNetworkExtension(), fixDNSExtension(), fixCertExtension(), fixOIDCExtensions()},
			inputAuditLogData:         auditlogs.AuditLogData{},
			expectedAuditLogData:      auditlogs.AuditLogData{},
			registryCaches:            newCaches,
			enableNetworkFilter:       false,
			networkRestrictionEnabled: true,
		},
		{
			name:                      "Should not add RegistryCache extension when cache list is empty",
			previousExtensions:        []gardener.Extension{fixNetworkExtension(), fixDNSExtension(), fixCertExtension(), fixOIDCExtensions()},
			inputAuditLogData:         auditlogs.AuditLogData{},
			expectedAuditLogData:      auditlogs.AuditLogData{},
			registryCaches:            []imv1.ImageRegistryCache{},
			enableNetworkFilter:       false,
			networkRestrictionEnabled: true,
		},
		{
			name:                      "Should not add RegistryCache extension when cache is not enabled on Runtime CR",
			previousExtensions:        []gardener.Extension{fixNetworkExtension(), fixDNSExtension(), fixCertExtension(), fixOIDCExtensions()},
			inputAuditLogData:         auditlogs.AuditLogData{},
			expectedAuditLogData:      auditlogs.AuditLogData{},
			registryCaches:            newCaches,
			enableNetworkFilter:       false,
			networkRestrictionEnabled: true,
		},
		{
			name:                      "Existing extensions should not change order during patching if nothing has changed",
			previousExtensions:        fixAllExtensionsOnTheShoot(true),
			inputAuditLogData:         oldAuditLogData,
			expectedAuditLogData:      oldAuditLogData,
			registryCaches:            newCaches,
			enableNetworkFilter:       true,
			networkRestrictionEnabled: true,
		},
		{
			name:                      "Should update Audit Log extension without changing order and data of other extensions",
			previousExtensions:        fixAllExtensionsOnTheShoot(true),
			inputAuditLogData:         newAuditLogData,
			expectedAuditLogData:      newAuditLogData,
			registryCaches:            oldCaches,
			enableNetworkFilter:       false,
			networkRestrictionEnabled: true,
		},
		{
			name:                      "Should update Network filter extension without changing order and data of other extensions",
			previousExtensions:        fixAllExtensionsOnTheShoot(true),
			inputAuditLogData:         oldAuditLogData,
			expectedAuditLogData:      oldAuditLogData,
			registryCaches:            oldCaches,
			enableNetworkFilter:       true,
			networkRestrictionEnabled: true,
		},
		{
			name:                      "Should update RegistryCache extension without changing order and data of other extensions",
			previousExtensions:        []gardener.Extension{fixAuditLogExtensions(), fixDNSExtension(), fixCertExtension(), fixNetworkExtension(), fixOIDCExtensions()},
			inputAuditLogData:         oldAuditLogData,
			expectedAuditLogData:      oldAuditLogData,
			registryCaches:            newCaches,
			enableNetworkFilter:       false,
			networkRestrictionEnabled: true,
		},
		{
			name:                      "Should disable RegistryCache extension when cache is not enabled on Runtime CR without changing order and data of other extensions",
			previousExtensions:        fixAllExtensionsOnTheShoot(true),
			inputAuditLogData:         oldAuditLogData,
			expectedAuditLogData:      oldAuditLogData,
			registryCaches:            newCaches,
			enableNetworkFilter:       false,
			networkRestrictionEnabled: true,
		},
		{
			name:                      "Should remove RegistryCache extension when cache list is empty on Runtime CR without changing order and data of other extensions",
			previousExtensions:        fixAllExtensionsOnTheShoot(true),
			inputAuditLogData:         oldAuditLogData,
			expectedAuditLogData:      oldAuditLogData,
			registryCaches:            []imv1.ImageRegistryCache{},
			enableNetworkFilter:       false,
			networkRestrictionEnabled: true,
			removedExtensionTypes:     []string{RegistryCacheExtensionType},
		},
		{
			name:                      "Should not update existing AuditLog extension when input auditLogData is empty",
			previousExtensions:        fixAllExtensionsOnTheShoot(true),
			inputAuditLogData:         auditlogs.AuditLogData{},
			expectedAuditLogData:      oldAuditLogData,
			registryCaches:            oldCaches,
			enableNetworkFilter:       false,
			networkRestrictionEnabled: true,
		},
		{
			name:                      "Should update ACL extension without changing order and data of other extensions",
			previousExtensions:        fixAllExtensionsOnTheShoot(true),
			inputAuditLogData:         oldAuditLogData,
			expectedAuditLogData:      oldAuditLogData,
			registryCaches:            newCaches,
			enableNetworkFilter:       false,
			networkRestrictionEnabled: true,
			apiServerACL:              []string{"1.1.1.1/32", "2.2.2.2/32"},
			apiServerACLEnabled:       true,
			providerType:              hyperscaler.TypeAWS,
		},
		{
			name:                      "Should update ACL extension on OpenStack without changing order and data of other extensions",
			previousExtensions:        fixAllExtensionsOnTheShoot(true),
			inputAuditLogData:         oldAuditLogData,
			expectedAuditLogData:      oldAuditLogData,
			registryCaches:            newCaches,
			enableNetworkFilter:       false,
			networkRestrictionEnabled: true,
			apiServerACL:              []string{"1.1.1.1/32", "2.2.2.2/32"},
			apiServerACLEnabled:       true,
			providerType:              hyperscaler.TypeOpenStack,
		},
		{
			name:                      "Should disable ACL extension without changing order and data of other extensions when acl is empty on Runtime CR",
			previousExtensions:        fixAllExtensionsOnTheShoot(true),
			inputAuditLogData:         oldAuditLogData,
			expectedAuditLogData:      oldAuditLogData,
			registryCaches:            newCaches,
			enableNetworkFilter:       false,
			networkRestrictionEnabled: true,
			apiServerACL:              []string{},
			apiServerACLEnabled:       true,
			providerType:              hyperscaler.TypeAWS,
		},
		{
			name:                      "Should not add ACL extension when acl is disabled",
			previousExtensions:        fixAllExtensionsOnTheShoot(false),
			inputAuditLogData:         oldAuditLogData,
			expectedAuditLogData:      oldAuditLogData,
			registryCaches:            newCaches,
			enableNetworkFilter:       false,
			networkRestrictionEnabled: true,
			apiServerACL:              []string{"1.1.1.1/32", "2.2.2.2/32"},
			apiServerACLEnabled:       false,
			providerType:              hyperscaler.TypeAWS,
		},
		{
			name:                      "Should disable NvidiaOpenshell extension when it was enabled but is now disabled on Runtime CR",
			previousExtensions:        append(fixAllExtensionsOnTheShoot(true), fixNvidiaOpenshellExtensionEnabled()),
			inputAuditLogData:         oldAuditLogData,
			expectedAuditLogData:      oldAuditLogData,
			registryCaches:            oldCaches,
			enableNetworkFilter:       false,
			networkRestrictionEnabled: true,
			apiServerACLEnabled:       false,
			enableNvidiaOpenshell:     ptr.To(false),
			providerType:              hyperscaler.TypeAWS,
		},
		{
			name:                      "Should add NvidiaOpenshell extension when enabled on Runtime CR",
			previousExtensions:        fixAllExtensionsOnTheShoot(true),
			inputAuditLogData:         oldAuditLogData,
			expectedAuditLogData:      oldAuditLogData,
			registryCaches:            oldCaches,
			enableNetworkFilter:       false,
			networkRestrictionEnabled: true,
			apiServerACLEnabled:       false,
			enableNvidiaOpenshell:     ptr.To(true),
			providerType:              hyperscaler.TypeAWS,
		},
		{
			name:                      "Should preserve existing internal DNS extension when existing providers list is empty",
			previousExtensions:        []gardener.Extension{fixNetworkExtension(), fixInternalDNSExtension(), fixCertExtension(), fixOIDCExtensions()},
			inputAuditLogData:         auditlogs.AuditLogData{},
			expectedAuditLogData:      auditlogs.AuditLogData{},
			registryCaches:            nil,
			enableNetworkFilter:       false,
			networkRestrictionEnabled: true,
			expectedInternalDNS:       true,
		},
		{
			name:                      "Should update DNS extension when existing providers list is non-empty",
			previousExtensions:        []gardener.Extension{fixNetworkExtension(), fixDNSExtension(), fixCertExtension(), fixOIDCExtensions()},
			inputAuditLogData:         auditlogs.AuditLogData{},
			expectedAuditLogData:      auditlogs.AuditLogData{},
			registryCaches:            nil,
			enableNetworkFilter:       false,
			networkRestrictionEnabled: true,
			expectedInternalDNS:       false,
		},
		{
			name:                      "Should add Falco extension when feature flag is enabled and it does not exist",
			previousExtensions:        []gardener.Extension{fixNetworkExtension(), fixDNSExtension(), fixCertExtension(), fixOIDCExtensions()},
			inputAuditLogData:         auditlogs.AuditLogData{},
			expectedAuditLogData:      auditlogs.AuditLogData{},
			registryCaches:            nil,
			enableNetworkFilter:       false,
			networkRestrictionEnabled: true,
			falcoEnabled:              true,
		},
		{
			name:                      "Should remove Falco extension when feature flag is disabled and it already exists",
			previousExtensions:        []gardener.Extension{fixNetworkExtension(), fixDNSExtension(), fixCertExtension(), fixOIDCExtensions(), fixFalcoExtensionEnabled()},
			inputAuditLogData:         auditlogs.AuditLogData{},
			expectedAuditLogData:      auditlogs.AuditLogData{},
			registryCaches:            nil,
			enableNetworkFilter:       false,
			networkRestrictionEnabled: true,
			falcoEnabled:              false,
			removedExtensionTypes:     []string{FalcoExtensionType},
		},
		{
			name:                      "Should not add Falco extension when feature flag is disabled and it does not exist",
			previousExtensions:        []gardener.Extension{fixNetworkExtension(), fixDNSExtension(), fixCertExtension(), fixOIDCExtensions()},
			inputAuditLogData:         auditlogs.AuditLogData{},
			expectedAuditLogData:      auditlogs.AuditLogData{},
			registryCaches:            nil,
			enableNetworkFilter:       false,
			networkRestrictionEnabled: true,
			falcoEnabled:              false,
		},
		{
			name:                      "Should update existing Falco extension when feature flag is enabled",
			previousExtensions:        []gardener.Extension{fixNetworkExtension(), fixDNSExtension(), fixCertExtension(), fixOIDCExtensions(), fixFalcoExtensionEnabled()},
			inputAuditLogData:         auditlogs.AuditLogData{},
			expectedAuditLogData:      auditlogs.AuditLogData{},
			registryCaches:            nil,
			enableNetworkFilter:       false,
			networkRestrictionEnabled: true,
			falcoEnabled:              true,
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			testRuntime := fixRuntimeCRForExtensionExtenderTests(testCase.enableNetworkFilter, testCase.registryCaches, testCase.apiServerACL, testCase.providerType, testCase.enableNvidiaOpenshell)

			configMapGetCalled := false
			fakeClient := buildFakeClientWithACLConfigMap(t, &configMapGetCalled)

			shoot := &gardener.Shoot{
				ObjectMeta: metav1.ObjectMeta{
					Name: "test-shoot-name",
				},
			}

			// Create a shoot representing the current state with previous extensions
			prevShoot := gardener.Shoot{
				Spec: gardener.ShootSpec{
					Extensions: testCase.previousExtensions,
				},
			}

			auditLogDataProvided := testCase.inputAuditLogData != (auditlogs.AuditLogData{})
			registryCacheDataProvided := len(testCase.registryCaches) != 0
			kubeApiServerACLEnabled := AclNeedsToBeEnabled(testCase.apiServerACLEnabled, testRuntime)
			nvidiaOpenshellExistsInOutput := isNvidiaOpenshellEnabled(testRuntime) || existingExtension(NvidiaOpenshellExtensionType, prevShoot) != nil
			falcoExistsInOutput := testCase.falcoEnabled

			extender := NewExtensionsExtenderForPatch(context.Background(), PatchExtendersParams{
				KcpClient:                           fakeClient,
				Config:                              config,
				AuditLogData:                        testCase.inputAuditLogData,
				ExtensionsOnTheShoot:                testCase.previousExtensions,
				RegistryCacheGardenSecretNames:      map[string]string{},
				ApiServerAclEnabled:                 testCase.apiServerACLEnabled,
				NetworkingRestrictionsGlobalEnabled: testCase.networkRestrictionEnabled,
				FalcoEnabled:                        testCase.falcoEnabled,
			})
			orderMap := getExpectedExtensionsOrderMapForPatch(testCase.previousExtensions, testCase.networkRestrictionEnabled, auditLogDataProvided, registryCacheDataProvided, kubeApiServerACLEnabled, nvidiaOpenshellExistsInOutput, falcoExistsInOutput, testCase.removedExtensionTypes)

			err := extender(testRuntime, shoot)
			assert.NoError(t, err)
			assert.NotNil(t, shoot.Spec.Extensions)
			require.Len(t, shoot.Spec.Extensions, len(orderMap))
			assert.Equal(t, kubeApiServerACLEnabled, configMapGetCalled)

			for idx, ext := range shoot.Spec.Extensions {
				assert.NotEmpty(t, ext.Type)
				assert.Equal(t, orderMap[ext.Type], idx)

				switch ext.Type {
				case NetworkFilterType:
					verifyNetworkFilterExtension(t, ext, testCase.enableNetworkFilter)

				case CertExtensionType:
					verifyCertExtension(t, ext)

				case DNSExtensionType:
					if testCase.expectedInternalDNS {
						verifyInternalDNSExtension(t, ext)
					} else {
						verifyDNSExtension(t, ext)
					}

				case OidcExtensionType:
					verifyOIDCExtension(t, ext)

				case AuditlogExtensionType:
					verifyAuditLogExtension(t, ext, testCase.expectedAuditLogData)

				case RegistryCacheExtensionType:
					verifyRegistryCacheExtension(t, &ext, testCase.registryCaches, map[string]string{})
				case ApiServerACLExtensionType:
					mergedACL := make([]string, 0)
					if len(testCase.apiServerACL) != 0 {
						mergedACL = append(mergedACL, testCase.apiServerACL...)
						mergedACL = append(mergedACL, "2.2.2.2/29", "3.3.3.3/29", "4.4.4.4/29")
						mergedACL = append(mergedACL, "1.1.1.1/32")
					}

					verifyACLExtension(t, &ext, mergedACL)

				case NvidiaOpenshellExtensionType:
					verifyNvidiaOpenshellExtensionInPatch(t, ext, isNvidiaOpenshellEnabled(testRuntime))

				case FalcoExtensionType:
					verifyFalcoExtensionInPatch(t, ext, testCase.falcoEnabled)

				}
			}
		})
	}
}

func fixAllExtensionsOnTheShoot(aclEnabled bool) []gardener.Extension {
	extensions := []gardener.Extension{
		fixAuditLogExtensions(),
		fixDNSExtension(),
		fixCertExtension(),
		fixNetworkExtension(),
		fixOIDCExtensions(),
		fixRegistryCacheExtension(),
	}

	if aclEnabled {
		extensions = append(extensions, fixKubeApiServerACLExtension())
	}

	return extensions
}

func fixAuditLogExtensions() gardener.Extension {
	return gardener.Extension{
		Type: AuditlogExtensionType,
		ProviderConfig: &runtime.RawExtension{
			Raw: []byte(`{"apiVersion":"service.auditlog.extensions.gardener.cloud/v1alpha1","kind":"AuditlogConfig","type":"standard","tenantID":"test-auditlog-tenant","serviceURL":"test-auditlog-service-url","secretReferenceName":"auditlog-credentials"}`),
		},
	}
}

func fixDNSExtension() gardener.Extension {
	return gardener.Extension{
		Type: DNSExtensionType,
		ProviderConfig: &runtime.RawExtension{
			Raw: []byte(`{"apiVersion":"service.dns.extensions.gardener.cloud/v1alpha1","dnsProviderReplication":{"enabled":true},"syncProvidersFromShootSpecDNS":true,"providers":[{"domains":{"include":["test-shoot-name.test-domain"],"exclude":null},"credentials":"test-dns-secret","type":"test-provider"}],"kind":"DNSConfig"}`),
		},
	}
}

func fixInternalDNSExtension() gardener.Extension {
	return gardener.Extension{
		Type: DNSExtensionType,
		ProviderConfig: &runtime.RawExtension{
			Raw: []byte(`{"apiVersion":"service.dns.extensions.gardener.cloud/v1alpha1","dnsProviderReplication":{"enabled":true},"syncProvidersFromShootSpecDNS":true,"providers":[],"kind":"DNSConfig"}`),
		},
	}
}

func fixCertExtension() gardener.Extension {
	return gardener.Extension{
		Type: CertExtensionType,
		ProviderConfig: &runtime.RawExtension{
			Raw: []byte(`{"apiVersion":"service.cert.extensions.gardener.cloud/v1alpha1","kind":"CertConfig","shootIssuers":{"enabled":true}}`),
		},
	}
}

func fixNetworkExtension() gardener.Extension {
	return gardener.Extension{
		Type:     NetworkFilterType,
		Disabled: ptr.To(true),
	}
}

func fixOIDCExtensions() gardener.Extension {
	return gardener.Extension{
		Type:     OidcExtensionType,
		Disabled: ptr.To(false),
	}
}

func fixRegistryCacheExtension() gardener.Extension {
	return gardener.Extension{
		Type:     RegistryCacheExtensionType,
		Disabled: ptr.To(false),
		ProviderConfig: &runtime.RawExtension{
			Raw: []byte(`{"apiVersion":"registry.extensions.gardener.cloud/v1alpha3","kind":"RegistryConfig","caches":[{"upstream":"quay.io"}]}`),
		},
	}
}

func fixKubeApiServerACLExtension() gardener.Extension {
	return gardener.Extension{
		Type:     ApiServerACLExtensionType,
		Disabled: ptr.To(false),
		ProviderConfig: &runtime.RawExtension{
			Raw: []byte(`{"rule": {"action": "ALLOW","type": "remote_ip", "cidrs": ["3.3.3.3/32", "4.4.4.4/32"]}}`),
		},
	}
}

func fixNvidiaOpenshellExtensionEnabled() gardener.Extension {
	return gardener.Extension{
		Type:     NvidiaOpenshellExtensionType,
		Disabled: ptr.To(false),
	}
}

func fixFalcoExtensionEnabled() gardener.Extension {
	return gardener.Extension{
		Type:     FalcoExtensionType,
		Disabled: ptr.To(false),
	}
}

func verifyFalcoExtension(t *testing.T, ext gardener.Extension) {
	assert.Equal(t, FalcoExtensionType, ext.Type)
	require.NotNil(t, ext.Disabled)
	assert.Equal(t, false, *ext.Disabled)
	require.NotNil(t, ext.ProviderConfig)

	var cfg FalcoServiceConfig
	require.NoError(t, json.Unmarshal(ext.ProviderConfig.Raw, &cfg))
	assert.Equal(t, "falco.extensions.gardener.cloud/v1alpha1", cfg.APIVersion)
	assert.Equal(t, "FalcoServiceConfig", cfg.Kind)
	require.NotNil(t, cfg.Rules)
	require.Len(t, cfg.Rules.Standard, 1)
	assert.Equal(t, "falco-rules", cfg.Rules.Standard[0])
	require.Len(t, cfg.Destinations, 1)
	assert.Equal(t, "stdout", cfg.Destinations[0].Name)
}

func verifyFalcoExtensionInPatch(t *testing.T, ext gardener.Extension, enabled bool) {
	assert.Equal(t, FalcoExtensionType, ext.Type)
	require.True(t, enabled, "disabled Falco extension must be removed, not present in the output")
	require.NotNil(t, ext.Disabled)
	assert.Equal(t, false, *ext.Disabled)
	require.NotNil(t, ext.ProviderConfig)
	var cfg FalcoServiceConfig
	require.NoError(t, json.Unmarshal(ext.ProviderConfig.Raw, &cfg))
	assert.Equal(t, "FalcoServiceConfig", cfg.Kind)
}

func getExpectedExtensionsOrderMapForPatch(previousExtensions []gardener.Extension, networkExtAdded bool, auditLogExtAdded bool, registryCacheExtAdded bool, kubeApiServerACLEnabled bool, nvidiaOpenshellInOutput bool, falcoInOutput bool, removedExtensionTypes []string) map[string]int {
	removed := make(map[string]bool, len(removedExtensionTypes))
	for _, t := range removedExtensionTypes {
		removed[t] = true
	}

	extensionOrderMap := make(map[string]int)
	idx := 0
	for _, ext := range previousExtensions {
		if removed[ext.Type] {
			continue
		}
		extensionOrderMap[ext.Type] = idx
		idx++
	}

	if auditLogExtAdded {
		_, found := extensionOrderMap[AuditlogExtensionType]

		if !found {
			extensionOrderMap[AuditlogExtensionType] = len(extensionOrderMap)
		}
	}

	if networkExtAdded {
		_, found := extensionOrderMap[NetworkFilterType]
		if !found {
			extensionOrderMap[NetworkFilterType] = len(extensionOrderMap)
		}
	}

	if registryCacheExtAdded {
		_, found := extensionOrderMap[RegistryCacheExtensionType]

		if !found {
			extensionOrderMap[RegistryCacheExtensionType] = len(extensionOrderMap)
		}
	}

	if kubeApiServerACLEnabled {
		_, found := extensionOrderMap[ApiServerACLExtensionType]
		if !found {
			extensionOrderMap[ApiServerACLExtensionType] = len(extensionOrderMap)
		}
	}

	if nvidiaOpenshellInOutput {
		_, found := extensionOrderMap[NvidiaOpenshellExtensionType]
		if !found {
			extensionOrderMap[NvidiaOpenshellExtensionType] = len(extensionOrderMap)
		}
	}

	if falcoInOutput {
		_, found := extensionOrderMap[FalcoExtensionType]
		if !found {
			extensionOrderMap[FalcoExtensionType] = len(extensionOrderMap)
		}
	}

	return extensionOrderMap
}

// returns a map with the expected index order of extensions for ExtenderForCreate create unit test
func getExpectedExtensionsOrderMapForCreate() map[string]int {
	extensionOrderMap := make(map[string]int)

	extensionOrderMap[NetworkFilterType] = 0
	extensionOrderMap[CertExtensionType] = 1
	extensionOrderMap[DNSExtensionType] = 2
	extensionOrderMap[OidcExtensionType] = 3
	extensionOrderMap[AuditlogExtensionType] = 4
	extensionOrderMap[ApiServerACLExtensionType] = 5

	return extensionOrderMap
}

func getExpectedExtensionsOrderMapForCreateWithoutOptional() map[string]int {
	extensionOrderMap := make(map[string]int)

	extensionOrderMap[NetworkFilterType] = 0
	extensionOrderMap[CertExtensionType] = 1
	extensionOrderMap[DNSExtensionType] = 2
	extensionOrderMap[OidcExtensionType] = 3

	return extensionOrderMap
}

func getExpectedExtensionsOrderMapForCreateWithoutNetworkFilter() map[string]int {
	extensionOrderMap := make(map[string]int)

	extensionOrderMap[CertExtensionType] = 0
	extensionOrderMap[DNSExtensionType] = 1
	extensionOrderMap[OidcExtensionType] = 2
	extensionOrderMap[AuditlogExtensionType] = 3
	extensionOrderMap[ApiServerACLExtensionType] = 4

	return extensionOrderMap
}

func verifyAuditLogExtension(t *testing.T, ext gardener.Extension, expected auditlogs.AuditLogData) {
	var auditlogConfig AuditlogExtensionConfig

	err := json.Unmarshal(ext.ProviderConfig.Raw, &auditlogConfig)
	require.NoError(t, err)

	assert.Equal(t, "standard", auditlogConfig.Type)
	assert.Equal(t, expected.TenantID, auditlogConfig.TenantID)
	assert.Equal(t, expected.ServiceURL, auditlogConfig.ServiceURL)
	assert.Equal(t, expected.SecretReferenceName(), auditlogConfig.SecretReferenceName)
	assert.Equal(t, "service.auditlog.extensions.gardener.cloud/v1alpha1", auditlogConfig.APIVersion)
	assert.Equal(t, "AuditlogConfig", auditlogConfig.Kind)
}

func verifyOIDCExtension(t *testing.T, ext gardener.Extension) {
	require.NotNil(t, ext.Disabled)
	assert.Equal(t, false, *ext.Disabled)
}

func verifyDNSExtension(t *testing.T, ext gardener.Extension) {
	require.NotNil(t, ext.ProviderConfig)
	require.NotNil(t, ext.ProviderConfig.Raw)

	var dnsConfig DNSExtensionProviderConfig

	err := json.Unmarshal(ext.ProviderConfig.Raw, &dnsConfig)
	require.NoError(t, err)
	require.NotNil(t, dnsConfig.DNSProviderReplication)
	require.NotNil(t, dnsConfig.SyncProvidersFromShootSpecDNS)

	assert.Equal(t, "service.dns.extensions.gardener.cloud/v1alpha1", dnsConfig.APIVersion)
	assert.Equal(t, true, dnsConfig.DNSProviderReplication.Enabled)
	assert.Equal(t, true, *dnsConfig.SyncProvidersFromShootSpecDNS)
	assert.Equal(t, "DNSConfig", dnsConfig.Kind)

	require.Len(t, dnsConfig.Providers, 1)
	provider := dnsConfig.Providers[0]

	require.NotNil(t, provider.Domains)
	require.NotNil(t, provider.Credentials)
	require.NotNil(t, provider.Type)

	assert.Equal(t, "shoot-dns-service-test-dns-secret", *provider.Credentials)
	assert.Equal(t, "test-provider", *provider.Type)

	require.Len(t, provider.Domains.Include, 1)
	assert.Equal(t, "test-shoot-name.test-domain", provider.Domains.Include[0])
}

func verifyInternalDNSExtension(t *testing.T, ext gardener.Extension) {
	require.NotNil(t, ext.ProviderConfig)
	require.NotNil(t, ext.ProviderConfig.Raw)

	var dnsConfig DNSExtensionProviderConfig

	err := json.Unmarshal(ext.ProviderConfig.Raw, &dnsConfig)
	require.NoError(t, err)

	assert.Equal(t, "service.dns.extensions.gardener.cloud/v1alpha1", dnsConfig.APIVersion)
	assert.Equal(t, "DNSConfig", dnsConfig.Kind)
	assert.Empty(t, dnsConfig.Providers)
}

func verifyCertExtension(t *testing.T, ext gardener.Extension) {
	require.NotNil(t, ext.ProviderConfig)
	require.NotNil(t, ext.ProviderConfig.Raw)

	var certConfig ExtensionProviderConfig

	err := json.Unmarshal(ext.ProviderConfig.Raw, &certConfig)
	require.NoError(t, err)
	require.NotNil(t, certConfig.ShootIssuers)
	assert.Equal(t, "service.cert.extensions.gardener.cloud/v1alpha1", certConfig.APIVersion)
	assert.Equal(t, true, certConfig.ShootIssuers.Enabled)
	assert.Equal(t, "CertConfig", certConfig.Kind)
}

func verifyNetworkFilterExtension(t *testing.T, ext gardener.Extension, isEnabled bool) {
	require.NotNil(t, ext.Disabled)
	assert.Equal(t, !isEnabled, *ext.Disabled)
}

func verifyRegistryCacheExtension(t *testing.T, ext *gardener.Extension, caches []imv1.ImageRegistryCache, registryCacheGardenSecretNames map[string]string) {
	if len(caches) == 0 {
		assert.True(t, ext != nil && (ext.ProviderConfig != nil && *ext.Disabled))

		return
	}

	require.NotNil(t, ext.Disabled)
	require.Equal(t, false, *ext.Disabled)

	var registryConfig registrycacheext.RegistryConfig

	err := yaml.Unmarshal(ext.ProviderConfig.Raw, &registryConfig)
	require.NoError(t, err)

	assert.Equal(t, "registry.extensions.gardener.cloud/v1alpha3", registryConfig.APIVersion)
	assert.Equal(t, "RegistryConfig", registryConfig.Kind)
	assert.Equal(t, caches[0].Config.Upstream, registryConfig.Caches[0].Upstream)
	assert.Nil(t, caches[0].Config.GarbageCollection)

	if caches[0].Config.SecretReferenceName != nil {
		assert.Equal(t, ptr.To(registryCacheGardenSecretNames[caches[0].UID]), registryConfig.Caches[0].SecretReferenceName)
	} else {
		assert.Nil(t, registryConfig.Caches[0].SecretReferenceName)
	}

	assert.Nil(t, registryConfig.Caches[0].Proxy)
}

func verifyACLExtension(t *testing.T, ext *gardener.Extension, acl []string) {
	if len(acl) == 0 {
		assert.True(t, ext != nil && (ext.ProviderConfig == nil && *ext.Disabled))

		return
	}

	require.NotNil(t, ext.Disabled)
	require.Equal(t, false, *ext.Disabled)

	var aclConfig aclProviderConfig
	err := json.Unmarshal(ext.ProviderConfig.Raw, &aclConfig)
	require.NoError(t, err)

	assert.Equal(t, "ALLOW", aclConfig.Rule.Action)
	assert.Equal(t, "remote_ip", aclConfig.Rule.Type)
	assert.Equal(t, acl, aclConfig.Rule.Cidrs)
}

func verifyNvidiaOpenshellExtension(t *testing.T, ext gardener.Extension) {
	assert.Equal(t, NvidiaOpenshellExtensionType, ext.Type)
	require.NotNil(t, ext.Disabled)
	assert.Equal(t, false, *ext.Disabled)
	assert.Nil(t, ext.ProviderConfig)
}

func verifyNvidiaOpenshellExtensionInPatch(t *testing.T, ext gardener.Extension, enabled bool) {
	assert.Equal(t, NvidiaOpenshellExtensionType, ext.Type)
	require.NotNil(t, ext.Disabled)
	assert.Equal(t, !enabled, *ext.Disabled)
}

// returns a map with the expected index order of extensions for ExtenderForCreate including NvidiaOpenshell
func getExpectedExtensionsOrderMapForCreateWithNvidiaOpenshell() map[string]int {
	extensionOrderMap := make(map[string]int)

	extensionOrderMap[NetworkFilterType] = 0
	extensionOrderMap[CertExtensionType] = 1
	extensionOrderMap[DNSExtensionType] = 2
	extensionOrderMap[OidcExtensionType] = 3
	extensionOrderMap[NvidiaOpenshellExtensionType] = 4

	return extensionOrderMap
}

func getExpectedExtensionsOrderMapForCreateWithFalco() map[string]int {
	extensionOrderMap := make(map[string]int)

	extensionOrderMap[NetworkFilterType] = 0
	extensionOrderMap[CertExtensionType] = 1
	extensionOrderMap[DNSExtensionType] = 2
	extensionOrderMap[OidcExtensionType] = 3
	extensionOrderMap[FalcoExtensionType] = 4

	return extensionOrderMap
}

func TestStrategyRemove(t *testing.T) {
	const removedType = "to-be-removed"
	const keptType = "kept"

	existingExtensions := []gardener.Extension{
		{Type: keptType},
		{Type: removedType},
	}

	extender := newExtensionsExtender([]Extension{
		{
			Type: removedType,
			Create: func(_ imv1.Runtime, _ gardener.Shoot) (*gardener.Extension, error) {
				return nil, nil
			},
			Strategy: StrategyRemove,
		},
	}, existingExtensions)

	shoot := &gardener.Shoot{}
	err := extender(imv1.Runtime{}, shoot)
	assert.NoError(t, err)
	require.Len(t, shoot.Spec.Extensions, 1)
	assert.Equal(t, keptType, shoot.Spec.Extensions[0].Type)
}

func TestStrategyRemoveDoesNotRemoveWhenExtensionReturnsNonNil(t *testing.T) {
	const updatedType = "updated"
	const keptType = "kept"

	updated := &gardener.Extension{Type: updatedType, Disabled: ptr.To(false)}

	existingExtensions := []gardener.Extension{
		{Type: keptType},
		{Type: updatedType, Disabled: ptr.To(true)},
	}

	extender := newExtensionsExtender([]Extension{
		{
			Type: updatedType,
			Create: func(_ imv1.Runtime, _ gardener.Shoot) (*gardener.Extension, error) {
				return updated, nil
			},
			Strategy: StrategyRemove,
		},
	}, existingExtensions)

	shoot := &gardener.Shoot{}
	err := extender(imv1.Runtime{}, shoot)
	assert.NoError(t, err)
	require.Len(t, shoot.Spec.Extensions, 2)
	assert.Equal(t, keptType, shoot.Spec.Extensions[0].Type)
	assert.Equal(t, updatedType, shoot.Spec.Extensions[1].Type)
	assert.Equal(t, false, *shoot.Spec.Extensions[1].Disabled)
}

func buildFakeClientWithACLConfigMap(t *testing.T, configMapGetCalled *bool) client.Client {
	ipData, err := os.ReadFile("testdata/config-map-ips.yaml")
	require.NoError(t, err)
	var cm corev1.ConfigMap
	err = yaml.Unmarshal(ipData, &cm)
	require.NoError(t, err)

	scheme := runtime.NewScheme()
	_ = corev1.AddToScheme(scheme)

	return fake.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(&cm).
		WithInterceptorFuncs(interceptor.Funcs{
			Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
				if _, ok := obj.(*corev1.ConfigMap); ok {
					*configMapGetCalled = true
				}
				return c.Get(ctx, key, obj, opts...)
			},
		}).Build()
}

func fixRuntimeCRForExtensionExtenderTests(networkFilterEnabled bool, registryCache []imv1.ImageRegistryCache, apiServerACL []string, providerType string, enableNvidiaOpenshell *bool) imv1.Runtime {
	runtime := imv1.Runtime{
		Spec: imv1.RuntimeSpec{
			Shoot: imv1.RuntimeShoot{
				Name: "myshoot",
				Provider: imv1.Provider{
					Type: providerType,
				},
				Kubernetes: imv1.Kubernetes{
					KubeAPIServer: imv1.APIServer{
						ACL: &imv1.ACL{
							AllowedCIDRs: apiServerACL,
						},
					},
				},
				EnableNvidiaOpenshell: enableNvidiaOpenshell,
			},
			Caching: registryCache,
			Security: imv1.Security{
				Networking: imv1.NetworkingSecurity{
					Filter: imv1.Filter{
						Egress: imv1.Egress{
							Enabled: networkFilterEnabled,
						},
					},
				},
			},
		},
	}

	return runtime
}

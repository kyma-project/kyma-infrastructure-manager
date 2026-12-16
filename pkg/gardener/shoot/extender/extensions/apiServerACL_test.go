package extensions

import (
	"context"
	"encoding/json"
	"testing"

	imv1 "github.com/kyma-project/infrastructure-manager/api/v1"
	"github.com/kyma-project/infrastructure-manager/pkg/gardener/shoot/hyperscaler"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	k8sruntime "k8s.io/apimachinery/pkg/runtime"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestNewApiServerACLExtension(t *testing.T) {

	for _, testCase := range []struct {
		name            string
		userIPs         []string
		operatorIPs     []string
		kcpIP           []string
		expectDisabled  bool
		expectedCIDRs   []string
		expectNilConfig bool
	}{
		{
			name:            "Should create enabled ACL extension with user, operator and KCP IPs",
			userIPs:         []string{"10.0.0.1/32", "10.0.0.2/32"},
			operatorIPs:     []string{"192.168.1.0/24"},
			kcpIP:           []string{"172.16.0.1/32", "192.168.2.0/24"},
			expectDisabled:  false,
			expectedCIDRs:   []string{"10.0.0.1/32", "10.0.0.2/32", "192.168.1.0/24", "172.16.0.1/32", "192.168.2.0/24"},
			expectNilConfig: false,
		},
		{
			name:            "Should create disabled ACL extension when user IPs are empty",
			userIPs:         []string{},
			operatorIPs:     []string{"192.168.1.0/24"},
			kcpIP:           []string{"172.16.0.1/32", "192.168.1.0/24"},
			expectDisabled:  true,
			expectNilConfig: true,
		},
		{
			name:            "Should create disabled ACL extension when user IPs are nil",
			userIPs:         nil,
			operatorIPs:     []string{"192.168.1.0/24"},
			kcpIP:           []string{"172.16.0.1/32", "192.168.1.0/24"},
			expectDisabled:  true,
			expectNilConfig: true,
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			// when
			ext, err := NewApiServerACLExtension(testCase.userIPs, testCase.operatorIPs, testCase.kcpIP)

			// then
			require.NoError(t, err)
			require.NotNil(t, ext)

			assert.Equal(t, ApiServerACLExtensionType, ext.Type)
			assert.Equal(t, ptr.To(testCase.expectDisabled), ext.Disabled)

			if testCase.expectNilConfig {
				assert.Nil(t, ext.ProviderConfig)
			} else {
				require.NotNil(t, ext.ProviderConfig)
				require.NotNil(t, ext.ProviderConfig.Raw)

				var config aclProviderConfig
				err = json.Unmarshal(ext.ProviderConfig.Raw, &config)
				require.NoError(t, err)

				assert.Equal(t, "ALLOW", config.Rule.Action)
				assert.Equal(t, "remote_ip", config.Rule.Type)
				assert.Equal(t, testCase.expectedCIDRs, config.Rule.Cidrs)
			}
		})
	}
}

func TestAclNeedsToBeEnabled(t *testing.T) {
	for _, testCase := range []struct {
		name         string
		providerType string
		flagEnabled  bool
		aclNil       bool
		cidrs        []string
		expected     bool
	}{
		{
			name:         "OpenStack + flag on + CIDRs present == true",
			providerType: hyperscaler.TypeOpenStack,
			flagEnabled:  true,
			aclNil:       false,
			cidrs:        []string{"10.0.0.1/32"},
			expected:     true,
		},
		{
			name:         "AWS + flag on + CIDRs present == true (regression)",
			providerType: hyperscaler.TypeAWS,
			flagEnabled:  true,
			aclNil:       false,
			cidrs:        []string{"10.0.0.1/32"},
			expected:     true,
		},
		{
			name:         "Azure + flag on + CIDRs present == true (regression)",
			providerType: hyperscaler.TypeAzure,
			flagEnabled:  true,
			aclNil:       false,
			cidrs:        []string{"10.0.0.1/32"},
			expected:     true,
		},
		{
			name:         "GCP == false (still unsupported; guards against accidental enablement)",
			providerType: hyperscaler.TypeGCP,
			flagEnabled:  true,
			aclNil:       false,
			cidrs:        []string{"10.0.0.1/32"},
			expected:     false,
		},
		{
			name:         "OpenStack + flag off == false",
			providerType: hyperscaler.TypeOpenStack,
			flagEnabled:  false,
			aclNil:       false,
			cidrs:        []string{"10.0.0.1/32"},
			expected:     false,
		},
		{
			name:         "OpenStack + empty CIDRs == false",
			providerType: hyperscaler.TypeOpenStack,
			flagEnabled:  true,
			aclNil:       false,
			cidrs:        []string{},
			expected:     false,
		},
		{
			name:         "OpenStack + nil ACL == false",
			providerType: hyperscaler.TypeOpenStack,
			flagEnabled:  true,
			aclNil:       true,
			cidrs:        nil,
			expected:     false,
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			runtime := imv1.Runtime{
				Spec: imv1.RuntimeSpec{
					Shoot: imv1.RuntimeShoot{
						Name: "test-shoot",
						Provider: imv1.Provider{
							Type: testCase.providerType,
						},
						Kubernetes: imv1.Kubernetes{
							KubeAPIServer: imv1.APIServer{
								ACL: nil,
							},
						},
					},
				},
			}

			if !testCase.aclNil {
				runtime.Spec.Shoot.Kubernetes.KubeAPIServer.ACL = &imv1.ACL{
					AllowedCIDRs: testCase.cidrs,
				}
			}

			result := AclNeedsToBeEnabled(testCase.flagEnabled, runtime)
			assert.Equal(t, testCase.expected, result)
		})
	}
}

func TestUnmarshalStringOrSlice(t *testing.T) {
	for name, tc := range map[string]struct {
		input    string
		expected []string
		wantErr  bool
	}{
		"array":        {input: `["1.1.1.1/32","2.2.2.2/32"]`, expected: []string{"1.1.1.1/32", "2.2.2.2/32"}},
		"single array": {input: `["1.1.1.1/32"]`, expected: []string{"1.1.1.1/32"}},
		"single":       {input: `"1.1.1.1/32"`, expected: []string{"1.1.1.1/32"}},
		"empty array":  {input: `[]`, expected: []string{}},
		"invalid":      {input: `{"a":1}`, wantErr: true},
		"empty input":  {input: ``, wantErr: true},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := unmarshalStringOrSlice([]byte(tc.input))
			if tc.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.expected, got)
		})
	}
}

func TestLoadIPsFromConfigMap(t *testing.T) {
	const cmName = "acl-ip-list"

	for name, tc := range map[string]struct {
		kcpNatIP       string
		expectedKcpIPs []string
		wantErr        bool
	}{
		"single string (legacy format)":    {kcpNatIP: `"1.1.1.1/32"`, expectedKcpIPs: []string{"1.1.1.1/32"}},
		"array with multiple IPs":          {kcpNatIP: `["1.1.1.1/32","5.5.5.5/32"]`, expectedKcpIPs: []string{"1.1.1.1/32", "5.5.5.5/32"}},
		"empty array must fail":            {kcpNatIP: `[]`, wantErr: true},
		"null must fail":                   {kcpNatIP: `null`, wantErr: true},
		"empty string must fail":           {kcpNatIP: `""`, wantErr: true},
		"array with empty entry must fail": {kcpNatIP: `[""]`, wantErr: true},
	} {
		t.Run(name, func(t *testing.T) {
			scheme := k8sruntime.NewScheme()
			require.NoError(t, corev1.AddToScheme(scheme))

			cm := &corev1.ConfigMap{
				ObjectMeta: metav1.ObjectMeta{Name: cmName, Namespace: "kcp-system"},
				Data: map[string]string{
					OperatorIpsKey:      `["2.2.2.2/29"]`,
					KcpExternalNatIpKey: tc.kcpNatIP,
				},
			}
			kcpClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(cm).Build()

			operatorIPs, kcpIPs, err := loadIPsFromConfigMap(context.Background(), kcpClient, cmName)

			if tc.wantErr {
				require.Error(t, err, "KCP IPs would be silently dropped from the ACL: %v", kcpIPs)
				return
			}
			require.NoError(t, err)
			require.Equal(t, []string{"2.2.2.2/29"}, operatorIPs)
			require.Equal(t, tc.expectedKcpIPs, kcpIPs)
		})
	}
}

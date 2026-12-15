package extensions

import (
	"context"
	"encoding/json"
	"slices"

	imv1 "github.com/kyma-project/infrastructure-manager/api/v1"
	"github.com/kyma-project/infrastructure-manager/pkg/gardener/shoot/hyperscaler"
	"github.com/pkg/errors"
	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	gardener "github.com/gardener/gardener/pkg/apis/core/v1beta1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/utils/ptr"
)

const ApiServerACLExtensionType string = "acl"
const OperatorIpsKey string = "acl-list.json"
const KcpExternalNatIpKey string = "kcp-external-nat-ip.json"

type aclProviderConfig struct {
	Rule aclRule `json:"rule"`
}

type aclRule struct {
	Action string   `json:"action"`
	Cidrs  []string `json:"cidrs"`
	Type   string   `json:"type"`
}

func NewApiServerACLExtension(userIPs, operatorIPs []string, kcpIPs []string) (*gardener.Extension, error) {
	if len(userIPs) != 0 {
		return applyAccessControlList(slices.Concat(userIPs, operatorIPs, kcpIPs))
	}

	return &gardener.Extension{
		Type:     ApiServerACLExtensionType,
		Disabled: ptr.To(true),
	}, nil
}

func applyAccessControlList(aclList []string) (*gardener.Extension, error) {
	aclExtension := aclProviderConfig{Rule: aclRule{Action: "ALLOW", Cidrs: aclList, Type: "remote_ip"}}
	rawExtension, encodingErr := json.Marshal(aclExtension)
	if encodingErr != nil {
		return nil, encodingErr
	}

	return &gardener.Extension{
		Type:           ApiServerACLExtensionType,
		ProviderConfig: &runtime.RawExtension{Raw: rawExtension},
		Disabled:       ptr.To(false),
	}, nil
}

func loadIPsFromConfigMap(ctx context.Context, kcpClient client.Client, aclMapName string) (operatorIPs []string, kcpIPs []string, err error) {
	var aclConfigMap corev1.ConfigMap
	err = kcpClient.Get(ctx, client.ObjectKey{
		Namespace: "kcp-system",
		Name:      aclMapName,
	}, &aclConfigMap)

	if err != nil {
		return operatorIPs, kcpIPs, err
	}

	err = json.Unmarshal([]byte(aclConfigMap.Data[OperatorIpsKey]), &operatorIPs)
	if err != nil {
		return operatorIPs, kcpIPs, err
	}

	kcpIPs, err = unmarshalStringOrSlice([]byte(aclConfigMap.Data[KcpExternalNatIpKey]))
	if err != nil {
		return operatorIPs, nil, errors.Wrapf(err,
			"failed to parse %q in ConfigMap %s/%s: expected a JSON string or array of strings",
			KcpExternalNatIpKey, aclConfigMap.Namespace, aclMapName)
	}

	if len(kcpIPs) == 0 || slices.Contains(kcpIPs, "") {
		return operatorIPs, nil, errors.Errorf(
			"%q in ConfigMap %s/%s must contain at least one non-empty CIDR",
			KcpExternalNatIpKey, aclConfigMap.Namespace, aclMapName)
	}

	return operatorIPs, kcpIPs, nil
}

func unmarshalStringOrSlice(data []byte) ([]string, error) {
	var manyIPs []string
	manyErr := json.Unmarshal(data, &manyIPs)
	if manyErr == nil {
		return manyIPs, nil
	}

	var singleIP string
	if err := json.Unmarshal(data, &singleIP); err != nil {
		return nil, manyErr
	}

	return []string{singleIP}, nil
}

func AclNeedsToBeEnabled(apiServerAclEnabled bool, runtime imv1.Runtime) bool {
	runtimeType := runtime.Spec.Shoot.Provider.Type

	return apiServerAclEnabled &&
		(runtimeType == hyperscaler.TypeAWS || runtimeType == hyperscaler.TypeAzure || runtimeType == hyperscaler.TypeOpenStack) &&
		runtime.Spec.Shoot.Kubernetes.KubeAPIServer.ACL != nil &&
		len(runtime.Spec.Shoot.Kubernetes.KubeAPIServer.ACL.AllowedCIDRs) > 0
}

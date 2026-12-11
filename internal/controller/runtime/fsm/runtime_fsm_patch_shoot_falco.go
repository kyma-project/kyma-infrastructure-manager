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

package fsm

import (
	"context"
	"slices"

	gardener "github.com/gardener/gardener/pkg/apis/core/v1beta1"
	"github.com/kyma-project/infrastructure-manager/internal/log_level"
	"github.com/kyma-project/infrastructure-manager/pkg/gardener/shoot/extender/extensions"
	appsv1 "k8s.io/api/apps/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// falcoManagedByGardener returns true when the shoot already has the shoot-falco-service
// extension, meaning Gardener (not the customer) manages the Falco installation.
func falcoManagedByGardener(shoot *gardener.Shoot) bool {
	if shoot == nil {
		return false
	}
	return slices.ContainsFunc(shoot.Spec.Extensions, func(e gardener.Extension) bool {
		return e.Type == extensions.FalcoExtensionType
	})
}

// isFalcoInstalledByCustomer checks the SKR for a customer-managed Falco DaemonSet
// (identified by the standard Helm label app.kubernetes.io/name=falco).
// Returns false and logs on any error so the caller can fail-open.
func isFalcoInstalledByCustomer(ctx context.Context, m *fsm, s *systemState) bool {
	runtimeClient, err := m.RuntimeClientGetter.Get(ctx, s.instance)
	if err != nil {
		m.log.Error(err, "Failed to get runtime client for Falco check")
		return false
	}

	var dsList appsv1.DaemonSetList
	if err := runtimeClient.List(ctx, &dsList, client.MatchingLabels{"app.kubernetes.io/name": "falco"}); err != nil {
		m.log.Error(err, "Failed to list DaemonSets for Falco check")
		return false
	}

	if len(dsList.Items) > 0 {
		m.log.V(log_level.DEBUG).Info("Customer-managed Falco installation detected, skipping Gardener extension", "instance", s.instance.Name)
		return true
	}

	return false
}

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
	"fmt"

	imv1 "github.com/kyma-project/infrastructure-manager/api/v1"
	"github.com/kyma-project/infrastructure-manager/pkg/auditlog"
	"github.com/kyma-project/infrastructure-manager/pkg/gardener/shoot/extender/auditlogs"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
)

// resolveAuditLogData determines which audit log configuration to use based on:
// - Global feature flag (DedicatedAuditLoggingEnabled)
// - Runtime flag (spec.auditLogAccessEnabled)
// - Existing AuditLog assignment
// Returns the audit log data in extender format and optional state transition in case of error
func resolveAuditLogData(ctx context.Context, m *fsm, s *systemState) (auditlogs.AuditLogData, stateFn, *ctrl.Result, error) {
	// Global feature disabled → use shared config
	if !m.DedicatedAuditLoggingEnabled {
		return getSharedAuditLogDataWithErrorHandling(ctx, m, s)
	}

	runtimeID := s.instance.Labels[imv1.LabelKymaRuntimeID]

	// Check if AuditLog is already assigned (irreversibility check)
	existingData, existingErr := m.AuditLogDataProvider.GetDedicatedAuditLogData(ctx, runtimeID, false)
	if existingErr == nil {
		if !s.instance.IsDedicatedAuditLogEnabled() {
			m.log.Info("Dedicated audit logging is irreversible - ignoring attempt to disable",
				"runtimeID", runtimeID)
		}
		return toExtenderAuditLogData(existingData, true), nil, nil, nil
	}

	if !s.instance.IsDedicatedAuditLogEnabled() {
		return getSharedAuditLogDataWithErrorHandling(ctx, m, s)
	}

	return claimDedicatedAuditLog(ctx, m, s, runtimeID)
}

// getSharedAuditLogDataWithErrorHandling retrieves shared config and handles errors
func getSharedAuditLogDataWithErrorHandling(ctx context.Context, m *fsm, s *systemState) (auditlogs.AuditLogData, stateFn, *ctrl.Result, error) {
	data, err := m.AuditLogDataProvider.GetSharedAuditLogData(
		ctx,
		s.instance.Spec.Shoot.Provider.Type,
		s.instance.Spec.Shoot.Region,
	)

	if err != nil {
		m.log.Error(err, msgFailedToConfigureAuditlogs)

		if m.AuditLogMandatory {
			m.Metrics.IncRuntimeFSMStopCounter()
			nextState, res, stateErr := updateStateFailedWithErrorAndStop(
				&s.instance,
				imv1.ConditionTypeRuntimeProvisioned,
				imv1.ConditionReasonAuditLogError,
				msgFailedToConfigureAuditlogs)
			return auditlogs.AuditLogData{}, nextState, res, stateErr
		}
	}

	return toExtenderAuditLogData(data, false), nil, nil, err
}

// claimDedicatedAuditLog claims an AuditLogCR for upgrade scenario
func claimDedicatedAuditLog(ctx context.Context, m *fsm, s *systemState, runtimeID string) (auditlogs.AuditLogData, stateFn, *ctrl.Result, error) {
	m.log.Info("Upgrading shared to dedicated audit logging",
		"runtimeID", runtimeID,
		"region", s.instance.Spec.Shoot.Region)

	data, err := m.AuditLogDataProvider.ClaimAuditLog(
		ctx,
		s.instance.Spec.Shoot.Region,
		runtimeID,
	)

	if err != nil {
		msg := fmt.Sprintf("Dedicated audit logging requested but no available configuration found: %v", err)
		m.log.Error(err, "Cannot upgrade runtime to dedicated audit logging")
		m.Metrics.IncRuntimeFSMStopCounter()
		nextState, res, stateErr := updateStateFailedWithErrorAndStop(
			&s.instance,
			imv1.ConditionTypeRuntimeProvisioned,
			imv1.ConditionReasonCustomAuditLogError,
			msg)
		return auditlogs.AuditLogData{}, nextState, res, stateErr
	}

	m.log.Info("Successfully claimed dedicated audit log for runtime upgrade",
		"runtimeID", runtimeID,
		"tenantID", data.TenantID)

	s.instance.UpdateStatePending(
		imv1.ConditionTypeCustomAuditLogConfigured,
		imv1.ConditionReasonCustomAuditLogConfigured,
		metav1.ConditionUnknown,
		"Dedicated audit logging claimed, configuring shoot",
	)

	return toExtenderAuditLogData(data, true), nil, nil, nil
}

// toExtenderAuditLogData converts auditlog.AuditLogData to extender auditlogs.AuditLogData
func toExtenderAuditLogData(data auditlog.AuditLogData, dedicated bool) auditlogs.AuditLogData {
	return auditlogs.AuditLogData{
		TenantID:   data.TenantID,
		ServiceURL: data.ServiceURL,
		SecretName: data.SecretName,
		Dedicated:  dedicated,
	}
}

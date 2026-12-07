// SPDX-FileCopyrightText: the secureCodeBox authors
//
// SPDX-License-Identifier: Apache-2.0

package scancontrollers

import (
	"encoding/json"
	"fmt"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/util/strategicpatch"
)

// defaultContainerSecurityContext is the context parser and hook containers run with.
func defaultContainerSecurityContext() *corev1.SecurityContext {
	runAsNonRoot := true
	allowPrivilegeEscalation := false
	readOnlyRootFilesystem := true
	privileged := false
	securityContext := &corev1.SecurityContext{
		RunAsNonRoot:             &runAsNonRoot,
		AllowPrivilegeEscalation: &allowPrivilegeEscalation,
		ReadOnlyRootFilesystem:   &readOnlyRootFilesystem,
		Privileged:               &privileged,
		Capabilities: &corev1.Capabilities{
			Drop: []corev1.Capability{"ALL"},
		},
	}
	return securityContext
}

// containerSecurityContext merges a configured container security context over the
// defaults, so that configuring one field keeps the others. Nested objects merge field by
// field; lists such as capabilities.drop replace the default list.
func containerSecurityContext(configured *corev1.SecurityContext) (*corev1.SecurityContext, error) {
	defaults := defaultContainerSecurityContext()
	if configured == nil {
		return defaults, nil
	}
	original, err := json.Marshal(defaults)
	if err != nil {
		return nil, fmt.Errorf("encoding default security context: %w", err)
	}
	patch, err := json.Marshal(configured)
	if err != nil {
		return nil, fmt.Errorf("encoding configured security context: %w", err)
	}
	merged, err := strategicpatch.StrategicMergePatch(original, patch, corev1.SecurityContext{})
	if err != nil {
		return nil, fmt.Errorf("merging security context: %w", err)
	}
	securityContext := &corev1.SecurityContext{}
	err = json.Unmarshal(merged, securityContext)
	if err != nil {
		return nil, fmt.Errorf("decoding merged security context: %w", err)
	}
	return securityContext, nil
}

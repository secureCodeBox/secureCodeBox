// SPDX-FileCopyrightText: the secureCodeBox authors
//
// SPDX-License-Identifier: Apache-2.0

//go:build fast

package scancontrollers

import (
	"context"
	"testing"
	"time"

	. "github.com/onsi/gomega"
	executionv1 "github.com/secureCodeBox/secureCodeBox/operator/apis/execution/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// securityContextCases are shared by the parser and hook tests: both Jobs start from the
// same container defaults.
var securityContextCases = []struct {
	name       string
	settings   map[string]interface{}
	container  func() *corev1.SecurityContext
	pod        *corev1.PodSecurityContext
	deadline   *int64
	parserOnly bool
}{
	{name: "default", container: hardenedSecurityContext},
	{
		name: "identity",
		settings: map[string]interface{}{
			"securityContext":    map[string]interface{}{"runAsUser": int64(1001), "runAsGroup": int64(1001)},
			"podSecurityContext": map[string]interface{}{"fsGroup": int64(1001), "seccompProfile": map[string]interface{}{"type": "RuntimeDefault"}},
		},
		container: func() *corev1.SecurityContext {
			context := hardenedSecurityContext()
			context.RunAsUser = int64Pointer(1001)
			context.RunAsGroup = int64Pointer(1001)
			return context
		},
		pod: &corev1.PodSecurityContext{
			FSGroup:        int64Pointer(1001),
			SeccompProfile: &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault},
		},
	},
	{
		name: "override-defaults",
		settings: map[string]interface{}{
			"securityContext": map[string]interface{}{
				"readOnlyRootFilesystem": false,
				"capabilities":           map[string]interface{}{"add": []interface{}{"NET_BIND_SERVICE"}},
			},
		},
		container: func() *corev1.SecurityContext {
			context := hardenedSecurityContext()
			readOnlyRootFilesystem := false
			context.ReadOnlyRootFilesystem = &readOnlyRootFilesystem
			context.Capabilities.Add = []corev1.Capability{"NET_BIND_SERVICE"}
			return context
		},
	},
	{
		name:       "deadline",
		settings:   map[string]interface{}{"activeDeadlineSeconds": int64(600)},
		container:  hardenedSecurityContext,
		deadline:   int64Pointer(600),
		parserOnly: true,
	},
}

func TestParserExecutionControls(t *testing.T) {
	environment := newGeneratedJobEnvironment(t)
	for _, test := range securityContextCases {
		for _, clusterWide := range []bool{false, true} {
			name := test.name
			if clusterWide {
				name += "-cluster-wide"
			}
			t.Run(name, func(t *testing.T) {
				g := NewWithT(t)
				ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
				defer cancel()
				scan := environment.createScan(t, "parser-"+name)
				definition := parserDefinition(t, scan.Namespace, test.settings)
				var cachedDefinition client.Object = &executionv1.ParseDefinition{}
				if clusterWide {
					mode := executionv1.ClusterWide
					scan.Spec.ResourceMode = &mode
					err := environment.client.Update(ctx, scan)
					g.Expect(err).NotTo(HaveOccurred())
					definition.SetKind("ClusterParseDefinition")
					definition.SetNamespace("")
					definition.SetName(name)
					scan.Status.RawResultType = name
					cachedDefinition = &executionv1.ClusterParseDefinition{}
				}
				err := environment.client.Create(ctx, definition)
				g.Expect(err).NotTo(HaveOccurred())
				environment.waitForCachedObject(t, ctx, definition, cachedDefinition)
				scan.Status.State = executionv1.ScanStateScanCompleted
				if !clusterWide {
					scan.Status.RawResultType = "example"
				}
				scan.Status.RawResultFile = "results.json"
				err = environment.client.Status().Update(ctx, scan)
				g.Expect(err).NotTo(HaveOccurred())
				err = environment.reconciler.startParser(scan)
				g.Expect(err).NotTo(HaveOccurred())

				job := environment.generatedJob(t, scan)
				g.Expect(job.Spec.ActiveDeadlineSeconds).To(Equal(test.deadline))
				g.Expect(job.Spec.Template.Spec.Containers[0].SecurityContext).To(Equal(test.container()))
				// The API server defaults an unset Pod security context to an empty one.
				wantPod := test.pod
				if wantPod == nil {
					wantPod = &corev1.PodSecurityContext{}
				}
				g.Expect(job.Spec.Template.Spec.SecurityContext).To(Equal(wantPod))
				g.Expect(job.Spec.Template.Spec.Containers[0].Resources.Requests.Memory().String()).To(Equal("128Mi"))
				g.Expect(job.Spec.Template.Spec.ServiceAccountName).To(Equal("parser"))
			})
		}
	}

	t.Run("reject-invalid-controls", func(t *testing.T) {
		g := NewWithT(t)
		scan := environment.createScan(t, "parser-invalid")
		invalidSettings := []map[string]interface{}{
			{"activeDeadlineSeconds": int64(0)},
			{"securityContext": map[string]interface{}{"runAsUser": "root"}},
		}
		for _, settings := range invalidSettings {
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			definition := parserDefinition(t, scan.Namespace, settings)
			err := environment.client.Create(ctx, definition)
			cancel()
			g.Expect(apierrors.IsInvalid(err)).To(BeTrue(), "settings: %v, error: %v", settings, err)
		}
	})
}

func parserDefinition(t *testing.T, namespace string, settings map[string]interface{}) *unstructured.Unstructured {
	t.Helper()
	g := NewWithT(t)
	memoryRequest := resource.MustParse("128Mi")
	definition := &executionv1.ParseDefinition{
		TypeMeta:   metav1.TypeMeta{APIVersion: executionv1.GroupVersion.String(), Kind: "ParseDefinition"},
		ObjectMeta: metav1.ObjectMeta{Name: "example", Namespace: namespace},
		Spec: executionv1.ParseDefinitionSpec{
			Image:     "example.com/parser:test",
			Resources: corev1.ResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceMemory: memoryRequest}},
		},
	}
	object, err := runtime.DefaultUnstructuredConverter.ToUnstructured(definition)
	g.Expect(err).NotTo(HaveOccurred())
	for name, value := range settings {
		err = unstructured.SetNestedField(object, value, "spec", name)
		g.Expect(err).NotTo(HaveOccurred())
	}
	result := &unstructured.Unstructured{Object: object}
	return result
}

// hardenedSecurityContext is the container security context the operator applies when
// nothing is configured.
func hardenedSecurityContext() *corev1.SecurityContext {
	runAsNonRoot := true
	allowPrivilegeEscalation := false
	readOnlyRootFilesystem := true
	privileged := false
	context := &corev1.SecurityContext{
		RunAsNonRoot:             &runAsNonRoot,
		AllowPrivilegeEscalation: &allowPrivilegeEscalation,
		ReadOnlyRootFilesystem:   &readOnlyRootFilesystem,
		Privileged:               &privileged,
		Capabilities:             &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}},
	}
	return context
}

func int64Pointer(value int64) *int64 {
	pointer := &value
	return pointer
}

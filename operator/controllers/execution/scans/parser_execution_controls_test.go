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

func TestParserExecutionControls(t *testing.T) {
	environment := newGeneratedJobEnvironment(t)
	tests := []struct {
		name        string
		settings    map[string]interface{}
		user        *int64
		group       *int64
		deadline    *int64
		clusterWide bool
	}{
		{name: "default"},
		{name: "configured", settings: map[string]interface{}{"runAsUser": int64(1001), "runAsGroup": int64(1001), "activeDeadlineSeconds": int64(600)}, user: int64Pointer(1001), group: int64Pointer(1001), deadline: int64Pointer(600)},
		{name: "user-only", settings: map[string]interface{}{"runAsUser": int64(1001)}, user: int64Pointer(1001)},
		{name: "group-only", settings: map[string]interface{}{"runAsGroup": int64(0)}, group: int64Pointer(0)},
		{name: "deadline-only", settings: map[string]interface{}{"activeDeadlineSeconds": int64(600)}, deadline: int64Pointer(600)},
		{name: "cluster-wide", settings: map[string]interface{}{"runAsUser": int64(1001), "runAsGroup": int64(1001), "activeDeadlineSeconds": int64(600)}, user: int64Pointer(1001), group: int64Pointer(1001), deadline: int64Pointer(600), clusterWide: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			g := NewWithT(t)
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			scan := environment.createScan(t, "parser-"+test.name)
			definition := parserDefinition(t, scan.Namespace, test.settings)
			if test.clusterWide {
				mode := executionv1.ClusterWide
				scan.Spec.ResourceMode = &mode
				err := environment.client.Update(ctx, scan)
				g.Expect(err).NotTo(HaveOccurred())
				definition.SetKind("ClusterParseDefinition")
				definition.SetNamespace("")
			}
			err := environment.client.Create(ctx, definition)
			g.Expect(err).NotTo(HaveOccurred())
			var cachedDefinition client.Object = &executionv1.ParseDefinition{}
			if test.clusterWide {
				cachedDefinition = &executionv1.ClusterParseDefinition{}
			}
			environment.waitForCachedObject(t, ctx, definition, cachedDefinition)
			scan.Status.State = executionv1.ScanStateScanCompleted
			scan.Status.RawResultType = "example"
			scan.Status.RawResultFile = "results.json"
			err = environment.client.Status().Update(ctx, scan)
			g.Expect(err).NotTo(HaveOccurred())
			err = environment.reconciler.startParser(scan)
			g.Expect(err).NotTo(HaveOccurred())
			job := environment.generatedJob(t, scan)
			g.Expect(job.Spec.ActiveDeadlineSeconds).To(Equal(test.deadline))
			security := job.Spec.Template.Spec.Containers[0].SecurityContext
			g.Expect(security.RunAsUser).To(Equal(test.user))
			g.Expect(security.RunAsGroup).To(Equal(test.group))
			g.Expect(security.RunAsNonRoot).To(HaveValue(BeTrue()))
			g.Expect(security.AllowPrivilegeEscalation).To(HaveValue(BeFalse()))
			g.Expect(security.ReadOnlyRootFilesystem).To(HaveValue(BeTrue()))
			g.Expect(security.Privileged).To(HaveValue(BeFalse()))
			g.Expect(security.Capabilities.Drop).To(Equal([]corev1.Capability{"ALL"}))
			g.Expect(job.Spec.Template.Spec.Containers[0].Resources.Requests.Memory().String()).To(Equal("128Mi"))
			g.Expect(job.Spec.Template.Spec.ServiceAccountName).To(Equal("parser"))
		})
	}

	t.Run("reject-invalid-controls", func(t *testing.T) {
		g := NewWithT(t)
		scan := environment.createScan(t, "parser-invalid")
		invalidSettings := []map[string]interface{}{
			{"runAsUser": int64(0)},
			{"runAsGroup": int64(-1)},
			{"activeDeadlineSeconds": int64(0)},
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

func int64Pointer(value int64) *int64 {
	pointer := &value
	return pointer
}

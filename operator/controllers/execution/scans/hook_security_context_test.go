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
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

func TestHookSecurityContext(t *testing.T) {
	environment := newGeneratedJobEnvironment(t)
	for _, test := range securityContextCases {
		if test.parserOnly {
			continue
		}
		for _, clusterWide := range []bool{false, true} {
			name := test.name
			if clusterWide {
				name += "-cluster-wide"
			}
			t.Run(name, func(t *testing.T) {
				g := NewWithT(t)
				ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
				defer cancel()
				scan := environment.createScan(t, "hook-"+name)
				hook := hookDefinition(t, scan.Namespace, test.settings)
				var stored client.Object = &executionv1.ScanCompletionHook{}
				if clusterWide {
					hook.SetKind("ClusterScanCompletionHook")
					hook.SetNamespace("")
					hook.SetName(name)
					stored = &executionv1.ClusterScanCompletionHook{}
				}
				err := environment.client.Create(ctx, hook)
				g.Expect(err).NotTo(HaveOccurred())
				// Read the hook back so that the Job is built from what the API server kept.
				err = environment.client.Get(ctx, client.ObjectKeyFromObject(hook), stored)
				g.Expect(err).NotTo(HaveOccurred())
				var spec *executionv1.ScanCompletionHookSpec
				switch object := stored.(type) {
				case *executionv1.ScanCompletionHook:
					spec = &object.Spec
				case *executionv1.ClusterScanCompletionHook:
					spec = &object.Spec
				}

				job, err := generateJobForHook(hook.GetName(), spec, scan, nil, "scan-completion-hook")
				g.Expect(err).NotTo(HaveOccurred())
				g.Expect(job.Spec.Template.Spec.Containers[0].SecurityContext).To(Equal(test.container()))
				g.Expect(job.Spec.Template.Spec.SecurityContext).To(Equal(test.pod))
				err = environment.client.Create(ctx, job)
				g.Expect(err).NotTo(HaveOccurred())
			})
		}
	}
}

func hookDefinition(t *testing.T, namespace string, settings map[string]interface{}) *unstructured.Unstructured {
	t.Helper()
	g := NewWithT(t)
	hook := &executionv1.ScanCompletionHook{
		TypeMeta:   metav1.TypeMeta{APIVersion: executionv1.GroupVersion.String(), Kind: "ScanCompletionHook"},
		ObjectMeta: metav1.ObjectMeta{Name: "example", Namespace: namespace},
		Spec: executionv1.ScanCompletionHookSpec{
			Type:  executionv1.ReadOnly,
			Image: "example.com/hook:test",
		},
	}
	object, err := runtime.DefaultUnstructuredConverter.ToUnstructured(hook)
	g.Expect(err).NotTo(HaveOccurred())
	for name, value := range settings {
		err = unstructured.SetNestedField(object, value, "spec", name)
		g.Expect(err).NotTo(HaveOccurred())
	}
	result := &unstructured.Unstructured{Object: object}
	return result
}

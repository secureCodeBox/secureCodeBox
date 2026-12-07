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
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestScanResultsVolumeTemplate(t *testing.T) {
	environment := newGeneratedJobEnvironment(t)
	tests := []struct {
		name         string
		source       *corev1.VolumeSource
		wantError    bool
		noExtraMount bool
	}{
		{name: "default"},
		{name: "bounded", source: &corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{SizeLimit: quantityPointer("128Mi")}}},
		{name: "bounded-unmounted", source: &corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{SizeLimit: quantityPointer("128Mi")}}, noExtraMount: true},
		{name: "memory", source: &corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{Medium: corev1.StorageMediumMemory, SizeLimit: quantityPointer("64Mi")}}},
		{name: "incompatible", source: &corev1.VolumeSource{Secret: &corev1.SecretVolumeSource{SecretName: "example"}}, wantError: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			g := NewWithT(t)
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			scan := environment.createScan(t, "results-"+test.name)
			volumes := []corev1.Volume{{Name: "extra", VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{SizeLimit: quantityPointer("1Mi")}}}}
			if test.source != nil {
				volumes = append(volumes, corev1.Volume{Name: "scan-results", VolumeSource: *test.source})
			}
			scanType := &executionv1.ScanType{
				ObjectMeta: metav1.ObjectMeta{Name: "example", Namespace: scan.Namespace},
				Spec: executionv1.ScanTypeSpec{
					ExtractResults: executionv1.ExtractResults{Type: "example", Location: "/home/securecodebox/results.json"},
					JobTemplate: batchv1.Job{Spec: batchv1.JobSpec{Template: corev1.PodTemplateSpec{Spec: corev1.PodSpec{
						RestartPolicy: corev1.RestartPolicyNever,
						Containers:    []corev1.Container{{Name: "scanner", Image: "example.com/scanner:test"}},
						Volumes:       volumes,
					}}}},
				},
			}
			if !test.noExtraMount {
				scanType.Spec.JobTemplate.Spec.Template.Spec.Containers[0].VolumeMounts = []corev1.VolumeMount{{Name: "extra", MountPath: "/extra"}}
			}
			err := environment.client.Create(ctx, scanType)
			g.Expect(err).NotTo(HaveOccurred())
			cachedScanType := &executionv1.ScanType{}
			environment.waitForCachedObject(t, ctx, scanType, cachedScanType)
			job, err := environment.reconciler.constructJobForScan(scan, &cachedScanType.Spec)
			if test.wantError {
				g.Expect(err).To(MatchError(ContainSubstring("scan-results")))
				g.Expect(job).To(BeNil())
				return
			}
			g.Expect(err).NotTo(HaveOccurred())
			err = environment.client.Create(ctx, job)
			g.Expect(err).NotTo(HaveOccurred())
			job = environment.generatedJob(t, scan)
			g.Expect(job.Spec.Template.Spec.Volumes).To(HaveLen(2))
			g.Expect(job.Spec.Template.Spec.Volumes[0]).To(Equal(volumes[0]))
			resultVolume := job.Spec.Template.Spec.Volumes[1]
			g.Expect(resultVolume.Name).To(Equal("scan-results"))
			if test.source == nil {
				g.Expect(resultVolume.EmptyDir).To(Equal(&corev1.EmptyDirVolumeSource{}))
				return
			}
			g.Expect(resultVolume.VolumeSource).To(Equal(*test.source))
		})
	}
}

func quantityPointer(value string) *resource.Quantity {
	quantity := resource.MustParse(value)
	pointer := &quantity
	return pointer
}

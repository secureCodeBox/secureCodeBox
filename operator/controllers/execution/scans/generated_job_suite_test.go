// SPDX-FileCopyrightText: the secureCodeBox authors
//
// SPDX-License-Identifier: Apache-2.0

//go:build fast

package scancontrollers

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/go-logr/logr"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	. "github.com/onsi/gomega"
	executionv1 "github.com/secureCodeBox/secureCodeBox/operator/apis/execution/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"
)

type generatedJobEnvironment struct {
	client     client.Client
	reconciler *ScanReconciler
}

func newGeneratedJobEnvironment(t *testing.T) *generatedJobEnvironment {
	t.Helper()
	g := NewWithT(t)
	t.Setenv("S3_BUCKET", "scan-results")
	t.Setenv("LURKER_IMAGE", "example.com/lurker:test")

	environment := &envtest.Environment{
		CRDDirectoryPaths:        []string{filepath.Join("..", "..", "..", "crds")},
		ErrorIfCRDPathMissing:    true,
		ControlPlaneStartTimeout: time.Minute,
		ControlPlaneStopTimeout:  time.Minute,
	}
	config, err := environment.Start()
	g.Expect(err).NotTo(HaveOccurred())
	t.Cleanup(func() {
		stopErr := environment.Stop()
		g.Expect(stopErr).NotTo(HaveOccurred())
	})

	scheme := runtime.NewScheme()
	err = corev1.AddToScheme(scheme)
	g.Expect(err).NotTo(HaveOccurred())
	err = batchv1.AddToScheme(scheme)
	g.Expect(err).NotTo(HaveOccurred())
	err = rbacv1.AddToScheme(scheme)
	g.Expect(err).NotTo(HaveOccurred())
	err = executionv1.AddToScheme(scheme)
	g.Expect(err).NotTo(HaveOccurred())

	apiClient, err := client.New(config, client.Options{Scheme: scheme})
	g.Expect(err).NotTo(HaveOccurred())
	manager, err := ctrl.NewManager(config, ctrl.Options{
		Scheme:  scheme,
		Metrics: metricsserver.Options{BindAddress: "0"},
	})
	g.Expect(err).NotTo(HaveOccurred())
	ctx, cancel := context.WithCancel(context.Background())
	err = manager.GetFieldIndexer().IndexField(ctx, &batchv1.Job{}, ownerKey, func(object client.Object) []string {
		owner := metav1.GetControllerOf(object)
		if owner == nil {
			return nil
		}
		names := []string{owner.Name}
		return names
	})
	g.Expect(err).NotTo(HaveOccurred())
	managerResult := make(chan error, 1)
	go func() {
		managerResult <- manager.Start(ctx)
	}()
	t.Cleanup(func() {
		cancel()
		managerErr := <-managerResult
		g.Expect(managerErr).NotTo(HaveOccurred())
	})
	syncContext, cancelSync := context.WithTimeout(ctx, time.Minute)
	for _, object := range []client.Object{
		&executionv1.ScanType{},
		&executionv1.ParseDefinition{},
		&executionv1.ClusterParseDefinition{},
	} {
		_, err = manager.GetCache().GetInformer(syncContext, object)
		g.Expect(err).NotTo(HaveOccurred())
	}
	synced := manager.GetCache().WaitForCacheSync(syncContext)
	cancelSync()
	g.Expect(synced).To(BeTrue())

	reconciler := &ScanReconciler{
		Client:      manager.GetClient(),
		Log:         logr.Discard(),
		Scheme:      scheme,
		MinioClient: *newGeneratedJobS3Client(t),
	}
	result := &generatedJobEnvironment{client: apiClient, reconciler: reconciler}
	return result
}

func newGeneratedJobS3Client(t *testing.T) *minio.Client {
	t.Helper()
	g := NewWithT(t)
	s3Client, err := minio.New("s3.example.com", &minio.Options{
		Creds:  credentials.NewStaticV4("access-key", "secret-key", ""),
		Region: "us-east-1",
		Secure: true,
	})
	g.Expect(err).NotTo(HaveOccurred())
	return s3Client
}

func (environment *generatedJobEnvironment) createScan(t *testing.T, namespace string) *executionv1.Scan {
	t.Helper()
	g := NewWithT(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	namespaceObject := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: namespace}}
	err := environment.client.Create(ctx, namespaceObject)
	g.Expect(err).NotTo(HaveOccurred())
	scan := &executionv1.Scan{
		ObjectMeta: metav1.ObjectMeta{Name: "example", Namespace: namespace},
		Spec:       executionv1.ScanSpec{ScanType: "example", Parameters: []string{"example.com"}},
	}
	err = environment.client.Create(ctx, scan)
	g.Expect(err).NotTo(HaveOccurred())
	return scan
}

func (environment *generatedJobEnvironment) waitForCachedObject(t *testing.T, ctx context.Context, expected, observed client.Object) {
	t.Helper()
	g := NewWithT(t)
	key := client.ObjectKeyFromObject(expected)
	uid := expected.GetUID()
	version := expected.GetResourceVersion()
	g.Eventually(ctx, func(g Gomega) {
		err := environment.reconciler.Client.Get(ctx, key, observed)
		g.Expect(err).NotTo(HaveOccurred())
		g.Expect(observed.GetUID()).To(Equal(uid))
		g.Expect(observed.GetResourceVersion()).To(Equal(version))
	}).Should(Succeed())
}

func (environment *generatedJobEnvironment) generatedJob(t *testing.T, scan *executionv1.Scan) *batchv1.Job {
	t.Helper()
	g := NewWithT(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	jobs := &batchv1.JobList{}
	err := environment.client.List(ctx, jobs, client.InNamespace(scan.Namespace))
	g.Expect(err).NotTo(HaveOccurred())
	g.Expect(jobs.Items).To(HaveLen(1))
	job := &batchv1.Job{}
	key := types.NamespacedName{Name: jobs.Items[0].Name, Namespace: scan.Namespace}
	err = environment.client.Get(ctx, key, job)
	g.Expect(err).NotTo(HaveOccurred())
	owner := metav1.GetControllerOf(job)
	g.Expect(owner).NotTo(BeNil())
	g.Expect(owner.UID).To(Equal(scan.UID))
	return job
}

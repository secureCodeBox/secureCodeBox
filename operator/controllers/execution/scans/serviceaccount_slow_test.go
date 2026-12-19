// SPDX-FileCopyrightText: the secureCodeBox authors
//
// SPDX-License-Identifier: Apache-2.0

//go:build slow

package scancontrollers

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/go-logr/logr"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	. "github.com/onsi/gomega"
	executionv1 "github.com/secureCodeBox/secureCodeBox/operator/apis/execution/v1"
	authorizationv1 "k8s.io/api/authorization/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/yaml"
	"k8s.io/client-go/rest"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"
)

// staleRules stands in for a Role left behind by an earlier operator version.
var staleRules = []rbacv1.PolicyRule{
	{APIGroups: []string{""}, Resources: []string{"pods"}, Verbs: []string{"get", "list"}},
}

// TestServiceAccountProvisioning runs the operator under its own ClusterRole
// (templates/rbac/role.yaml) against an API server, with and without the
// permission to update Roles that a release once dropped (#2003).
func TestServiceAccountProvisioning(t *testing.T) {
	t.Setenv("S3_BUCKET", "scan-results")
	t.Setenv("LURKER_IMAGE", "example.com/lurker:test")

	environment := &envtest.Environment{
		CRDDirectoryPaths:     []string{filepath.Join("..", "..", "..", "crds")},
		ErrorIfCRDPathMissing: true,
	}
	adminConfig, err := environment.Start()
	if err != nil {
		t.Fatalf("starting envtest: %v", err)
	}
	t.Cleanup(func() {
		stopErr := environment.Stop()
		if stopErr != nil {
			t.Errorf("stopping envtest: %v", stopErr)
		}
	})

	scheme := runtime.NewScheme()
	for _, add := range []func(*runtime.Scheme) error{
		corev1.AddToScheme, batchv1.AddToScheme, rbacv1.AddToScheme,
		authorizationv1.AddToScheme, executionv1.AddToScheme,
	} {
		err = add(scheme)
		if err != nil {
			t.Fatalf("building scheme: %v", err)
		}
	}
	admin, err := client.New(adminConfig, client.Options{Scheme: scheme})
	if err != nil {
		t.Fatalf("creating admin client: %v", err)
	}

	operations := []struct {
		name    string
		account string
		jobType string
		run     func(r *ScanReconciler, scan *executionv1.Scan) error
	}{
		{
			name:    "scan",
			account: "lurker",
			jobType: "scanner",
			run:     func(r *ScanReconciler, scan *executionv1.Scan) error { return r.startScan(scan) },
		},
		{
			name:    "parser",
			account: "parser",
			jobType: "parser",
			run:     func(r *ScanReconciler, scan *executionv1.Scan) error { return r.startParser(scan) },
		},
		{
			name:    "hook",
			account: "scan-completion-hook",
			jobType: "read-only-hook",
			run: func(r *ScanReconciler, scan *executionv1.Scan) error {
				hook := &executionv1.ScanCompletionHookSpec{Type: executionv1.ReadOnly, Image: "example.com/hook:test"}
				_, hookErr := r.createJobForHook("example-hook", hook, scan, nil)
				return hookErr
			},
		},
	}

	for _, operation := range operations {
		for _, canUpdateRoles := range []bool{false, true} {
			name := operation.name + "-role-update-refused"
			if canUpdateRoles {
				name = operation.name + "-role-update-allowed"
			}
			t.Run(name, func(t *testing.T) {
				g := NewWithT(t)
				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
				defer cancel()

				namespace := createFixtures(t, ctx, admin, name, operation.account)
				operatorConfig := operatorIdentity(t, ctx, environment, admin, name, namespace, canUpdateRoles)
				reconciler := startReconciler(t, ctx, operatorConfig, scheme)

				scan := &executionv1.Scan{}
				err := admin.Get(ctx, client.ObjectKey{Namespace: namespace, Name: "example"}, scan)
				g.Expect(err).NotTo(HaveOccurred())
				scan.Status.RawResultType = "example-json"
				scan.Status.RawResultFile = "results.json"

				err = operation.run(reconciler, scan)

				role := &rbacv1.Role{}
				getErr := admin.Get(ctx, client.ObjectKey{Namespace: namespace, Name: operation.account}, role)
				g.Expect(getErr).NotTo(HaveOccurred())
				jobs := &batchv1.JobList{}
				listErr := admin.List(ctx, jobs, client.InNamespace(namespace), client.MatchingLabels{"securecodebox.io/job-type": operation.jobType})
				g.Expect(listErr).NotTo(HaveOccurred())

				if !canUpdateRoles {
					g.Expect(apierrors.IsForbidden(err)).To(BeTrue(), "expected the refused Role update, got %v", err)
					g.Expect(role.Rules).To(Equal(staleRules))
					g.Expect(jobs.Items).To(BeEmpty())
					return
				}
				g.Expect(err).NotTo(HaveOccurred())
				g.Expect(role.Rules).NotTo(Equal(staleRules))
				g.Expect(jobs.Items).To(HaveLen(1))
				g.Expect(jobs.Items[0].Spec.Template.Spec.ServiceAccountName).To(Equal(operation.account))
			})
		}
	}
}

// createFixtures creates a namespace holding a Scan, the ScanType and
// ParseDefinition it refers to, and the account, a stale Role and the
// RoleBinding an earlier operator version left for the given account name.
func createFixtures(t *testing.T, ctx context.Context, admin client.Client, namespace, account string) string {
	t.Helper()
	g := NewWithT(t)
	objects := []client.Object{
		&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: namespace}},
		&corev1.ServiceAccount{ObjectMeta: metav1.ObjectMeta{Name: account, Namespace: namespace}},
		&rbacv1.Role{ObjectMeta: metav1.ObjectMeta{Name: account, Namespace: namespace}, Rules: staleRules},
		&rbacv1.RoleBinding{
			ObjectMeta: metav1.ObjectMeta{Name: account, Namespace: namespace},
			Subjects:   []rbacv1.Subject{{Kind: "ServiceAccount", Name: account}},
			RoleRef:    rbacv1.RoleRef{Kind: "Role", Name: account, APIGroup: "rbac.authorization.k8s.io"},
		},
		&executionv1.ScanType{
			ObjectMeta: metav1.ObjectMeta{Name: "example", Namespace: namespace},
			Spec: executionv1.ScanTypeSpec{
				ExtractResults: executionv1.ExtractResults{Type: "example-json", Location: "/home/securecodebox/results.json"},
				JobTemplate: batchv1.Job{Spec: batchv1.JobSpec{Template: corev1.PodTemplateSpec{Spec: corev1.PodSpec{
					RestartPolicy: corev1.RestartPolicyNever,
					Containers:    []corev1.Container{{Name: "scanner", Image: "example.com/scanner:test"}},
				}}}},
			},
		},
		&executionv1.ParseDefinition{
			ObjectMeta: metav1.ObjectMeta{Name: "example-json", Namespace: namespace},
			Spec:       executionv1.ParseDefinitionSpec{Image: "example.com/parser:test"},
		},
		&executionv1.Scan{
			ObjectMeta: metav1.ObjectMeta{Name: "example", Namespace: namespace},
			Spec:       executionv1.ScanSpec{ScanType: "example", Parameters: []string{"example.com"}},
		},
	}
	for _, object := range objects {
		err := admin.Create(ctx, object)
		g.Expect(err).NotTo(HaveOccurred())
	}
	return namespace
}

// operatorIdentity binds a new user to the operator's ClusterRole, optionally
// without the update verb on Roles, and waits until the API server applies it.
func operatorIdentity(t *testing.T, ctx context.Context, environment *envtest.Environment, admin client.Client, name, namespace string, canUpdateRoles bool) *rest.Config {
	t.Helper()
	g := NewWithT(t)

	manifest, err := os.Open(filepath.Join("..", "..", "..", "templates", "rbac", "role.yaml"))
	g.Expect(err).NotTo(HaveOccurred())
	defer manifest.Close()
	// The license header before the first "---" decodes as an empty document.
	clusterRole := &rbacv1.ClusterRole{}
	decoder := yaml.NewYAMLOrJSONDecoder(manifest, 4096)
	for clusterRole.Name == "" {
		err = decoder.Decode(clusterRole)
		g.Expect(err).NotTo(HaveOccurred())
	}
	g.Expect(clusterRole.Name).To(Equal("securecodebox-manager-role"))
	clusterRole.Name = "operator-" + name
	if !canUpdateRoles {
		removeRoleUpdate(t, clusterRole)
	}
	err = admin.Create(ctx, clusterRole)
	g.Expect(err).NotTo(HaveOccurred())

	userName := "operator-" + name
	user, err := environment.AddUser(envtest.User{Name: userName}, nil)
	g.Expect(err).NotTo(HaveOccurred())
	binding := &rbacv1.ClusterRoleBinding{
		ObjectMeta: metav1.ObjectMeta{Name: userName},
		Subjects:   []rbacv1.Subject{{Kind: rbacv1.UserKind, Name: userName, APIGroup: "rbac.authorization.k8s.io"}},
		RoleRef:    rbacv1.RoleRef{Kind: "ClusterRole", Name: clusterRole.Name, APIGroup: "rbac.authorization.k8s.io"},
	}
	err = admin.Create(ctx, binding)
	g.Expect(err).NotTo(HaveOccurred())

	// The RBAC authorizer reads bindings from its own cache.
	g.Eventually(ctx, func(g Gomega) {
		review := &authorizationv1.SubjectAccessReview{Spec: authorizationv1.SubjectAccessReviewSpec{
			User:               userName,
			ResourceAttributes: &authorizationv1.ResourceAttributes{Namespace: namespace, Verb: "create", Group: "batch", Resource: "jobs"},
		}}
		createErr := admin.Create(ctx, review)
		g.Expect(createErr).NotTo(HaveOccurred())
		g.Expect(review.Status.Allowed).To(BeTrue())
	}).Should(Succeed())

	config := user.Config()
	return config
}

func removeRoleUpdate(t *testing.T, clusterRole *rbacv1.ClusterRole) {
	t.Helper()
	for i, rule := range clusterRole.Rules {
		if len(rule.APIGroups) != 1 || rule.APIGroups[0] != "rbac.authorization.k8s.io" || len(rule.Resources) != 1 || rule.Resources[0] != "roles" {
			continue
		}
		verbs := []string{}
		for _, verb := range rule.Verbs {
			if verb != "update" {
				verbs = append(verbs, verb)
			}
		}
		if len(verbs) == len(rule.Verbs) {
			t.Fatalf("the operator ClusterRole does not grant update on roles: %v", rule.Verbs)
		}
		clusterRole.Rules[i].Verbs = verbs
		return
	}
	t.Fatalf("the operator ClusterRole has no rule for roles")
}

// startReconciler runs a manager as the given identity, as the operator does,
// so reads go through its informer cache.
func startReconciler(t *testing.T, ctx context.Context, config *rest.Config, scheme *runtime.Scheme) *ScanReconciler {
	t.Helper()
	g := NewWithT(t)
	manager, err := ctrl.NewManager(config, ctrl.Options{
		Scheme:  scheme,
		Metrics: metricsserver.Options{BindAddress: "0"},
	})
	g.Expect(err).NotTo(HaveOccurred())
	err = manager.GetFieldIndexer().IndexField(ctx, &batchv1.Job{}, ownerKey, func(object client.Object) []string {
		owner := metav1.GetControllerOf(object)
		if owner == nil {
			return nil
		}
		return []string{owner.Name}
	})
	g.Expect(err).NotTo(HaveOccurred())

	managerContext, stopManager := context.WithCancel(context.Background())
	managerResult := make(chan error, 1)
	go func() {
		managerResult <- manager.Start(managerContext)
	}()
	t.Cleanup(func() {
		stopManager()
		managerErr := <-managerResult
		if managerErr != nil {
			t.Errorf("running manager: %v", managerErr)
		}
	})
	for _, object := range []client.Object{
		&executionv1.Scan{}, &executionv1.ScanType{}, &executionv1.ParseDefinition{},
		&corev1.ServiceAccount{}, &rbacv1.Role{}, &rbacv1.RoleBinding{},
	} {
		_, err = manager.GetCache().GetInformer(ctx, object)
		g.Expect(err).NotTo(HaveOccurred())
	}
	synced := manager.GetCache().WaitForCacheSync(ctx)
	g.Expect(synced).To(BeTrue())

	reconciler := &ScanReconciler{
		Client:      manager.GetClient(),
		Log:         logr.Discard(),
		Scheme:      scheme,
		MinioClient: *newPresigningClient(t),
	}
	return reconciler
}

// newPresigningClient only signs URLs locally; the tests never reach S3.
func newPresigningClient(t *testing.T) *minio.Client {
	t.Helper()
	s3Client, err := minio.New("s3.example.com", &minio.Options{
		Creds:  credentials.NewStaticV4("access-key", "secret-key", ""),
		Region: "us-east-1",
		Secure: true,
	})
	if err != nil {
		t.Fatalf("creating S3 client: %v", err)
	}
	return s3Client
}

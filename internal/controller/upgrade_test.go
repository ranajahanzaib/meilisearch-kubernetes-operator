package controller

import (
	"context"
	"testing"

	search "github.com/ranajahanzaib/meilisearch-kubernetes-operator/api/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestUpgradeBlocksUnverifiedPath(t *testing.T) {
	s := runtime.NewScheme()
	if err := search.AddToScheme(s); err != nil {
		t.Fatal(err)
	}
	c := &search.SearchCluster{ObjectMeta: metav1.ObjectMeta{Name: "search", Namespace: "demo", UID: "cluster"}, Status: search.ClusterStatus{CurrentVersion: "v1.60.2"}}
	u := &search.SearchUpgrade{ObjectMeta: metav1.ObjectMeta{Name: "upgrade", Namespace: "demo", UID: "operation"}, Spec: search.UpgradeSpec{ClusterName: "search", TargetVersion: "v1.60.3"}}
	k := fake.NewClientBuilder().WithScheme(s).WithStatusSubresource(u).WithObjects(c, u).Build()
	r := UpgradeReconciler{Client: k}
	req := ctrl.Request{NamespacedName: types.NamespacedName{Name: "upgrade", Namespace: "demo"}}
	if _, err := r.Reconcile(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	actual := &search.SearchUpgrade{}
	if err := k.Get(context.Background(), req.NamespacedName, actual); err != nil {
		t.Fatal(err)
	}
	if actual.Status.Phase != "Blocked" || actual.Status.Fingerprint == "" || actual.Status.Checks["MigrationPath"] == "" {
		t.Fatalf("unexpected status: %+v", actual.Status)
	}
}

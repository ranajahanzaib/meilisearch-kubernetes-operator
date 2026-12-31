package controller

import (
	"context"
	"testing"

	search "github.com/ranajahanzaib/meilisearch-kubernetes-operator/api/v1alpha1"
	app "k8s.io/api/apps/v1"
	core "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestClusterReconcileRetainsVolumeAndBlocksVersionChange(t *testing.T) {
	s := runtime.NewScheme()
	_ = search.AddToScheme(s)
	_ = core.AddToScheme(s)
	_ = app.AddToScheme(s)
	c := &search.SearchCluster{ObjectMeta: metav1.ObjectMeta{Name: "test", Namespace: "demo", UID: types.UID("cluster-uid")}, Spec: search.ClusterSpec{Version: "v1.60.2", Replicas: 1, Storage: search.StorageSpec{Size: resource.MustParse("2Gi")}, MasterKeySecretRef: core.SecretKeySelector{LocalObjectReference: core.LocalObjectReference{Name: "master"}, Key: "key"}}}
	secret := &core.Secret{ObjectMeta: metav1.ObjectMeta{Name: "master", Namespace: "demo"}, Data: map[string][]byte{"key": []byte("0123456789abcdef0123456789abcdef")}}
	k := fake.NewClientBuilder().WithScheme(s).WithStatusSubresource(c).WithObjects(c, secret).Build()
	r := ClusterReconciler{Client: k, Scheme: s}
	req := ctrl.Request{NamespacedName: types.NamespacedName{Name: "test", Namespace: "demo"}}
	for i := 0; i < 2; i++ {
		if _, e := r.Reconcile(context.Background(), req); e != nil {
			t.Fatal(e)
		}
	}
	pvc := &core.PersistentVolumeClaim{}
	if e := k.Get(context.Background(), types.NamespacedName{Name: "test-data", Namespace: "demo"}, pvc); e != nil {
		t.Fatal(e)
	}
	if len(pvc.OwnerReferences) != 0 {
		t.Fatal("PVC must survive cluster deletion")
	}
	current := &search.SearchCluster{}
	if e := k.Get(context.Background(), req.NamespacedName, current); e != nil {
		t.Fatal(e)
	}
	current.Spec.Version = "v1.60.3"
	if e := k.Update(context.Background(), current); e != nil {
		t.Fatal(e)
	}
	if _, e := r.Reconcile(context.Background(), req); e != nil {
		t.Fatal(e)
	}
	if e := k.Get(context.Background(), req.NamespacedName, current); e != nil {
		t.Fatal(e)
	}
	if len(current.Status.Conditions) == 0 || current.Status.Conditions[0].Reason != "ReconciliationBlocked" {
		t.Fatal("version replacement must be blocked")
	}
	dep := &app.Deployment{}
	if e := k.Get(context.Background(), req.NamespacedName, dep); e != nil {
		t.Fatal(e)
	}
	if dep.Spec.Template.Spec.Containers[0].Image != workloadImage("v1.60.2") {
		t.Fatal("image changed")
	}
}
func TestEqualJSON(t *testing.T) {
	if !equalJSON([]byte(`{"a":1,"b":2}`), []byte(`{"b":2,"a":1}`)) {
		t.Fatal("object ordering")
	}
	if equalJSON([]byte(`["a","b"]`), []byte(`["b","a"]`)) {
		t.Fatal("ordered settings")
	}
}

//go:build integration

package integration

import (
	"context"
	"path/filepath"
	"testing"

	search "github.com/ranajahanzaib/meilisearch-kubernetes-operator/api/v1alpha1"
	"github.com/ranajahanzaib/meilisearch-kubernetes-operator/internal/controller"
	app "k8s.io/api/apps/v1"
	core "k8s.io/api/core/v1"
	apiext "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"
)

func TestAPIServerReconciliation(t *testing.T) {
	env := &envtest.Environment{CRDDirectoryPaths: []string{filepath.Join("..", "..", "config", "crd", "bases")}, ErrorIfCRDPathMissing: true}
	cfg, e := env.Start()
	if e != nil {
		t.Fatal(e)
	}
	defer func() {
		if e := env.Stop(); e != nil {
			t.Error(e)
		}
	}()
	s := runtime.NewScheme()
	_ = core.AddToScheme(s)
	_ = app.AddToScheme(s)
	_ = search.AddToScheme(s)
	k, e := client.New(cfg, client.Options{Scheme: s})
	if e != nil {
		t.Fatal(e)
	}
	ctx := context.Background()
	secret := &core.Secret{ObjectMeta: metav1.ObjectMeta{Name: "master", Namespace: "default"}, Data: map[string][]byte{"key": []byte("0123456789abcdef0123456789abcdef")}}
	if e = k.Create(ctx, secret); e != nil {
		t.Fatal(e)
	}
	c := &search.SearchCluster{ObjectMeta: metav1.ObjectMeta{Name: "test", Namespace: "default"}, Spec: search.ClusterSpec{Version: "v1.60.2", Replicas: 1, Storage: search.StorageSpec{Size: resource.MustParse("2Gi")}, MasterKeySecretRef: core.SecretKeySelector{LocalObjectReference: core.LocalObjectReference{Name: "master"}, Key: "key"}, Indexes: []search.IndexSpec{{UID: "products", Settings: map[string]apiext.JSON{"searchableAttributes": {Raw: []byte(`["name"]`)}}}}}}
	if e = k.Create(ctx, c); e != nil {
		t.Fatal(e)
	}
	bad := c.DeepCopy()
	bad.ResourceVersion = ""
	bad.Name = "invalid"
	bad.UID = ""
	bad.Spec.Replicas = 2
	if e = k.Create(ctx, bad); e == nil {
		t.Fatal("multiple replicas accepted")
	}
	r := controller.ClusterReconciler{Client: k, Scheme: s}
	req := ctrl.Request{NamespacedName: types.NamespacedName{Name: "test", Namespace: "default"}}
	for i := 0; i < 2; i++ {
		if _, e = r.Reconcile(ctx, req); e != nil {
			t.Fatal(e)
		}
	}
	pvc := &core.PersistentVolumeClaim{}
	if e = k.Get(ctx, types.NamespacedName{Name: "test-data", Namespace: "default"}, pvc); e != nil {
		t.Fatal(e)
	}
	if len(pvc.OwnerReferences) != 0 {
		t.Fatal("PVC must be retained")
	}
	if e = k.Get(ctx, req.NamespacedName, &app.Deployment{}); e != nil {
		t.Fatal(e)
	}
}

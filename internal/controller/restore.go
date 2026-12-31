package controller

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"reflect"
	"time"

	search "github.com/ranajahanzaib/meilisearch-kubernetes-operator/api/v1alpha1"
	"github.com/ranajahanzaib/meilisearch-kubernetes-operator/internal/meilisearch"
	core "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

type RestoreReconciler struct{ client.Client }

func (r *RestoreReconciler) SetupWithManager(m ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(m).For(&search.SearchRestore{}).Complete(r)
}
func (r *RestoreReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	x := &search.SearchRestore{}
	if e := r.Get(ctx, req.NamespacedName, x); e != nil {
		return ctrl.Result{}, client.IgnoreNotFound(e)
	}
	save := func(phase, msg string) (ctrl.Result, error) {
		if x.Status.Phase == phase && x.Status.Message == msg {
			return ctrl.Result{RequeueAfter: 30 * time.Second}, nil
		}
		x.Status.Phase = phase
		x.Status.Message = msg
		return ctrl.Result{RequeueAfter: 30 * time.Second}, r.Status().Update(ctx, x)
	}
	data, _ := json.Marshal(x.Spec)
	fingerprint := fmt.Sprintf("%x", sha256.Sum256(data))
	if x.Status.SpecFingerprint == "" {
		x.Status.SpecFingerprint = fingerprint
		return ctrl.Result{RequeueAfter: time.Millisecond}, r.Status().Update(ctx, x)
	}
	if x.Status.SpecFingerprint != fingerprint {
		return save("Blocked", "Restore specification changed; create a new restore")
	}
	if x.Status.Phase == "Blocked" {
		return ctrl.Result{}, nil
	}
	b := &search.SearchBackup{}
	if e := r.Get(ctx, types.NamespacedName{Namespace: x.Namespace, Name: x.Spec.BackupName}, b); e != nil {
		return ctrl.Result{}, e
	}
	if x.Status.BackupUID != "" && x.Status.BackupUID != string(b.UID) {
		return save("Blocked", "Backup was replaced")
	}
	if b.Status.Phase != "Verified" {
		return save("Blocked", "Backup is not integrity verified")
	}
	if x.Spec.TargetSpec.Version != b.Status.Version || x.Spec.TargetSpec.Storage.Size.Sign() <= 0 || x.Spec.TargetName == "" {
		return save("Blocked", "Restore requires the source version and positive target storage")
	}
	if x.Spec.TargetSpec.MasterKeySecretRef.Name == "" {
		return save("Blocked", "Target master key reference is required")
	}
	if b.Status.EvidenceCapturedAt == nil {
		return save("Blocked", "Backup lacks index validation evidence")
	}
	if x.Status.BackupUID == "" {
		x.Status.BackupUID = string(b.UID)
		return ctrl.Result{RequeueAfter: time.Millisecond}, r.Status().Update(ctx, x)
	}
	target := &search.SearchCluster{}
	e := r.Get(ctx, types.NamespacedName{Namespace: x.Namespace, Name: x.Spec.TargetName}, target)
	if apierrors.IsNotFound(e) {
		if x.Status.TargetUID != "" {
			return save("Blocked", "Target cluster was deleted")
		}
		target = &search.SearchCluster{ObjectMeta: metav1.ObjectMeta{Name: x.Spec.TargetName, Namespace: x.Namespace, Annotations: map[string]string{"search.meiliops.io/restore": x.Name, "search.meiliops.io/restore-uid": string(x.UID)}}, Spec: x.Spec.TargetSpec}
		if e = r.Create(ctx, target); e != nil {
			return ctrl.Result{}, e
		}
	} else if e != nil {
		return ctrl.Result{}, e
	} else if target.Annotations["search.meiliops.io/restore-uid"] != string(x.UID) {
		return save("Blocked", "Target already exists and is not owned by this restore")
	}
	if x.Status.TargetUID != "" && x.Status.TargetUID != string(target.UID) {
		return save("Blocked", "Target cluster was replaced")
	}
	x.Status.TargetUID = string(target.UID)
	for _, cond := range target.Status.Conditions {
		if cond.Type == "Ready" && cond.Status == metav1.ConditionTrue {
			secret := &core.Secret{}
			ref := target.Spec.MasterKeySecretRef
			if err := r.Get(ctx, types.NamespacedName{Namespace: x.Namespace, Name: ref.Name}, secret); err != nil {
				return ctrl.Result{}, err
			}
			if len(secret.Data[ref.Key]) < 16 {
				return save("ValidationFailed", "Target master key unavailable")
			}
			evidence, err := meilisearch.New(target.Status.Endpoint, string(secret.Data[ref.Key])).IndexEvidence(ctx)
			if err != nil {
				return ctrl.Result{RequeueAfter: 30 * time.Second}, err
			}
			if len(evidence) != len(b.Status.Indexes) {
				return save("ValidationFailed", "Index count differs from post-dump observation")
			}
			for uid, actual := range evidence {
				expected, ok := b.Status.Indexes[uid]
				if !ok || !reflect.DeepEqual(actual, expected) {
					return save("ValidationFailed", "Document counts or settings differ from post-dump observation")
				}
			}
			return save("Validated", "Index counts and settings match post-dump observations; verify queries before cutover")
		}
	}
	return save("Importing", "Waiting for isolated target")
}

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
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// No migration path is enabled without a verified kind migration and recovery drill.
// Preflight is read-only and never changes a live workload.
type UpgradeReconciler struct{ client.Client }

func (r *UpgradeReconciler) SetupWithManager(m ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(m).For(&search.SearchUpgrade{}).Complete(r)
}
func (r *UpgradeReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	u := &search.SearchUpgrade{}
	if err := r.Get(ctx, req.NamespacedName, u); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	c := &search.SearchCluster{}
	if err := r.Get(ctx, types.NamespacedName{Namespace: u.Namespace, Name: u.Spec.ClusterName}, c); err != nil {
		return ctrl.Result{}, err
	}
	data, err := json.Marshal(struct {
		ClusterUID     types.UID
		Source, Target string
		Spec           search.ClusterSpec
		Operation      types.UID
	}{c.UID, c.Status.CurrentVersion, u.Spec.TargetVersion, c.Spec, u.UID})
	if err != nil {
		return ctrl.Result{}, err
	}
	fingerprint := fmt.Sprintf("%x", sha256.Sum256(data))
	checks := map[string]string{"MigrationPath": "Blocked: no verified migration path", "Maintenance": "Write quiescence has not been established", "Approval": "Unavailable until migration and maintenance are verified"}
	ready := false
	for _, condition := range c.Status.Conditions {
		if condition.Type == "Ready" && condition.Status == metav1.ConditionTrue {
			ready = true
		}
	}
	if ready {
		checks["SourceHealth"] = "Ready"
	} else {
		checks["SourceHealth"] = "Blocked: source is not ready"
	}
	if c.Spec.BackupDestination != nil && c.Spec.BackupDestination.Bucket != "" && c.Spec.BackupDestination.CredentialsSecret != "" {
		checks["Backup"] = "Configured; connectivity not verified"
	} else {
		checks["Backup"] = "Blocked: backup destination missing"
	}
	checks["PendingTasks"] = "Unknown"
	ref := c.Spec.MasterKeySecretRef
	secret := &core.Secret{}
	if err = r.Get(ctx, types.NamespacedName{Namespace: c.Namespace, Name: ref.Name}, secret); err == nil && len(secret.Data[ref.Key]) >= 16 {
		checks["Credentials"] = "Available"
		if ready {
			pending, e := meilisearch.New(c.Status.Endpoint, string(secret.Data[ref.Key])).HasPendingTasks(ctx)
			if e == nil {
				if pending {
					checks["PendingTasks"] = "Blocked: tasks are pending"
				} else {
					checks["PendingTasks"] = "Drained at observation"
				}
			}
		}
	} else {
		checks["Credentials"] = "Blocked: master key unavailable"
	}
	backups := &search.SearchBackupList{}
	if err = r.List(ctx, backups, client.InNamespace(c.Namespace)); err != nil {
		return ctrl.Result{}, err
	}
	restores := &search.SearchRestoreList{}
	if err = r.List(ctx, restores, client.InNamespace(c.Namespace)); err != nil {
		return ctrl.Result{}, err
	}
	checks["Conflicts"] = "None observed"
	for _, b := range backups.Items {
		if b.Spec.ClusterName == c.Name && b.Status.Phase != "Verified" && b.Status.Phase != "Failed" {
			checks["Conflicts"] = "Blocked: backup active"
		}
	}
	for _, x := range restores.Items {
		if x.Spec.TargetName == c.Name && x.Status.Phase != "Validated" && x.Status.Phase != "Blocked" {
			checks["Conflicts"] = "Blocked: restore active"
		}
	}
	msg := "Migration path has not been verified; upgrade blocked"
	if c.Status.CurrentVersion == u.Spec.TargetVersion {
		msg = "Source and target versions are identical"
	}
	next := search.UpgradeStatus{Phase: "Blocked", SourceVersion: c.Status.CurrentVersion, Fingerprint: fingerprint, Message: msg, Checks: checks}
	if !reflect.DeepEqual(u.Status, next) {
		u.Status = next
		if err = r.Status().Update(ctx, u); err != nil {
			return ctrl.Result{}, err
		}
	}
	return ctrl.Result{RequeueAfter: time.Minute}, nil
}

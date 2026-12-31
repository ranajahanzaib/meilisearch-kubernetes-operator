package controller

import (
	"context"
	"crypto/sha256"
	"fmt"
	"time"

	search "github.com/ranajahanzaib/meilisearch-kubernetes-operator/api/v1alpha1"
	"github.com/robfig/cron/v3"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// scheduleBackup skips missed minutes and uses a deterministic name to survive restarts.
func (r *ClusterReconciler) scheduleBackup(ctx context.Context, c *search.SearchCluster, now time.Time) error {
	if c.Spec.BackupDestination == nil {
		return fmt.Errorf("backup destination required")
	}
	parser := cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)
	schedule, e := parser.Parse(c.Spec.BackupSchedule)
	if e != nil {
		return fmt.Errorf("invalid UTC cron schedule")
	}
	minute := now.UTC().Truncate(time.Minute)
	if !schedule.Next(minute.Add(-time.Second)).Equal(minute) {
		return nil
	}
	list := &search.SearchBackupList{}
	if e = r.List(ctx, list, client.InNamespace(c.Namespace)); e != nil {
		return e
	}
	for _, b := range list.Items {
		if b.Spec.ClusterName == c.Name && b.Status.Phase != "Verified" && b.Status.Phase != "Failed" {
			return nil
		}
	}
	sum := sha256.Sum256([]byte(string(c.UID) + minute.Format(time.RFC3339)))
	b := &search.SearchBackup{ObjectMeta: metav1.ObjectMeta{Name: fmt.Sprintf("scheduled-%x", sum[:12]), Namespace: c.Namespace, Labels: map[string]string{"search.meiliops.io/cluster-uid": string(c.UID)}}, Spec: search.BackupSpec{ClusterName: c.Name}}
	e = r.Create(ctx, b)
	if apierrors.IsAlreadyExists(e) {
		return nil
	}
	return e
}

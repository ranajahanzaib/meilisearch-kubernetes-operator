package controller

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"time"

	search "github.com/ranajahanzaib/meilisearch-kubernetes-operator/api/v1alpha1"
	"github.com/ranajahanzaib/meilisearch-kubernetes-operator/internal/backup"
	"github.com/ranajahanzaib/meilisearch-kubernetes-operator/internal/meilisearch"
	opmetrics "github.com/ranajahanzaib/meilisearch-kubernetes-operator/internal/metrics"
	batch "k8s.io/api/batch/v1"
	core "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
)

type BackupReconciler struct {
	client.Client
	Scheme     *runtime.Scheme
	AgentImage string
}

var dumpIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

func (r *BackupReconciler) SetupWithManager(m ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(m).For(&search.SearchBackup{}).Owns(&batch.Job{}).Complete(r)
}
func (r *BackupReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	b := &search.SearchBackup{}
	if e := r.Get(ctx, req.NamespacedName, b); e != nil {
		return ctrl.Result{}, client.IgnoreNotFound(e)
	}
	if b.Status.Phase == "Verified" || b.Status.Phase == "Failed" {
		return ctrl.Result{}, nil
	}
	save := func(phase, msg string) (ctrl.Result, error) {
		previous := b.Status.Phase
		b.Status.Phase = phase
		b.Status.Message = msg
		if err := r.Status().Update(ctx, b); err != nil {
			return ctrl.Result{}, err
		}
		if previous != phase && (phase == "Verified" || phase == "Failed") {
			opmetrics.Operations.WithLabelValues("backup", phase).Inc()
		}
		return ctrl.Result{RequeueAfter: 15 * time.Second}, nil
	}
	c := &search.SearchCluster{}
	if e := r.Get(ctx, types.NamespacedName{Namespace: b.Namespace, Name: b.Spec.ClusterName}, c); e != nil {
		return ctrl.Result{}, e
	}
	if b.Status.ClusterUID != "" && b.Status.ClusterUID != string(c.UID) {
		return save("Failed", "Source cluster was replaced")
	}
	if c.Spec.BackupDestination == nil || r.AgentImage == "" {
		return save("Failed", "Backup destination or agent image not configured")
	}
	secret := &core.Secret{}
	ref := c.Spec.MasterKeySecretRef
	if e := r.Get(ctx, types.NamespacedName{Namespace: c.Namespace, Name: ref.Name}, secret); e != nil {
		return ctrl.Result{}, e
	}
	if len(secret.Data[ref.Key]) < 16 {
		return save("Failed", "Master key unavailable")
	}
	api := meilisearch.New(fmt.Sprintf("http://%s.%s.svc:7700", c.Name, c.Namespace), string(secret.Data[ref.Key]))
	if b.Status.TaskID == nil {
		ready := false
		for _, cond := range c.Status.Conditions {
			if cond.Type == "Ready" && cond.Status == metav1.ConditionTrue {
				ready = true
			}
		}
		if !ready {
			return ctrl.Result{RequeueAfter: 30 * time.Second}, nil
		}
		// Persist intent before requesting the external operation. A crash in the request
		// window requires intervention rather than issuing a duplicate dump.
		if b.Status.Phase == "Requesting" {
			return save("Failed", "Dump request outcome unknown; inspect Meilisearch tasks before retrying")
		}
		b.Status.ClusterUID = string(c.UID)
		b.Status.Version = c.Status.CurrentVersion
		b.Status.Bucket = c.Spec.BackupDestination.Bucket
		b.Status.CredentialsSecret = c.Spec.BackupDestination.CredentialsSecret
		b.Status.Phase = "Requesting"
		if e := r.Status().Update(ctx, b); e != nil {
			return ctrl.Result{}, e
		}
		task, e := api.Dump(ctx)
		if e != nil {
			return save("Failed", "Dump request outcome unknown; inspect tasks")
		}
		b.Status.TaskID = &task.UID
		return save("DumpPending", "Waiting for dump task")
	}
	if b.Status.DumpUID == "" {
		task, e := api.Task(ctx, *b.Status.TaskID)
		if e != nil {
			return ctrl.Result{}, e
		}
		if task.Status == "enqueued" || task.Status == "processing" {
			return ctrl.Result{RequeueAfter: 15 * time.Second}, nil
		}
		if task.Status != "succeeded" || !dumpIDPattern.MatchString(task.Details.DumpUID) {
			return save("Failed", "Dump task failed or returned an invalid identifier")
		}
		evidence, err := api.IndexEvidence(ctx)
		if err != nil {
			return ctrl.Result{RequeueAfter: 15 * time.Second}, err
		}
		captured := metav1.Now()
		b.Status.Indexes = evidence
		b.Status.EvidenceCapturedAt = &captured
		b.Status.DumpUID = task.Details.DumpUID
		prefix := c.Spec.BackupDestination.Prefix
		if prefix != "" {
			prefix += "/"
		}
		b.Status.ObjectKey = prefix + string(c.UID) + "/" + string(b.UID) + ".dump"
		return save("Uploading", "Dump completed")
	}
	job := &batch.Job{}
	key := types.NamespacedName{Namespace: b.Namespace, Name: "backup-" + string(b.UID)}
	e := r.Get(ctx, key, job)
	if apierrors.IsNotFound(e) {
		dest := c.Spec.BackupDestination
		if dest.Bucket != b.Status.Bucket || dest.CredentialsSecret != b.Status.CredentialsSecret {
			return save("Failed", "Backup destination changed during operation")
		}
		var captured *time.Time
		if b.Status.EvidenceCapturedAt != nil {
			captured = &b.Status.EvidenceCapturedAt.Time
		}
		manifest, _ := json.Marshal(backup.Manifest{Indexes: b.Status.Indexes, EvidenceCapturedAt: captured, BackupID: string(b.UID), ClusterUID: string(c.UID), ClusterName: c.Name, Namespace: c.Namespace, Version: b.Status.Version, TaskID: *b.Status.TaskID, Created: b.CreationTimestamp.Time})
		no := false
		uid := int64(1000)
		deadline := int64(3600)
		retries := int32(0)
		job = &batch.Job{ObjectMeta: metav1.ObjectMeta{Name: key.Name, Namespace: key.Namespace}, Spec: batch.JobSpec{BackoffLimit: &retries, ActiveDeadlineSeconds: &deadline, Template: core.PodTemplateSpec{Spec: core.PodSpec{
			RestartPolicy: core.RestartPolicyNever, AutomountServiceAccountToken: &no,
			SecurityContext: &core.PodSecurityContext{RunAsUser: &uid, RunAsNonRoot: boolPtr(true), SeccompProfile: &core.SeccompProfile{Type: core.SeccompProfileTypeRuntimeDefault}},
			Affinity:        &core.Affinity{PodAffinity: &core.PodAffinity{RequiredDuringSchedulingIgnoredDuringExecution: []core.PodAffinityTerm{{LabelSelector: &metav1.LabelSelector{MatchLabels: map[string]string{"app.kubernetes.io/name": "meilisearch", "app.kubernetes.io/instance": c.Name}}, TopologyKey: "kubernetes.io/hostname"}}}},
			Containers:      []core.Container{{Name: "backup", Image: r.AgentImage, Command: []string{"/backup-agent"}, Args: []string{"-file", "/data/dumps/" + b.Status.DumpUID + ".dump", "-bucket", dest.Bucket, "-key", b.Status.ObjectKey}, Env: []core.EnvVar{{Name: "BACKUP_MANIFEST", Value: string(manifest)}}, EnvFrom: []core.EnvFromSource{{SecretRef: &core.SecretEnvSource{LocalObjectReference: core.LocalObjectReference{Name: dest.CredentialsSecret}}}}, VolumeMounts: []core.VolumeMount{{Name: "data", MountPath: "/data", ReadOnly: true}}, SecurityContext: &core.SecurityContext{AllowPrivilegeEscalation: &no, Capabilities: &core.Capabilities{Drop: []core.Capability{"ALL"}}}}},
			Volumes:         []core.Volume{{Name: "data", VolumeSource: core.VolumeSource{PersistentVolumeClaim: &core.PersistentVolumeClaimVolumeSource{ClaimName: c.Name + "-data", ReadOnly: true}}}},
		}}}}
		if e = controllerutil.SetControllerReference(b, job, r.Scheme); e != nil {
			return ctrl.Result{}, e
		}
		if e = r.Create(ctx, job); e != nil {
			return ctrl.Result{}, e
		}
		return ctrl.Result{RequeueAfter: 15 * time.Second}, nil
	}
	if e != nil {
		return ctrl.Result{}, e
	}
	if !metav1.IsControlledBy(job, b) {
		return save("Failed", "Backup job ownership conflict")
	}
	if job.Status.Succeeded > 0 {
		return save("Verified", "Object downloaded and SHA-256 verified; restore not tested")
	}
	if job.Status.Failed > 0 {
		return save("Failed", "Backup upload job failed; inspect job logs")
	}
	return ctrl.Result{RequeueAfter: 15 * time.Second}, nil
}
func boolPtr(v bool) *bool { return &v }

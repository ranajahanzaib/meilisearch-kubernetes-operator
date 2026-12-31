package controller

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"time"

	search "github.com/ranajahanzaib/meilisearch-kubernetes-operator/api/v1alpha1"
	"github.com/ranajahanzaib/meilisearch-kubernetes-operator/internal/meilisearch"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/intstr"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
)

type ClusterReconciler struct {
	client.Client
	Scheme     *runtime.Scheme
	AgentImage string
}

func (r *ClusterReconciler) SetupWithManager(m ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(m).For(&search.SearchCluster{}).Owns(&appsv1.Deployment{}).Owns(&corev1.Service{}).Complete(r)
}
func (r *ClusterReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	c := &search.SearchCluster{}
	if err := r.Get(ctx, req.NamespacedName, c); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	if !c.DeletionTimestamp.IsZero() {
		return ctrl.Result{}, nil
	}
	originalStatus := c.DeepCopy().Status
	condition := func(ok bool, reason, msg string) error {
		st := metav1.ConditionFalse
		if ok {
			st = metav1.ConditionTrue
		}
		c.Status.ObservedGeneration = c.Generation
		c.Status.DesiredVersion = c.Spec.Version
		meta.SetStatusCondition(&c.Status.Conditions, metav1.Condition{Type: "Ready", Status: st, Reason: reason, Message: msg, ObservedGeneration: c.Generation})
		if reflect.DeepEqual(originalStatus, c.Status) {
			return nil
		}
		return r.Status().Update(ctx, c)
	}
	secret := &corev1.Secret{}
	ref := c.Spec.MasterKeySecretRef
	if err := r.Get(ctx, types.NamespacedName{Namespace: c.Namespace, Name: ref.Name}, secret); err != nil {
		if errors.IsNotFound(err) {
			if !c.Spec.GenerateMasterKey || ref.Name == "" || ref.Key == "" {
				return ctrl.Result{RequeueAfter: 30 * time.Second}, condition(false, "MissingSecret", "Master key Secret is unavailable")
			}
			random := make([]byte, 32)
			if _, err := rand.Read(random); err != nil {
				return ctrl.Result{}, err
			}
			// Retain the generated key with the PVC for recovery after cluster deletion.
			generated := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: ref.Name, Namespace: c.Namespace, Annotations: map[string]string{"search.meiliops.io/generated-for": string(c.UID)}}, Data: map[string][]byte{ref.Key: []byte(base64.RawURLEncoding.EncodeToString(random))}}
			if err := r.Create(ctx, generated); err != nil {
				return ctrl.Result{}, err
			}
			return ctrl.Result{RequeueAfter: time.Millisecond}, nil
		}
		return ctrl.Result{}, err
	}
	if len(secret.Data[ref.Key]) < 16 {
		return ctrl.Result{RequeueAfter: 30 * time.Second}, condition(false, "InvalidSecret", "Master key must contain at least 16 bytes")
	}
	secretRevision := string(secret.UID) + ":" + secret.ResourceVersion + ":" + ref.Key
	labels := map[string]string{"app.kubernetes.io/name": "meilisearch", "app.kubernetes.io/instance": c.Name}
	// PVC deliberately has no owner reference so deletion retains data.
	pvc := &corev1.PersistentVolumeClaim{}
	key := types.NamespacedName{Namespace: c.Namespace, Name: c.Name + "-data"}
	err := r.Get(ctx, key, pvc)
	if errors.IsNotFound(err) {
		pvc = &corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{Name: key.Name, Namespace: key.Namespace, Labels: labels, Annotations: map[string]string{"search.meiliops.io/cluster-uid": string(c.UID)}}, Spec: corev1.PersistentVolumeClaimSpec{AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce}, StorageClassName: c.Spec.Storage.StorageClassName, Resources: corev1.VolumeResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceStorage: c.Spec.Storage.Size}}}}
		if err = r.Create(ctx, pvc); err != nil {
			return ctrl.Result{}, err
		}
	} else if err != nil {
		return ctrl.Result{}, err
	} else if pvc.Annotations["search.meiliops.io/cluster-uid"] != string(c.UID) {
		return ctrl.Result{RequeueAfter: time.Minute}, condition(false, "StorageConflict", "Retained or unowned PVC requires explicit administrator recovery")
	} else if pvc.Spec.Resources.Requests.Storage().Cmp(c.Spec.Storage.Size) < 0 {
		pvc.Spec.Resources.Requests[corev1.ResourceStorage] = c.Spec.Storage.Size
		if err := r.Update(ctx, pvc); err != nil {
			return ctrl.Result{}, err
		}
	} else if pvc.Spec.Resources.Requests.Storage().Cmp(c.Spec.Storage.Size) > 0 {
		return ctrl.Result{RequeueAfter: time.Minute}, condition(false, "ShrinkBlocked", "PVC shrinking is prohibited")
	}
	svc := &corev1.Service{ObjectMeta: metav1.ObjectMeta{Name: c.Name, Namespace: c.Namespace}}
	_, err = controllerutil.CreateOrUpdate(ctx, r.Client, svc, func() error {
		if svc.ResourceVersion != "" && !metav1.IsControlledBy(svc, c) {
			return fmt.Errorf("service ownership conflict")
		}
		if err := controllerutil.SetControllerReference(c, svc, r.Scheme); err != nil {
			return err
		}
		svc.Labels = labels
		svc.Spec.Selector = labels
		svc.Spec.Ports = []corev1.ServicePort{{Name: "http", Port: 7700, Protocol: corev1.ProtocolTCP, TargetPort: intstr.FromInt(7700)}}
		return nil
	})
	if err != nil {
		return ctrl.Result{}, err
	}
	dep := &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Name: c.Name, Namespace: c.Namespace}}
	_, err = controllerutil.CreateOrUpdate(ctx, r.Client, dep, func() error {
		if dep.ResourceVersion != "" {
			if !metav1.IsControlledBy(dep, c) {
				return fmt.Errorf("deployment ownership conflict")
			}
			if dep.Spec.Template.Annotations["search.meiliops.io/secret-revision"] != secretRevision {
				return fmt.Errorf("master credential change blocked: coordinated rotation required")
			}
			if dep.Spec.Template.Spec.Containers[0].Image != workloadImage(c.Spec.Version) {
				return fmt.Errorf("version change blocked: guarded migration required")
			}
		}
		if err := controllerutil.SetControllerReference(c, dep, r.Scheme); err != nil {
			return err
		}
		one := int32(1)
		no := false
		yes := true
		user := int64(1000)
		probe := func(f int32) *corev1.Probe {
			return &corev1.Probe{ProbeHandler: corev1.ProbeHandler{HTTPGet: &corev1.HTTPGetAction{Path: "/health", Port: intstr.FromInt(7700)}}, PeriodSeconds: 10, FailureThreshold: f}
		}
		dep.Labels = labels
		dep.Spec.Replicas = &one
		dep.Spec.Strategy = appsv1.DeploymentStrategy{Type: appsv1.RecreateDeploymentStrategyType}
		dep.Spec.Selector = &metav1.LabelSelector{MatchLabels: labels}
		previousTemplate := dep.Spec.Template.DeepCopy()
		dep.Spec.Template = corev1.PodTemplateSpec{ObjectMeta: metav1.ObjectMeta{Labels: labels, Annotations: map[string]string{"search.meiliops.io/secret-revision": secretRevision}}, Spec: corev1.PodSpec{AutomountServiceAccountToken: &no, SecurityContext: &corev1.PodSecurityContext{RunAsNonRoot: &yes, RunAsUser: &user, FSGroup: &user, SeccompProfile: &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault}}, Containers: []corev1.Container{{Name: "meilisearch", Image: workloadImage(c.Spec.Version), Ports: []corev1.ContainerPort{{ContainerPort: 7700}}, Env: []corev1.EnvVar{{Name: "MEILI_ENV", Value: "production"}, {Name: "MEILI_HTTP_ADDR", Value: "0.0.0.0:7700"}, {Name: "MEILI_NO_ANALYTICS", Value: "true"}, {Name: "MEILI_DB_PATH", Value: "/data/data.ms"}, {Name: "MEILI_DUMP_DIR", Value: "/data/dumps"}, {Name: "MEILI_MASTER_KEY", ValueFrom: &corev1.EnvVarSource{SecretKeyRef: &ref}}}, Resources: c.Spec.Resources, SecurityContext: &corev1.SecurityContext{AllowPrivilegeEscalation: &no, Capabilities: &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}}}, VolumeMounts: []corev1.VolumeMount{{Name: "data", MountPath: "/data"}}, ReadinessProbe: probe(3), LivenessProbe: probe(6), StartupProbe: probe(60)}}, Volumes: []corev1.Volume{{Name: "data", VolumeSource: corev1.VolumeSource{PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: key.Name}}}}}}
		if restoreName := c.Annotations["search.meiliops.io/restore"]; restoreName != "" {
			x := &search.SearchRestore{}
			if err := r.Get(ctx, types.NamespacedName{Namespace: c.Namespace, Name: restoreName}, x); err != nil {
				return err
			}
			if string(x.UID) != c.Annotations["search.meiliops.io/restore-uid"] || x.Spec.TargetName != c.Name || r.AgentImage == "" {
				return fmt.Errorf("invalid restore authorization")
			}
			b := &search.SearchBackup{}
			if err := r.Get(ctx, types.NamespacedName{Namespace: c.Namespace, Name: x.Spec.BackupName}, b); err != nil {
				return err
			}
			if x.Status.BackupUID == "" || x.Status.BackupUID != string(b.UID) {
				return fmt.Errorf("restore backup identity changed")
			}
			if b.Status.Phase != "Verified" || b.Status.Version != c.Spec.Version {
				return fmt.Errorf("restore backup incompatible")
			}
			sec := corev1.SecretEnvSource{LocalObjectReference: corev1.LocalObjectReference{Name: b.Status.CredentialsSecret}}
			dep.Spec.Template.Spec.InitContainers = []corev1.Container{{Name: "restore", Image: r.AgentImage, Command: []string{"/backup-agent"}, Args: []string{"-restore", "-file", "/data/restore.dump", "-bucket", b.Status.Bucket, "-key", b.Status.ObjectKey, "-backup-id", string(b.UID), "-version", b.Status.Version}, EnvFrom: []corev1.EnvFromSource{{SecretRef: &sec}}, VolumeMounts: []corev1.VolumeMount{{Name: "data", MountPath: "/data"}}, SecurityContext: &corev1.SecurityContext{AllowPrivilegeEscalation: &no, Capabilities: &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}}}}}
			dep.Spec.Template.Spec.Containers[0].Env = append(dep.Spec.Template.Spec.Containers[0].Env, corev1.EnvVar{Name: "MEILI_IMPORT_DUMP", Value: "/data/restore.dump"}, corev1.EnvVar{Name: "MEILI_IGNORE_DUMP_IF_DB_EXISTS", Value: "true"})
		}
		encoded, _ := json.Marshal(dep.Spec.Template)
		hash := fmt.Sprintf("%x", sha256.Sum256(encoded))
		if previousTemplate.Annotations["search.meiliops.io/template-hash"] == hash {
			dep.Spec.Template = *previousTemplate
		} else {
			dep.Spec.Template.Annotations["search.meiliops.io/template-hash"] = hash
		}
		return nil
	})
	if err != nil {
		if strings.Contains(err.Error(), "blocked:") || strings.Contains(err.Error(), "ownership conflict") || strings.Contains(err.Error(), "rotation required") {
			return ctrl.Result{RequeueAfter: time.Minute}, condition(false, "ReconciliationBlocked", err.Error())
		}
		return ctrl.Result{}, err
	}
	c.Status.ReadyReplicas = dep.Status.ReadyReplicas
	c.Status.Endpoint = fmt.Sprintf("http://%s.%s.svc:7700", c.Name, c.Namespace)
	ready := dep.Status.ReadyReplicas == 1 && dep.Status.ObservedGeneration >= dep.Generation
	reason := "WorkloadStarting"
	msg := "Waiting for workload readiness"
	if ready {
		actual, err := meilisearch.New(c.Status.Endpoint, string(secret.Data[ref.Key])).Version(ctx)
		if err != nil || actual != strings.TrimPrefix(c.Spec.Version, "v") {
			ready = false
			reason = "VersionUnverified"
			msg = "Unable to verify the running Meilisearch version"
		} else {
			reason = "WorkloadReady"
			msg = "Workload is ready"
			c.Status.CurrentVersion = c.Spec.Version
		}
	}
	if ready && len(c.Spec.ScopedKeys) > 0 {
		ok, err := r.reconcileKeys(ctx, c, meilisearch.New(c.Status.Endpoint, string(secret.Data[ref.Key])))
		st := metav1.ConditionFalse
		reason := "Pending"
		msg := "Credential reconciliation pending"
		if ok {
			st = metav1.ConditionTrue
			reason = "Ready"
			msg = "Scoped search credentials published"
		}
		if err != nil {
			reason = "KeyReconciliationFailed"
			msg = err.Error()
		}
		meta.SetStatusCondition(&c.Status.Conditions, metav1.Condition{Type: "CredentialsReady", Status: st, Reason: reason, Message: msg, ObservedGeneration: c.Generation})
	}
	if ready && c.Spec.BackupSchedule != "" {
		if err := r.scheduleBackup(ctx, c, time.Now().UTC()); err != nil {
			meta.SetStatusCondition(&c.Status.Conditions, metav1.Condition{Type: "BackupReady", Status: metav1.ConditionFalse, Reason: "ScheduleFailed", Message: err.Error(), ObservedGeneration: c.Generation})
		}
	}
	if ready && len(c.Spec.Indexes) > 0 {
		synced, err := syncIndexes(ctx, c, meilisearch.New(c.Status.Endpoint, string(secret.Data[ref.Key])))
		st := metav1.ConditionFalse
		why := "DriftOrPending"
		detail := "Index settings differ or tasks are pending"
		if synced {
			st = metav1.ConditionTrue
			why = "Synced"
			detail = "Managed settings match"
		}
		if err != nil {
			why = "SyncFailed"
			detail = err.Error()
		}
		meta.SetStatusCondition(&c.Status.Conditions, metav1.Condition{Type: "SettingsSynced", Status: st, Reason: why, Message: detail, ObservedGeneration: c.Generation})
	}
	return ctrl.Result{RequeueAfter: 30 * time.Second}, condition(ready, reason, msg)
}

func workloadImage(version string) string {
	if version == "v1.60.2" {
		return "getmeili/meilisearch:v1.60.2@sha256:b157ba34b1b66bd0a9bfe88a67b50bcd75048a33eea23d5b3a421b42de9fcc64"
	}
	return "getmeili/meilisearch:" + version
}

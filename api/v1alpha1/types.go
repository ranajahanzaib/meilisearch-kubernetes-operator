package v1alpha1

import (
	corev1 "k8s.io/api/core/v1"
	apiext "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

var GroupVersion = schema.GroupVersion{Group: "search.meiliops.io", Version: "v1alpha1"}

func AddToScheme(s *runtime.Scheme) error {
	s.AddKnownTypes(GroupVersion, &SearchCluster{}, &SearchClusterList{}, &SearchBackup{}, &SearchBackupList{}, &SearchRestore{}, &SearchRestoreList{}, &SearchUpgrade{}, &SearchUpgradeList{})
	metav1.AddToGroupVersion(s, GroupVersion)
	return nil
}

type StorageSpec struct {
	Size             resource.Quantity `json:"size"`
	StorageClassName *string           `json:"storageClassName,omitempty"`
}
type IndexSpec struct {
	// +kubebuilder:validation:Pattern=`^[a-zA-Z0-9_-]+$`
	UID        string `json:"uid"`
	PrimaryKey string `json:"primaryKey,omitempty"`
	// +kubebuilder:validation:Schemaless
	// +kubebuilder:pruning:PreserveUnknownFields
	Settings map[string]apiext.JSON `json:"settings,omitempty"`
}
type BackupDestination struct {
	Bucket            string `json:"bucket"`
	Prefix            string `json:"prefix,omitempty"`
	CredentialsSecret string `json:"credentialsSecret"`
}
type ScopedKeySpec struct {
	Name string `json:"name"`
	// +kubebuilder:validation:MinItems=1
	Actions []string `json:"actions"`
	// +kubebuilder:validation:MinItems=1
	Indexes    []string `json:"indexes"`
	SecretName string   `json:"secretName"`
	// +kubebuilder:validation:Minimum=1
	RotationDays int32 `json:"rotationDays"`
	// +kubebuilder:validation:Minimum=0
	OverlapSeconds int32 `json:"overlapSeconds"`
}
type KeyState struct {
	UID         string      `json:"uid,omitempty"`
	PreviousUID string      `json:"previousUid,omitempty"`
	PublishedAt metav1.Time `json:"publishedAt,omitempty"`
}
type ClusterSpec struct {
	// GenerateMasterKey creates the referenced Secret only when it does not exist.
	GenerateMasterKey bool `json:"generateMasterKey,omitempty"`

	ScopedKeys []ScopedKeySpec `json:"scopedKeys,omitempty"`

	BackupSchedule    string             `json:"backupSchedule,omitempty"`
	BackupDestination *BackupDestination `json:"backupDestination,omitempty"`

	Indexes []IndexSpec `json:"indexes,omitempty"`
	// +kubebuilder:validation:Enum=Enforce;Observe
	// +kubebuilder:default=Observe
	SettingsPolicy string `json:"settingsPolicy,omitempty"`

	// +kubebuilder:validation:Pattern=`^v[0-9]+\.[0-9]+\.[0-9]+$`
	Version string `json:"version"`
	// +kubebuilder:default=1
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=1
	Replicas           int32                       `json:"replicas,omitempty"`
	Storage            StorageSpec                 `json:"storage"`
	MasterKeySecretRef corev1.SecretKeySelector    `json:"masterKeySecretRef"`
	Resources          corev1.ResourceRequirements `json:"resources,omitempty"`
}
type ClusterStatus struct {
	KeyStates map[string]KeyState `json:"keyStates,omitempty"`

	PendingTasks map[string]int64  `json:"pendingTasks,omitempty"`
	IndexResults map[string]string `json:"indexResults,omitempty"`

	ObservedGeneration int64              `json:"observedGeneration,omitempty"`
	ReadyReplicas      int32              `json:"readyReplicas,omitempty"`
	DesiredVersion     string             `json:"desiredVersion,omitempty"`
	CurrentVersion     string             `json:"currentVersion,omitempty"`
	Endpoint           string             `json:"endpoint,omitempty"`
	Conditions         []metav1.Condition `json:"conditions,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Namespaced
// +kubebuilder:printcolumn:name="Version",type=string,JSONPath=`.spec.version`
// +kubebuilder:printcolumn:name="Ready",type=integer,JSONPath=`.status.readyReplicas`
type SearchCluster struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`
	Spec              ClusterSpec   `json:"spec"`
	Status            ClusterStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true
type SearchClusterList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []SearchCluster `json:"items"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Namespaced
type SearchBackup struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`
	Spec              BackupSpec   `json:"spec"`
	Status            BackupStatus `json:"status,omitempty"`
}
type BackupSpec struct {
	// +kubebuilder:validation:MaxLength=253
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="cluster name is immutable"
	ClusterName string `json:"clusterName"`
}
type IndexEvidence struct {
	Documents    int64  `json:"documents"`
	SettingsHash string `json:"settingsHash"`
}
type BackupStatus struct {
	Indexes            map[string]IndexEvidence `json:"indexes,omitempty"`
	EvidenceCapturedAt *metav1.Time             `json:"evidenceCapturedAt,omitempty"`

	Bucket            string `json:"bucket,omitempty"`
	CredentialsSecret string `json:"credentialsSecret,omitempty"`

	Phase      string `json:"phase,omitempty"`
	ClusterUID string `json:"clusterUID,omitempty"`
	Version    string `json:"version,omitempty"`
	TaskID     *int64 `json:"taskId,omitempty"`
	DumpUID    string `json:"dumpUid,omitempty"`
	ObjectKey  string `json:"objectKey,omitempty"`
	Message    string `json:"message,omitempty"`
}

// +kubebuilder:object:root=true
type SearchBackupList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []SearchBackup `json:"items"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Namespaced
type SearchRestore struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`
	Spec              RestoreSpec   `json:"spec"`
	Status            RestoreStatus `json:"status,omitempty"`
}
type RestoreSpec struct {
	// +kubebuilder:validation:MaxLength=253
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="backup name is immutable"
	BackupName string `json:"backupName"`
	// +kubebuilder:validation:MaxLength=63
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="target name is immutable"
	TargetName string `json:"targetName"`

	TargetSpec ClusterSpec `json:"targetSpec"`
}
type RestoreStatus struct {
	BackupUID         string `json:"backupUID,omitempty"`
	ValidationMessage string `json:"validationMessage,omitempty"`

	SpecFingerprint string `json:"specFingerprint,omitempty"`
	Phase           string `json:"phase,omitempty"`
	TargetUID       string `json:"targetUID,omitempty"`
	Message         string `json:"message,omitempty"`
}

// +kubebuilder:object:root=true
type SearchRestoreList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []SearchRestore `json:"items"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Namespaced
type SearchUpgrade struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`
	Spec              UpgradeSpec   `json:"spec"`
	Status            UpgradeStatus `json:"status,omitempty"`
}
type UpgradeSpec struct {
	// +kubebuilder:validation:MaxLength=253
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="cluster name is immutable"
	ClusterName string `json:"clusterName"`
	// +kubebuilder:validation:Pattern=`^v[0-9]+\.[0-9]+\.[0-9]+$`
	// +kubebuilder:validation:MaxLength=32
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="target version is immutable"
	TargetVersion string `json:"targetVersion"`
}
type UpgradeStatus struct {
	Checks map[string]string `json:"checks,omitempty"`

	Phase         string `json:"phase,omitempty"`
	SourceVersion string `json:"sourceVersion,omitempty"`
	Fingerprint   string `json:"fingerprint,omitempty"`
	Message       string `json:"message,omitempty"`
}

// +kubebuilder:object:root=true
type SearchUpgradeList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []SearchUpgrade `json:"items"`
}

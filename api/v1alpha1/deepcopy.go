package v1alpha1

import (
	apiext "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

func (in *SearchCluster) DeepCopy() *SearchCluster {
	if in == nil {
		return nil
	}
	out := new(SearchCluster)
	*out = *in
	in.DeepCopyInto(&out.ObjectMeta)
	if in.Spec.ScopedKeys != nil {
		out.Spec.ScopedKeys = make([]ScopedKeySpec, len(in.Spec.ScopedKeys))
		for i, k := range in.Spec.ScopedKeys {
			out.Spec.ScopedKeys[i] = k
			out.Spec.ScopedKeys[i].Actions = append([]string(nil), k.Actions...)
			out.Spec.ScopedKeys[i].Indexes = append([]string(nil), k.Indexes...)
		}
	}
	if in.Status.KeyStates != nil {
		out.Status.KeyStates = make(map[string]KeyState, len(in.Status.KeyStates))
		for k, v := range in.Status.KeyStates {
			out.Status.KeyStates[k] = v
		}
	}
	if in.Spec.BackupDestination != nil {
		v := *in.Spec.BackupDestination
		out.Spec.BackupDestination = &v
	}
	if in.Spec.Indexes != nil {
		out.Spec.Indexes = make([]IndexSpec, len(in.Spec.Indexes))
		for i, x := range in.Spec.Indexes {
			out.Spec.Indexes[i] = x
			if x.Settings != nil {
				out.Spec.Indexes[i].Settings = make(map[string]apiext.JSON, len(x.Settings))
				for k, v := range x.Settings {
					out.Spec.Indexes[i].Settings[k] = *v.DeepCopy()
				}
			}
		}
	}
	if in.Status.PendingTasks != nil {
		out.Status.PendingTasks = make(map[string]int64, len(in.Status.PendingTasks))
		for k, v := range in.Status.PendingTasks {
			out.Status.PendingTasks[k] = v
		}
	}
	if in.Status.IndexResults != nil {
		out.Status.IndexResults = make(map[string]string, len(in.Status.IndexResults))
		for k, v := range in.Status.IndexResults {
			out.Status.IndexResults[k] = v
		}
	}

	out.Spec.Storage.Size = in.Spec.Storage.Size.DeepCopy()
	if in.Spec.Storage.StorageClassName != nil {
		v := *in.Spec.Storage.StorageClassName
		out.Spec.Storage.StorageClassName = &v
	}
	in.Spec.MasterKeySecretRef.DeepCopyInto(&out.Spec.MasterKeySecretRef)
	in.Spec.Resources.DeepCopyInto(&out.Spec.Resources)
	out.Status.Conditions = append(in.Status.Conditions[:0:0], in.Status.Conditions...)
	return out
}
func (in *SearchCluster) DeepCopyObject() runtime.Object { return in.DeepCopy() }
func (in *SearchClusterList) DeepCopyObject() runtime.Object {
	if in == nil {
		return nil
	}
	out := new(SearchClusterList)
	*out = *in
	in.DeepCopyInto(&out.ListMeta)
	if in.Items != nil {
		out.Items = make([]SearchCluster, len(in.Items))
		for i := range in.Items {
			out.Items[i] = *in.Items[i].DeepCopy()
		}
	}
	return out
}

func (in *SearchBackup) DeepCopyObject() runtime.Object {
	if in == nil {
		return nil
	}
	out := new(SearchBackup)
	*out = *in
	in.DeepCopyInto(&out.ObjectMeta)
	if in.Status.Indexes != nil {
		out.Status.Indexes = make(map[string]IndexEvidence, len(in.Status.Indexes))
		for k, v := range in.Status.Indexes {
			out.Status.Indexes[k] = v
		}
	}
	if in.Status.EvidenceCapturedAt != nil {
		out.Status.EvidenceCapturedAt = in.Status.EvidenceCapturedAt.DeepCopy()
	}
	if in.Status.TaskID != nil {
		v := *in.Status.TaskID
		out.Status.TaskID = &v
	}
	return out
}
func (in *SearchBackupList) DeepCopyObject() runtime.Object {
	if in == nil {
		return nil
	}
	out := new(SearchBackupList)
	*out = *in
	in.DeepCopyInto(&out.ListMeta)
	if in.Items != nil {
		out.Items = make([]SearchBackup, len(in.Items))
		for i := range in.Items {
			out.Items[i] = *in.Items[i].DeepCopyObject().(*SearchBackup)
		}
	}
	return out
}

func (in *SearchRestore) DeepCopyObject() runtime.Object {
	if in == nil {
		return nil
	}
	out := new(SearchRestore)
	*out = *in
	in.DeepCopyInto(&out.ObjectMeta)
	c := (&SearchCluster{Spec: in.Spec.TargetSpec}).DeepCopy()
	out.Spec.TargetSpec = c.Spec
	return out
}
func (in *SearchRestoreList) DeepCopyObject() runtime.Object {
	if in == nil {
		return nil
	}
	out := new(SearchRestoreList)
	*out = *in
	in.DeepCopyInto(&out.ListMeta)
	if in.Items != nil {
		out.Items = make([]SearchRestore, len(in.Items))
		for i := range in.Items {
			out.Items[i] = *in.Items[i].DeepCopyObject().(*SearchRestore)
		}
	}
	return out
}

func (in *SearchUpgrade) DeepCopyObject() runtime.Object {
	if in == nil {
		return nil
	}
	out := new(SearchUpgrade)
	*out = *in
	in.DeepCopyInto(&out.ObjectMeta)
	if in.Status.Checks != nil {
		out.Status.Checks = make(map[string]string, len(in.Status.Checks))
		for k, v := range in.Status.Checks {
			out.Status.Checks[k] = v
		}
	}
	return out
}
func (in *SearchUpgradeList) DeepCopyObject() runtime.Object {
	if in == nil {
		return nil
	}
	out := new(SearchUpgradeList)
	*out = *in
	in.DeepCopyInto(&out.ListMeta)
	if in.Items != nil {
		out.Items = make([]SearchUpgrade, len(in.Items))
		for i := range in.Items {
			out.Items[i] = *in.Items[i].DeepCopyObject().(*SearchUpgrade)
		}
	}
	return out
}

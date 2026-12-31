package controller

import (
	"context"
	"fmt"
	"reflect"
	"time"

	"github.com/google/uuid"
	search "github.com/ranajahanzaib/meilisearch-kubernetes-operator/api/v1alpha1"
	"github.com/ranajahanzaib/meilisearch-kubernetes-operator/internal/meilisearch"
	core "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"

	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
)

// reconcileKeys persists each UID before making a remote request.
func (r *ClusterReconciler) reconcileKeys(ctx context.Context, c *search.SearchCluster, api *meilisearch.Client) (bool, error) {
	if len(c.Spec.ScopedKeys) == 0 {
		return true, nil
	}
	if c.Status.KeyStates == nil {
		c.Status.KeyStates = map[string]search.KeyState{}
	}
	seen := map[string]bool{}
	for _, spec := range c.Spec.ScopedKeys {
		if spec.Name == "" || spec.SecretName == "" || spec.RotationDays < 1 || spec.OverlapSeconds < 0 || seen[spec.Name] {
			return false, fmt.Errorf("invalid or duplicate key policy")
		}
		seen[spec.Name] = true
		// Restrict initial support to search keys with explicit index names.
		if len(spec.Actions) != 1 || spec.Actions[0] != "search" || len(spec.Indexes) == 0 {
			return false, fmt.Errorf("only explicit search scopes are supported")
		}
		for _, idx := range spec.Indexes {
			if !dumpIDPattern.MatchString(idx) {
				return false, fmt.Errorf("wildcard indexes are prohibited")
			}
		}
		state := c.Status.KeyStates[spec.Name]
		if state.UID == "" {
			state.UID = uuid.NewString()
			c.Status.KeyStates[spec.Name] = state
			return false, nil
		}
		key, err := api.GetKey(ctx, state.UID)
		if err != nil {
			// A failed lookup must never be treated as proof of absence except HTTP 404.
			if !meilisearch.IsNotFound(err) {
				return false, err
			}
			expires := time.Now().UTC().Add(time.Duration(spec.RotationDays)*24*time.Hour + time.Duration(spec.OverlapSeconds)*time.Second)
			key, err = api.CreateKey(ctx, meilisearch.APIKey{UID: state.UID, Name: spec.Name, Actions: spec.Actions, Indexes: spec.Indexes, ExpiresAt: expires.Format(time.RFC3339)})
			if err != nil {
				return false, err
			}
		}
		if !reflect.DeepEqual(key.Actions, spec.Actions) || !reflect.DeepEqual(key.Indexes, spec.Indexes) {
			return false, fmt.Errorf("key scope changed; create a new named key policy")
		}
		verifier := meilisearch.New(c.Status.Endpoint, key.Key)
		for _, idx := range spec.Indexes {
			if err = verifier.VerifySearch(ctx, idx); err != nil {
				return false, fmt.Errorf("replacement search access verification failed")
			}
		}
		sec := &core.Secret{}
		err = r.Get(ctx, types.NamespacedName{Name: spec.SecretName, Namespace: c.Namespace}, sec)
		if apierrors.IsNotFound(err) {
			sec = &core.Secret{ObjectMeta: metav1.ObjectMeta{Name: spec.SecretName, Namespace: c.Namespace}, Data: map[string][]byte{"api-key": []byte(key.Key)}}
			if err = controllerutil.SetControllerReference(c, sec, r.Scheme); err != nil {
				return false, err
			}
			if err = r.Create(ctx, sec); err != nil {
				return false, err
			}
		} else if err != nil {
			return false, err
		} else {
			if !metav1.IsControlledBy(sec, c) {
				return false, fmt.Errorf("output Secret ownership conflict")
			}
			if string(sec.Data["api-key"]) != key.Key {
				sec.Data = map[string][]byte{"api-key": []byte(key.Key)}
				if err = r.Update(ctx, sec); err != nil {
					return false, err
				}
			}
		}
		if state.PublishedAt.IsZero() {
			state.PublishedAt = metav1.Now()
			c.Status.KeyStates[spec.Name] = state
			return false, nil
		}
		if state.PreviousUID != "" && time.Since(state.PublishedAt.Time) >= time.Duration(spec.OverlapSeconds)*time.Second {
			if err = api.DeleteKey(ctx, state.PreviousUID); err != nil && !meilisearch.IsNotFound(err) {
				return false, err
			}
			state.PreviousUID = ""
			c.Status.KeyStates[spec.Name] = state
		}
		if state.PreviousUID == "" && time.Since(state.PublishedAt.Time) >= time.Duration(spec.RotationDays)*24*time.Hour {
			state.PreviousUID = state.UID
			state.UID = uuid.NewString()
			state.PublishedAt = metav1.Time{}
			c.Status.KeyStates[spec.Name] = state
			return false, nil
		}
	}
	return true, nil
}

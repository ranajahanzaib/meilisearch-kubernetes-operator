package controller

import (
	"context"
	"encoding/json"

	"fmt"
	"reflect"

	search "github.com/ranajahanzaib/meilisearch-kubernetes-operator/api/v1alpha1"
	"github.com/ranajahanzaib/meilisearch-kubernetes-operator/internal/meilisearch"
	opmetrics "github.com/ranajahanzaib/meilisearch-kubernetes-operator/internal/metrics"
)

var supportedSettings = map[string]bool{
	"searchableAttributes": true, "displayedAttributes": true, "filterableAttributes": true,
	"sortableAttributes": true, "rankingRules": true, "stopWords": true, "synonyms": true,
	"typoTolerance": true, "pagination": true,
}

func equalJSON(a, b json.RawMessage) bool {
	var x, y any
	return json.Unmarshal(a, &x) == nil && json.Unmarshal(b, &y) == nil && reflect.DeepEqual(x, y)
}

// syncIndexes observes asynchronous tasks before issuing another request for the same index.
func syncIndexes(ctx context.Context, c *search.SearchCluster, api *meilisearch.Client) (bool, error) {
	if c.Status.PendingTasks == nil {
		c.Status.PendingTasks = map[string]int64{}
	}
	c.Status.IndexResults = map[string]string{}
	all := true
	seen := map[string]bool{}
	for _, idx := range c.Spec.Indexes {
		if seen[idx.UID] {
			return false, fmt.Errorf("duplicate index UID")
		}
		seen[idx.UID] = true
		for k, v := range idx.Settings {
			if !supportedSettings[k] || !json.Valid(v.Raw) {
				return false, fmt.Errorf("unsupported or invalid setting %q", k)
			}
		}
		if id, ok := c.Status.PendingTasks[idx.UID]; ok {
			t, err := api.Task(ctx, id)
			if err != nil {
				return false, err
			}
			switch t.Status {
			case "enqueued", "processing":
				c.Status.IndexResults[idx.UID] = "TaskPending"
				all = false
				continue
			case "succeeded":
				delete(c.Status.PendingTasks, idx.UID)
			default:
				delete(c.Status.PendingTasks, idx.UID)
				c.Status.IndexResults[idx.UID] = "TaskFailed"
				return false, fmt.Errorf("index task %d failed", id)
			}
		}
		exists, err := api.IndexExists(ctx, idx.UID)
		if err != nil {
			return false, err
		}
		if !exists {
			all = false
			if c.Spec.SettingsPolicy != "Enforce" {
				c.Status.IndexResults[idx.UID] = "Missing"
				continue
			}
			t, err := api.CreateIndex(ctx, idx.UID, idx.PrimaryKey)
			if err != nil {
				return false, err
			}
			c.Status.PendingTasks[idx.UID] = t.UID
			c.Status.IndexResults[idx.UID] = "CreationPending"
			continue
		}
		observed, err := api.Settings(ctx, idx.UID)
		if err != nil {
			return false, err
		}
		delta := map[string]json.RawMessage{}
		for k, v := range idx.Settings {
			if !equalJSON(v.Raw, observed[k]) {
				delta[k] = v.Raw
			}
		}
		if len(delta) == 0 {
			c.Status.IndexResults[idx.UID] = "Synced"
			continue
		}
		all = false
		opmetrics.Drift.Inc()
		c.Status.IndexResults[idx.UID] = "Drifted"
		if c.Spec.SettingsPolicy == "Enforce" {
			t, err := api.UpdateSettings(ctx, idx.UID, delta)
			if err != nil {
				return false, err
			}
			c.Status.PendingTasks[idx.UID] = t.UID
			c.Status.IndexResults[idx.UID] = "UpdatePending"
		}
	}
	for uid := range c.Status.PendingTasks {
		if !seen[uid] {
			delete(c.Status.PendingTasks, uid)
		}
	}
	return all, nil
}

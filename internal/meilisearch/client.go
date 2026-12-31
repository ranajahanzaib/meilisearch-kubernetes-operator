package meilisearch

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	search "github.com/ranajahanzaib/meilisearch-kubernetes-operator/api/v1alpha1"
)

type Client struct {
	base string
	key  string
	http *http.Client
}

func New(base, key string) *Client {
	return &Client{base: base, key: key, http: &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

type Task struct {
	UID    int64  `json:"taskUid"`
	Status string `json:"status"`
}
type TaskState struct {
	Details struct {
		DumpUID string `json:"dumpUid"`
	} `json:"details"`
	UID    int64  `json:"uid"`
	Status string `json:"status"`
}

func (c *Client) request(ctx context.Context, method, path string, body, out any) error {
	var b io.Reader
	if body != nil {
		v, e := json.Marshal(body)
		if e != nil {
			return e
		}
		b = bytes.NewReader(v)
	}
	req, e := http.NewRequestWithContext(ctx, method, c.base+path, b)
	if e != nil {
		return e
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	req.Header.Set("Content-Type", "application/json")
	res, e := c.http.Do(req)
	if e != nil {
		return fmt.Errorf("meilisearch request failed: %w", e)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return HTTPError{Status: res.StatusCode}
	}
	if out != nil {
		return json.NewDecoder(io.LimitReader(res.Body, 8<<20)).Decode(out)
	}
	return nil
}
func (c *Client) Settings(ctx context.Context, uid string) (map[string]json.RawMessage, error) {
	var out map[string]json.RawMessage
	e := c.request(ctx, "GET", "/indexes/"+url.PathEscape(uid)+"/settings", nil, &out)
	return out, e
}
func (c *Client) UpdateSettings(ctx context.Context, uid string, s map[string]json.RawMessage) (Task, error) {
	var t Task
	e := c.request(ctx, "PATCH", "/indexes/"+url.PathEscape(uid)+"/settings", s, &t)
	return t, e
}
func (c *Client) CreateIndex(ctx context.Context, uid, pk string) (Task, error) {
	body := map[string]string{"uid": uid}
	if pk != "" {
		body["primaryKey"] = pk
	}
	var t Task
	e := c.request(ctx, "POST", "/indexes", body, &t)
	return t, e
}
func (c *Client) Task(ctx context.Context, id int64) (TaskState, error) {
	var t TaskState
	e := c.request(ctx, "GET", fmt.Sprintf("/tasks/%d", id), nil, &t)
	return t, e
}
func (c *Client) IndexExists(ctx context.Context, uid string) (bool, error) {
	req, e := http.NewRequestWithContext(ctx, "GET", c.base+"/indexes/"+url.PathEscape(uid), nil)
	if e != nil {
		return false, e
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	res, e := c.http.Do(req)
	if e != nil {
		return false, e
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode == 404 {
		return false, nil
	}
	if res.StatusCode != 200 {
		return false, fmt.Errorf("index lookup HTTP %d", res.StatusCode)
	}
	return true, nil
}

func (c *Client) Dump(ctx context.Context) (Task, error) {
	var t Task
	e := c.request(ctx, "POST", "/dumps", nil, &t)
	return t, e
}

type APIKey struct {
	UID       string   `json:"uid"`
	Key       string   `json:"key,omitempty"`
	Name      string   `json:"name"`
	Actions   []string `json:"actions"`
	Indexes   []string `json:"indexes"`
	ExpiresAt string   `json:"expiresAt"`
}

func (c *Client) GetKey(ctx context.Context, uid string) (APIKey, error) {
	var k APIKey
	e := c.request(ctx, "GET", "/keys/"+url.PathEscape(uid), nil, &k)
	return k, e
}
func (c *Client) CreateKey(ctx context.Context, k APIKey) (APIKey, error) {
	var out APIKey
	e := c.request(ctx, "POST", "/keys", k, &out)
	return out, e
}
func (c *Client) DeleteKey(ctx context.Context, uid string) error {
	return c.request(ctx, "DELETE", "/keys/"+url.PathEscape(uid), nil, nil)
}

type HTTPError struct{ Status int }

func (e HTTPError) Error() string { return fmt.Sprintf("meilisearch returned HTTP %d", e.Status) }
func IsNotFound(e error) bool     { v, ok := e.(HTTPError); return ok && v.Status == 404 }
func (c *Client) VerifySearch(ctx context.Context, index string) error {
	return c.request(ctx, "POST", "/indexes/"+url.PathEscape(index)+"/search", map[string]int{"limit": 0}, nil)
}
func (c *Client) Version(ctx context.Context) (string, error) {
	var v struct {
		Version string `json:"pkgVersion"`
	}
	e := c.request(ctx, "GET", "/version", nil, &v)
	return v.Version, e
}

// IndexEvidence observes document counts and settings. It is not a transactional
// snapshot and cannot establish document equality.
func (c *Client) IndexEvidence(ctx context.Context) (map[string]search.IndexEvidence, error) {
	var stats struct {
		Indexes map[string]struct {
			Documents *int64 `json:"numberOfDocuments"`
			Indexing  bool   `json:"isIndexing"`
		} `json:"indexes"`
	}
	if err := c.request(ctx, "GET", "/stats", nil, &stats); err != nil {
		return nil, err
	}
	if stats.Indexes == nil {
		return nil, fmt.Errorf("index statistics unavailable")
	}
	result := make(map[string]search.IndexEvidence, len(stats.Indexes))
	for uid, stat := range stats.Indexes {
		if stat.Documents == nil || stat.Indexing {
			return nil, fmt.Errorf("index statistics incomplete or indexing in progress")
		}
		settings, err := c.Settings(ctx, uid)
		if err != nil {
			return nil, err
		}
		// Marshal decoded values to normalize object key order, preserving array order.
		normalized := map[string]any{}
		for k, v := range settings {
			var value any
			if err = json.Unmarshal(v, &value); err != nil {
				return nil, err
			}
			normalized[k] = value
		}
		raw, err := json.Marshal(normalized)
		if err != nil {
			return nil, err
		}
		sum := sha256.Sum256(raw)
		result[uid] = search.IndexEvidence{Documents: *stat.Documents, SettingsHash: hex.EncodeToString(sum[:])}
	}
	return result, nil
}

func (c *Client) HasPendingTasks(ctx context.Context) (bool, error) {
	var response struct {
		Results []json.RawMessage `json:"results"`
	}
	err := c.request(ctx, "GET", "/tasks?statuses=enqueued,processing&limit=1", nil, &response)
	if err != nil {
		return false, err
	}
	if response.Results == nil {
		return false, fmt.Errorf("task results unavailable")
	}
	return len(response.Results) > 0, nil
}

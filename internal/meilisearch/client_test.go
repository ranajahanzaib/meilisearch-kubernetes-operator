package meilisearch

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestTaskAndRedaction(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer secret" {
			t.Error("missing authorization")
		}
		if r.URL.Path == "/tasks/42" {
			_, _ = w.Write([]byte(`{"uid":42,"status":"succeeded","details":{"dumpUid":"abc"}}`))
			return
		}
		w.WriteHeader(401)
		_, _ = w.Write([]byte("sensitive server message"))
	}))
	defer srv.Close()
	c := New(srv.URL, "secret")
	task, e := c.Task(context.Background(), 42)
	if e != nil || task.Status != "succeeded" || task.Details.DumpUID != "abc" {
		t.Fatalf("%+v %v", task, e)
	}
	_, e = c.Settings(context.Background(), "products")
	if e == nil || e.Error() != "meilisearch returned HTTP 401" {
		t.Fatal(e)
	}
}
func TestRedirectBlocked(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/other", http.StatusFound) }))
	defer srv.Close()
	_, e := New(srv.URL, "secret").Task(context.Background(), 1)
	if e == nil {
		t.Fatal("redirect accepted")
	}
}

func TestIndexEvidence(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/stats":
			_, _ = w.Write([]byte(`{"indexes":{"products":{"numberOfDocuments":42,"isIndexing":false}}}`))
		case "/indexes/products/settings":
			_, _ = w.Write([]byte(`{"synonyms":{"b":["x"],"a":["y"]}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer func() { srv.Close() }()
	evidence, err := New(srv.URL, "secret").IndexEvidence(context.Background())
	if err != nil || evidence["products"].Documents != 42 || len(evidence["products"].SettingsHash) != 64 {
		t.Fatalf("evidence: %+v, %v", evidence, err)
	}
}
func TestIndexEvidenceRejectsIndexing(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"indexes":{"products":{"numberOfDocuments":42,"isIndexing":true}}}`))
	}))
	defer func() { srv.Close() }()
	if _, err := New(srv.URL, "secret").IndexEvidence(context.Background()); err == nil {
		t.Fatal("expected indexing to block evidence")
	}
}

package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	search "github.com/ranajahanzaib/meilisearch-kubernetes-operator/api/v1alpha1"
	core "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

func main() {
	local := flag.Bool("local", false, "Use local kubeconfig on loopback for development")
	addr := flag.String("listen", "127.0.0.1:8082", "HTTP listen address")
	cert := flag.String("tls-cert", "", "TLS certificate file")
	key := flag.String("tls-key", "", "TLS private key file")
	assets := flag.String("assets", "", "Built frontend directory")
	flag.Parse()
	if *local {
		host, _, err := net.SplitHostPort(*addr)
		if err != nil || host != "127.0.0.1" {
			log.Fatal("local mode requires 127.0.0.1")
		}
	}
	var cfg *rest.Config
	var err error
	if *local {
		cfg, err = clientcmd.BuildConfigFromFlags("", clientcmd.RecommendedHomeFile)
	} else {
		cfg, err = rest.InClusterConfig()
	}
	if err != nil {
		log.Fatal(err)
	}
	scheme := runtime.NewScheme()
	_ = search.AddToScheme(scheme)
	_ = core.AddToScheme(scheme)
	mux := http.NewServeMux()
	mux.HandleFunc("/api/clusters", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		conf := cfg
		if !*local {
			token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
			if token == "" || token == r.Header.Get("Authorization") {
				http.Error(w, "authentication required", http.StatusUnauthorized)
				return
			}
			conf = &rest.Config{Host: cfg.Host, TLSClientConfig: cfg.TLSClientConfig, BearerToken: token, Timeout: 15 * time.Second}
		}
		k, err := client.New(conf, client.Options{Scheme: scheme})
		if err != nil {
			http.Error(w, "client unavailable", http.StatusServiceUnavailable)
			return
		}
		list := &search.SearchClusterList{}
		opts := []client.ListOption{client.Limit(500)}
		if ns := r.URL.Query().Get("namespace"); ns != "" {
			opts = append(opts, client.InNamespace(ns))
		}
		if next := r.URL.Query().Get("continue"); next != "" {
			opts = append(opts, client.Continue(next))
		}
		if err = k.List(r.Context(), list, opts...); err != nil {
			http.Error(w, "Kubernetes access denied or unavailable", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(list)
	})
	mux.HandleFunc("/api/events", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		conf := cfg
		if !*local {
			token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
			if token == "" || token == r.Header.Get("Authorization") {
				http.Error(w, "authentication required", http.StatusUnauthorized)
				return
			}
			conf = &rest.Config{Host: cfg.Host, TLSClientConfig: cfg.TLSClientConfig, BearerToken: token, Timeout: 15 * time.Second}
		}
		k, err := client.New(conf, client.Options{Scheme: scheme})
		if err != nil {
			http.Error(w, "client unavailable", http.StatusServiceUnavailable)
			return
		}
		list := &core.EventList{}
		opts := []client.ListOption{client.Limit(500)}
		if ns := r.URL.Query().Get("namespace"); ns != "" {
			opts = append(opts, client.InNamespace(ns))
		}
		if next := r.URL.Query().Get("continue"); next != "" {
			opts = append(opts, client.Continue(next))
		}
		if err = k.List(r.Context(), list, opts...); err != nil {
			http.Error(w, "Kubernetes access denied or unavailable", http.StatusForbidden)
			return
		}
		// Return only operational fields, excluding arbitrary event annotations.
		type event struct {
			Time      time.Time `json:"time"`
			Namespace string    `json:"namespace"`
			Resource  string    `json:"resource"`
			Reason    string    `json:"reason"`
			Type      string    `json:"type"`
		}
		result := []event{}
		for _, e := range list.Items {
			if e.InvolvedObject.Kind == "SearchCluster" {
				result = append(result, event{e.LastTimestamp.Time, e.Namespace, e.InvolvedObject.Name, e.Reason, e.Type})
			}
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(map[string]any{"items": result, "continue": list.Continue})
	})
	// Fixed resource endpoints use the caller's Kubernetes credentials.
	caller := func(r *http.Request) (client.Client, error) {
		conf := cfg
		if !*local {
			token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
			if token == "" || token == r.Header.Get("Authorization") {
				return nil, fmt.Errorf("authentication required")
			}
			conf = &rest.Config{Host: cfg.Host, TLSClientConfig: cfg.TLSClientConfig, BearerToken: token, Timeout: 15 * time.Second}
		}
		return client.New(conf, client.Options{Scheme: scheme})
	}
	mux.HandleFunc("/api/backups", func(w http.ResponseWriter, r *http.Request) {
		k, e := caller(r)
		if e != nil {
			http.Error(w, "authentication required", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		if r.Method == "GET" {
			list := &search.SearchBackupList{}
			opts := []client.ListOption{client.Limit(500)}
			if ns := r.URL.Query().Get("namespace"); ns != "" {
				opts = append(opts, client.InNamespace(ns))
			}
			if next := r.URL.Query().Get("continue"); next != "" {
				opts = append(opts, client.Continue(next))
			}
			if e = k.List(r.Context(), list, opts...); e != nil {
				http.Error(w, "access denied or unavailable", http.StatusForbidden)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(list)
			return
		}
		if r.Method != "POST" {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		// Cross-origin browser requests cannot use this endpoint without a preflight.
		if r.Header.Get("Content-Type") != "application/json" || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			http.Error(w, "invalid request", http.StatusForbidden)
			return
		}
		var input struct {
			Namespace string `json:"namespace"`
			Cluster   string `json:"cluster"`
		}
		if e = json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&input); e != nil || input.Namespace == "" || input.Cluster == "" {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		b := &search.SearchBackup{ObjectMeta: metav1.ObjectMeta{Name: "manual-" + uuid.NewString(), Namespace: input.Namespace}, Spec: search.BackupSpec{ClusterName: input.Cluster}}
		if e = k.Create(r.Context(), b); e != nil {
			http.Error(w, "create denied or failed", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(201)
		_ = json.NewEncoder(w).Encode(b)
	})
	mux.HandleFunc("/api/upgrades", func(w http.ResponseWriter, r *http.Request) {
		k, e := caller(r)
		if e != nil {
			http.Error(w, "authentication required", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		if r.Method == "POST" {
			if r.Header.Get("Content-Type") != "application/json" || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
				http.Error(w, "invalid request", http.StatusForbidden)
				return
			}
			var input struct {
				Namespace string             `json:"namespace"`
				Spec      search.UpgradeSpec `json:"spec"`
			}
			if e = json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&input); e != nil || input.Namespace == "" || input.Spec.ClusterName == "" || input.Spec.TargetVersion == "" {
				http.Error(w, "invalid request", http.StatusBadRequest)
				return
			}
			u := &search.SearchUpgrade{ObjectMeta: metav1.ObjectMeta{Name: "upgrade-" + uuid.NewString(), Namespace: input.Namespace}, Spec: input.Spec}
			if e = k.Create(r.Context(), u); e != nil {
				http.Error(w, "create denied or failed", http.StatusForbidden)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(u)
			return
		}
		if r.Method != "GET" {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		list := &search.SearchUpgradeList{}
		opts := []client.ListOption{client.Limit(500)}
		if ns := r.URL.Query().Get("namespace"); ns != "" {
			opts = append(opts, client.InNamespace(ns))
		}
		if next := r.URL.Query().Get("continue"); next != "" {
			opts = append(opts, client.Continue(next))
		}
		if e = k.List(r.Context(), list, opts...); e != nil {
			http.Error(w, "access denied or unavailable", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(list)
	})
	mux.HandleFunc("/api/restores", func(w http.ResponseWriter, r *http.Request) {
		k, e := caller(r)
		if e != nil {
			http.Error(w, "authentication required", http.StatusUnauthorized)
			return
		}
		if r.Method == "POST" {
			if r.Header.Get("Content-Type") != "application/json" || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
				http.Error(w, "invalid request", http.StatusForbidden)
				return
			}
			var input struct {
				Namespace string             `json:"namespace"`
				Spec      search.RestoreSpec `json:"spec"`
				DryRun    bool               `json:"dryRun"`
			}
			if e = json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536)).Decode(&input); e != nil || input.Namespace == "" || input.Spec.BackupName == "" || input.Spec.TargetName == "" {
				http.Error(w, "invalid request", http.StatusBadRequest)
				return
			}
			b := &search.SearchBackup{}
			if e = k.Get(r.Context(), client.ObjectKey{Namespace: input.Namespace, Name: input.Spec.BackupName}, b); e != nil || b.Status.Phase != "Verified" || b.Status.Version != input.Spec.TargetSpec.Version {
				http.Error(w, "backup unavailable or incompatible", http.StatusBadRequest)
				return
			}
			x := &search.SearchRestore{ObjectMeta: metav1.ObjectMeta{Name: "restore-" + uuid.NewString(), Namespace: input.Namespace}, Spec: input.Spec}
			opts := []client.CreateOption{}
			if input.DryRun {
				opts = append(opts, client.DryRunAll)
			}
			if e = k.Create(r.Context(), x, opts...); e != nil {
				http.Error(w, "validation or authorization failed", http.StatusForbidden)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "no-store")
			_ = json.NewEncoder(w).Encode(x)
			return
		}
		if r.Method != "GET" {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		list := &search.SearchRestoreList{}
		opts := []client.ListOption{client.Limit(500)}
		if ns := r.URL.Query().Get("namespace"); ns != "" {
			opts = append(opts, client.InNamespace(ns))
		}
		if next := r.URL.Query().Get("continue"); next != "" {
			opts = append(opts, client.Continue(next))
		}
		if e = k.List(r.Context(), list, opts...); e != nil {
			http.Error(w, "access denied or unavailable", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(list)
	})

	if *assets != "" {
		files := http.FileServer(http.Dir(*assets))
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, "/api/") {
				http.NotFound(w, r)
				return
			}
			path := filepath.Join(*assets, filepath.Clean("/"+r.URL.Path))
			if st, e := os.Stat(path); e == nil && !st.IsDir() {
				files.ServeHTTP(w, r)
				return
			}
			http.ServeFile(w, r, filepath.Join(*assets, "index.html"))
		})
	}
	if !*local && (*cert == "" || *key == "") {
		log.Fatal("Production mode requires TLS certificate and key")
	}
	srv := http.Server{Addr: *addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	if !*local {
		log.Fatal(srv.ListenAndServeTLS(*cert, *key))
	}
	log.Fatal(srv.ListenAndServe())
}

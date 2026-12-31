package main

import (
	"os"
	"strings"

	search "github.com/ranajahanzaib/meilisearch-kubernetes-operator/api/v1alpha1"
	"github.com/ranajahanzaib/meilisearch-kubernetes-operator/internal/controller"
	core "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/cache"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/healthz"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"
	metrics "sigs.k8s.io/controller-runtime/pkg/metrics/server"
)

func main() {
	ctrl.SetLogger(zap.New())
	s := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(s)
	_ = search.AddToScheme(s)
	cacheOpts := cache.Options{}
	if ns := os.Getenv("WATCH_NAMESPACES"); ns != "" {
		cacheOpts.DefaultNamespaces = map[string]cache.Config{}
		for _, n := range strings.Split(ns, ",") {
			cacheOpts.DefaultNamespaces[strings.TrimSpace(n)] = cache.Config{}
		}
	}
	m, err := ctrl.NewManager(ctrl.GetConfigOrDie(), ctrl.Options{Scheme: s, Cache: cacheOpts, Client: client.Options{Cache: &client.CacheOptions{DisableFor: []client.Object{&core.Secret{}}}}, LeaderElection: true, LeaderElectionID: "meiliops.search.meiliops.io", HealthProbeBindAddress: ":8081", Metrics: metrics.Options{BindAddress: ":8080"}})
	if err != nil {
		panic(err)
	}
	if err = (&controller.ClusterReconciler{Client: m.GetClient(), Scheme: s, AgentImage: os.Getenv("BACKUP_AGENT_IMAGE")}).SetupWithManager(m); err != nil {
		panic(err)
	}
	_ = m.AddHealthzCheck("health", healthz.Ping)
	_ = m.AddReadyzCheck("ready", healthz.Ping)
	if err = (&controller.BackupReconciler{Client: m.GetClient(), Scheme: s, AgentImage: os.Getenv("BACKUP_AGENT_IMAGE")}).SetupWithManager(m); err != nil {
		panic(err)
	}
	if err = (&controller.RestoreReconciler{Client: m.GetClient()}).SetupWithManager(m); err != nil {
		panic(err)
	}
	if err = (&controller.UpgradeReconciler{Client: m.GetClient()}).SetupWithManager(m); err != nil {
		panic(err)
	}
	if err = m.Start(ctrl.SetupSignalHandler()); err != nil {
		os.Exit(1)
	}
}

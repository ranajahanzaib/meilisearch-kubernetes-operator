package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
	crmetrics "sigs.k8s.io/controller-runtime/pkg/metrics"
)

var Operations = prometheus.NewCounterVec(prometheus.CounterOpts{Name: "meiliops_operations_total", Help: "Completed operation transitions by type and outcome."}, []string{"operation", "outcome"})
var Drift = prometheus.NewCounter(prometheus.CounterOpts{Name: "meiliops_settings_drift_total", Help: "Observed index settings drift findings."})

func init() { crmetrics.Registry.MustRegister(Operations, Drift) }

package collector

import (
	"context"
	"log"

	"ops-engine/internal/config"
)

// LiveCollector reads real cluster state from the Kubernetes API and enriches
// it with usage data from Prometheus (when configured).
type LiveCollector struct {
	kube *kubeClient
	prom *promCollector
}

// NewLive builds the live collector. It requires a reachable Kubernetes API;
// Prometheus is optional (without it, cost falls back to request-based usage).
func NewLive(cfg config.Config) (Collector, error) {
	kube, err := newKubeClient(cfg.Kubeconfig)
	if err != nil {
		return nil, err
	}

	lc := &LiveCollector{kube: kube}

	if cfg.PrometheusURL != "" {
		prom, err := newPromCollector(cfg.PrometheusURL, cfg.RecommendationWindow)
		if err != nil {
			log.Printf("collector: prometheus init failed (%v); usage will be request-based", err)
		} else {
			lc.prom = prom
		}
	} else {
		log.Printf("collector: OPS_PROMETHEUS_URL not set; usage will be request-based")
	}
	return lc, nil
}

func (l *LiveCollector) Name() string { return "kubernetes" }

// Collect lists nodes and pods, then enriches pods with Prometheus usage.
func (l *LiveCollector) Collect(ctx context.Context) (*ClusterState, error) {
	nodes, err := l.kube.nodes(ctx)
	if err != nil {
		return nil, err
	}
	pods, err := l.kube.pods(ctx)
	if err != nil {
		return nil, err
	}

	source := "kubernetes"
	if l.prom != nil {
		if err := l.prom.enrich(ctx, pods); err != nil {
			log.Printf("collector: prometheus enrich failed: %v", err)
		} else {
			source = "kubernetes+prometheus"
		}
	}
	return &ClusterState{Nodes: nodes, Pods: pods, Source: source}, nil
}

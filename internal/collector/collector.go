// Package collector gathers raw cluster state (nodes + pods with their
// requests/limits/usage). Cost attribution and recommendations are layered on
// top by later stages of the pipeline.
package collector

import (
	"context"
	"log"
	"time"

	"ops-engine/internal/config"
	"ops-engine/internal/model"
)

// ClusterState is the raw, cost-free view produced by a collector.
type ClusterState struct {
	Nodes  []model.Node
	Pods   []model.Pod
	Source string
}

// Collector produces cluster state. Implementations: Kubernetes+Prometheus
// (live) and Mock (synthetic / fallback).
type Collector interface {
	Collect(ctx context.Context) (*ClusterState, error)
	Name() string
}

// Build selects the best available collector for the configuration. It returns
// the live Kubernetes+Prometheus collector when a cluster is reachable and not
// forced into mock mode; otherwise it falls back to the mock collector.
func Build(cfg config.Config) Collector {
	if cfg.MockData {
		log.Printf("collector: mock data forced via OPS_MOCK_DATA")
		return NewMock()
	}
	live, err := NewLive(cfg)
	if err != nil {
		log.Printf("collector: live cluster unavailable (%v); using mock data", err)
		return NewMock()
	}

	// Verify connectivity with a short probe so an existing-but-unreachable
	// kubeconfig doesn't leave the dashboard empty.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := live.Collect(ctx); err != nil {
		log.Printf("collector: cluster probe failed (%v); using mock data", err)
		return NewMock()
	}
	log.Printf("collector: connected to live cluster")
	return live
}

// Package agent is the continuous monitoring loop. It periodically collects
// cluster state, attributes cost, generates recommendations, folds in cached
// cloud billing data, and publishes an immutable snapshot to the store.
//
// Two cadences run independently: a fast cluster loop (default 15s) and a slow
// cloud-billing loop (default 1h, since billing APIs are slow and not realtime).
// The cluster loop always uses the most recently cached cloud data, so snapshot
// generation never blocks on a cloud API call.
package agent

import (
	"context"
	"log"
	"sync"
	"time"

	"ops-engine/internal/cloud"
	"ops-engine/internal/collector"
	"ops-engine/internal/config"
	"ops-engine/internal/cost"
	"ops-engine/internal/model"
	"ops-engine/internal/mongostore"
	"ops-engine/internal/pricing"
	"ops-engine/internal/recommend"
	"ops-engine/internal/store"
)

// Agent ties the pipeline together.
type Agent struct {
	cfg       config.Config
	collector collector.Collector
	clouds    *cloud.Manager
	recommend *recommend.Engine
	store     *store.Store
	// mongo persists each tick for cross-tenant visibility; nil when disabled.
	mongo *mongostore.Store

	mu         sync.RWMutex
	cloudCosts []model.CloudCost
	nodePrices map[string]float64
}

// New builds an agent. mongo may be nil to run in-memory only (single tenant).
func New(cfg config.Config, c collector.Collector, clouds *cloud.Manager, st *store.Store, mongo *mongostore.Store) *Agent {
	return &Agent{
		cfg:        cfg,
		collector:  c,
		clouds:     clouds,
		recommend:  recommend.NewEngine(cfg.HeadroomPct),
		store:      st,
		mongo:      mongo,
		nodePrices: map[string]float64{},
	}
}

// Run starts both loops and blocks until ctx is cancelled.
func (a *Agent) Run(ctx context.Context) {
	// Publish a cluster snapshot immediately so the UI has data instantly, then
	// prime cloud billing asynchronously (those APIs can be slow) and re-tick.
	a.tick(ctx)
	go func() {
		a.refreshClouds(ctx)
		a.tick(ctx)
	}()

	clusterTicker := time.NewTicker(a.cfg.ClusterInterval)
	cloudTicker := time.NewTicker(a.cfg.CloudInterval)
	defer clusterTicker.Stop()
	defer cloudTicker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-clusterTicker.C:
			a.tick(ctx)
		case <-cloudTicker.C:
			a.refreshClouds(ctx)
		}
	}
}

// tick collects cluster state and publishes a new snapshot.
func (a *Agent) tick(ctx context.Context) {
	state, err := a.collector.Collect(ctx)
	if err != nil {
		log.Printf("agent: collect failed: %v", err)
		return
	}

	a.mu.RLock()
	prices := a.nodePrices
	clouds := a.cloudCosts
	a.mu.RUnlock()

	engine := cost.NewEngine(pricing.NewTable(prices), a.cfg.CPUCostWeight)
	res := engine.Attribute(state)

	recs, totalSavings := a.recommend.Generate(res)
	res.Summary.PotentialSavings = totalSavings

	snap := &model.Snapshot{
		Cluster:         a.cfg.ClusterName,
		GeneratedAt:     time.Now(),
		Summary:         res.Summary,
		Nodes:           res.Nodes,
		Pods:            res.Pods,
		Namespaces:      res.Namespaces,
		Clouds:          clouds,
		Recommendations: recs,
		DataSource:      state.Source,
	}
	a.store.Publish(snap)

	// Persist for cross-tenant visibility. Best-effort: a Mongo hiccup must not
	// stall the in-memory low-latency path.
	if a.mongo != nil {
		go func() {
			if err := a.mongo.Save(ctx, snap); err != nil {
				log.Printf("agent: mongo persist failed: %v", err)
			}
		}()
	}
}

// refreshClouds pulls month-to-date cost and node price overrides from all
// cloud providers and caches them for the cluster loop to consume.
func (a *Agent) refreshClouds(ctx context.Context) {
	if a.clouds == nil {
		return
	}
	costs := a.clouds.FetchAll(ctx)
	prices := a.clouds.NodePrices(ctx)

	a.mu.Lock()
	a.cloudCosts = costs
	if len(prices) > 0 {
		a.nodePrices = prices
	}
	a.mu.Unlock()
}

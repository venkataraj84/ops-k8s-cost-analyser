// Package cloud defines a pluggable cost-provider interface and a manager that
// fans out to AWS, GCP and Azure. Providers that aren't configured report
// StatusNotConfigured instead of failing, so the engine always returns a
// complete multi-cloud view.
package cloud

import (
	"context"
	"sync"
	"time"

	"ops-engine/internal/model"
)

// Provider fetches month-to-date spend from a single cloud's billing API.
type Provider interface {
	Name() model.CloudProvider
	// Fetch returns the provider's current cost view. Implementations should
	// return a CloudCost with StatusNotConfigured/StatusError rather than an
	// error for expected conditions; error is reserved for unexpected faults.
	Fetch(ctx context.Context) (model.CloudCost, error)
	// NodePrices returns per-node-name hourly price overrides when the provider
	// can supply them (most can't cheaply; returning an empty map is fine).
	NodePrices(ctx context.Context) (map[string]float64, error)
}

// Manager aggregates multiple providers.
type Manager struct {
	providers []Provider
}

// NewManager builds a manager from the given providers.
func NewManager(providers ...Provider) *Manager {
	return &Manager{providers: providers}
}

// FetchAll queries every provider concurrently and returns their costs.
func (m *Manager) FetchAll(ctx context.Context) []model.CloudCost {
	results := make([]model.CloudCost, len(m.providers))
	var wg sync.WaitGroup
	for i, p := range m.providers {
		wg.Add(1)
		go func(i int, p Provider) {
			defer wg.Done()
			cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
			defer cancel()
			cc, err := p.Fetch(cctx)
			if err != nil {
				cc = model.CloudCost{
					Provider:    p.Name(),
					Status:      model.StatusError,
					Message:     err.Error(),
					LastUpdated: time.Now(),
				}
			}
			if cc.Provider == "" {
				cc.Provider = p.Name()
			}
			if cc.LastUpdated.IsZero() {
				cc.LastUpdated = time.Now()
			}
			results[i] = cc
		}(i, p)
	}
	wg.Wait()
	return results
}

// NodePrices merges per-node price overrides from all providers.
func (m *Manager) NodePrices(ctx context.Context) map[string]float64 {
	merged := map[string]float64{}
	for _, p := range m.providers {
		cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		prices, err := p.NodePrices(cctx)
		cancel()
		if err != nil {
			continue
		}
		for k, v := range prices {
			merged[k] = v
		}
	}
	return merged
}

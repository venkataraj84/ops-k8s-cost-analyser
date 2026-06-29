package cloud

import (
	"ops-engine/internal/config"
	"ops-engine/internal/model"
)

// Build constructs the configured set of providers. Each provider is always
// included so the UI shows all three clouds; disabled ones report
// not_configured at fetch time.
func Build(cfg config.Config) *Manager {
	return NewManager(
		NewAWS(cfg.AWS),
		NewGCP(cfg.GCP),
		NewAzure(cfg.Azure),
	)
}

// notConfigured is a small helper returning a not_configured cost for a provider.
func notConfigured(p model.CloudProvider, msg string) model.CloudCost {
	return model.CloudCost{
		Provider: p,
		Status:   model.StatusNotConfigured,
		Currency: "USD",
		Message:  msg,
	}
}

// errorCost wraps a provider error as a CloudCost so a single failing provider
// degrades gracefully instead of breaking the aggregate view.
func errorCost(p model.CloudProvider, err error) model.CloudCost {
	return model.CloudCost{
		Provider: p,
		Status:   model.StatusError,
		Currency: "USD",
		Message:  err.Error(),
	}
}

// noPrices is the empty node-price override used by providers that don't supply
// per-node pricing.
func noPrices() (map[string]float64, error) { return map[string]float64{}, nil }

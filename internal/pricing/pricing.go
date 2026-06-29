// Package pricing provides node hourly prices. It prefers live cloud billing
// (wired in via the cloud package) but ships a static fallback table keyed by
// (provider, instanceType) so the engine produces meaningful numbers before any
// billing API is configured.
package pricing

import (
	"strings"

	"ops-engine/internal/model"
)

// staticTable maps instance type -> on-demand USD/hour (approximate list
// prices). Used as a fallback when billing data is unavailable.
var staticTable = map[model.CloudProvider]map[string]float64{
	model.ProviderAWS: {
		"m6i.large":   0.096,
		"m6i.xlarge":  0.192,
		"m6i.2xlarge": 0.384,
		"m6i.4xlarge": 0.768,
		"c6i.2xlarge": 0.340,
		"r6i.2xlarge": 0.504,
		"t3.medium":   0.0416,
	},
	model.ProviderGCP: {
		"e2-standard-2": 0.067,
		"e2-standard-4": 0.134,
		"e2-standard-8": 0.268,
		"n2-standard-8": 0.388,
		"c2-standard-8": 0.418,
	},
	model.ProviderAzure: {
		"Standard_D2s_v5": 0.096,
		"Standard_D4s_v5": 0.192,
		"Standard_D8s_v5": 0.384,
		"Standard_E8s_v5": 0.504,
		"Standard_F8s_v2": 0.338,
	},
}

// defaultPerCorePerHour is used when an instance type is unknown: price by core
// count is not available here, so we fall back to a per-allocatable-core rate.
const defaultPerCorePerHour = 0.045

// Table resolves node hourly prices, optionally overridden by live billing.
type Table struct {
	// overrides maps node name -> hourly cost from billing data.
	overrides map[string]float64
}

// NewTable builds a pricing table with optional per-node billing overrides.
func NewTable(overrides map[string]float64) *Table {
	if overrides == nil {
		overrides = map[string]float64{}
	}
	return &Table{overrides: overrides}
}

// HourlyCost returns the node hourly cost and the source of the price.
func (t *Table) HourlyCost(n model.Node) (float64, string) {
	if v, ok := t.overrides[n.Name]; ok && v > 0 {
		return v, "billing"
	}
	if byType, ok := staticTable[n.Provider]; ok {
		if v, ok := byType[n.InstanceType]; ok {
			return v, "static"
		}
		// Try a case-insensitive match for robustness.
		for k, v := range byType {
			if strings.EqualFold(k, n.InstanceType) {
				return v, "static"
			}
		}
	}
	// Last resort: price by allocatable CPU.
	cores := n.Allocatable.CPUCores
	if cores <= 0 {
		cores = n.Capacity.CPUCores
	}
	return cores * defaultPerCorePerHour, "estimated"
}

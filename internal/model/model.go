// Package model holds the shared domain types used across the engine.
// Keeping them in one dependency-free package avoids import cycles between
// the collectors, cost engine, recommender, store, and API layers.
package model

import "time"

// CloudProvider identifies a billing source.
type CloudProvider string

const (
	ProviderAWS     CloudProvider = "aws"
	ProviderGCP     CloudProvider = "gcp"
	ProviderAzure   CloudProvider = "azure"
	ProviderUnknown CloudProvider = "unknown"
)

// ProviderStatus describes whether a cloud provider integration is usable.
type ProviderStatus string

const (
	StatusConnected     ProviderStatus = "connected"
	StatusNotConfigured ProviderStatus = "not_configured"
	StatusError         ProviderStatus = "error"
)

// Resource is a CPU (cores) + memory (bytes) pair, reused for usage,
// requests, limits and capacity.
type Resource struct {
	CPUCores    float64 `json:"cpuCores"`
	MemoryBytes float64 `json:"memoryBytes"`
}

// UsageStats captures usage percentiles over the recommendation window.
type UsageStats struct {
	P50 Resource `json:"p50"`
	P95 Resource `json:"p95"`
	P99 Resource `json:"p99"`
	Max Resource `json:"max"`
	// Current is the most recent instantaneous usage sample.
	Current Resource `json:"current"`
}

// Container is a single container spec + its observed usage.
type Container struct {
	Name     string     `json:"name"`
	Requests Resource   `json:"requests"`
	Limits   Resource   `json:"limits"`
	Usage    UsageStats `json:"usage"`
}

// Pod is a scheduled pod with cost attribution.
type Pod struct {
	Name         string      `json:"name"`
	Namespace    string      `json:"namespace"`
	NodeName     string      `json:"nodeName"`
	Phase        string      `json:"phase"`
	Containers   []Container `json:"containers"`
	Requests     Resource    `json:"requests"`
	Usage        Resource    `json:"usage"`
	CostPerHour  float64     `json:"costPerHour"`
	CostPerMonth float64     `json:"costPerMonth"`
}

// Node is a cluster node with its hourly cost and capacity.
type Node struct {
	Name         string        `json:"name"`
	InstanceType string        `json:"instanceType"`
	Region       string        `json:"region"`
	Provider     CloudProvider `json:"provider"`
	Capacity     Resource      `json:"capacity"`
	Allocatable  Resource      `json:"allocatable"`
	HourlyCost   float64       `json:"hourlyCost"`
	// PriceSource indicates whether the price came from cloud billing or the
	// static fallback table.
	PriceSource string `json:"priceSource"`
}

// NamespaceCost is a per-namespace rollup.
type NamespaceCost struct {
	Name         string   `json:"name"`
	PodCount     int      `json:"podCount"`
	Requests     Resource `json:"requests"`
	Usage        Resource `json:"usage"`
	CostPerHour  float64  `json:"costPerHour"`
	CostPerMonth float64  `json:"costPerMonth"`
}

// CloudCost is the spend reported by a single cloud provider.
type CloudCost struct {
	Provider    CloudProvider      `json:"provider"`
	Status      ProviderStatus     `json:"status"`
	Currency    string             `json:"currency"`
	MonthToDate float64            `json:"monthToDate"`
	Forecast    float64            `json:"forecast"`
	ByService   map[string]float64 `json:"byService,omitempty"`
	Message     string             `json:"message,omitempty"`
	LastUpdated time.Time          `json:"lastUpdated"`
}

// RecommendationType classifies a right-sizing suggestion.
type RecommendationType string

const (
	RecOverProvisioned  RecommendationType = "over_provisioned"
	RecUnderProvisioned RecommendationType = "under_provisioned"
	RecOptimal          RecommendationType = "optimal"
	RecMissingRequests  RecommendationType = "missing_requests"
)

// Recommendation is a per-container min/max right-sizing suggestion.
type Recommendation struct {
	Namespace       string             `json:"namespace"`
	Pod             string             `json:"pod"`
	Container       string             `json:"container"`
	Type            RecommendationType `json:"type"`
	CurrentRequests Resource           `json:"currentRequests"`
	CurrentLimits   Resource           `json:"currentLimits"`
	// SuggestedMin is the recommended request (floor) sizing.
	SuggestedMin Resource `json:"suggestedMin"`
	// SuggestedMax is the recommended limit (ceiling) sizing.
	SuggestedMax   Resource `json:"suggestedMax"`
	MonthlySavings float64  `json:"monthlySavings"`
	Rationale      string   `json:"rationale"`
}

// ClusterSummary is the top-level rollup.
type ClusterSummary struct {
	NodeCount         int     `json:"nodeCount"`
	PodCount          int     `json:"podCount"`
	NamespaceCount    int     `json:"namespaceCount"`
	TotalCostPerHour  float64 `json:"totalCostPerHour"`
	TotalCostPerMonth float64 `json:"totalCostPerMonth"`
	// AllocatedCostPerMonth is the sum attributed to running pods.
	AllocatedCostPerMonth float64 `json:"allocatedCostPerMonth"`
	// IdleCostPerMonth is node cost not consumed by pod requests/usage.
	IdleCostPerMonth float64  `json:"idleCostPerMonth"`
	PotentialSavings float64  `json:"potentialSavings"`
	Capacity         Resource `json:"capacity"`
	Usage            Resource `json:"usage"`
}

// Snapshot is the immutable view published by the agent each refresh tick.
// Readers load it via an atomic pointer for lock-free, O(1) access.
type Snapshot struct {
	// Cluster is the tenant identifier (the Kubernetes cluster name). All data
	// in this snapshot belongs to this tenant.
	Cluster         string           `json:"cluster" bson:"cluster"`
	GeneratedAt     time.Time        `json:"generatedAt" bson:"generatedAt"`
	Summary         ClusterSummary   `json:"summary" bson:"summary"`
	Nodes           []Node           `json:"nodes" bson:"nodes"`
	Pods            []Pod            `json:"pods" bson:"pods"`
	Namespaces      []NamespaceCost  `json:"namespaces" bson:"namespaces"`
	Clouds          []CloudCost      `json:"clouds" bson:"clouds"`
	Recommendations []Recommendation `json:"recommendations" bson:"recommendations"`
	// DataSource notes whether the snapshot was built from live cluster data
	// or the mock generator.
	DataSource string `json:"dataSource" bson:"dataSource"`
}

// ClusterInfo is a lightweight per-tenant summary used to populate the cluster
// selector and tenant list without shipping the whole snapshot.
type ClusterInfo struct {
	Cluster           string    `json:"cluster" bson:"cluster"`
	GeneratedAt       time.Time `json:"generatedAt" bson:"generatedAt"`
	DataSource        string    `json:"dataSource" bson:"dataSource"`
	NodeCount         int       `json:"nodeCount" bson:"nodeCount"`
	PodCount          int       `json:"podCount" bson:"podCount"`
	NamespaceCount    int       `json:"namespaceCount" bson:"namespaceCount"`
	TotalCostPerMonth float64   `json:"totalCostPerMonth" bson:"totalCostPerMonth"`
	PotentialSavings  float64   `json:"potentialSavings" bson:"potentialSavings"`
	// Local marks the tenant this API instance collects directly (served from
	// the in-memory store for lowest latency).
	Local bool `json:"local" bson:"-"`
}

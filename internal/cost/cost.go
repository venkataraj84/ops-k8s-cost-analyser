// Package cost attributes node cost down to pods and rolls it back up to
// namespaces and the cluster.
//
// Model: each node's hourly price is split between CPU and memory by a
// configurable weight. Each pod is charged for the GREATER of its request and
// its usage on each dimension (the same "max(request, usage)" approach used by
// OpenCost), which fairly accounts for reserved-but-idle capacity. Whatever a
// node's price isn't consumed by its pods becomes "idle" cost.
package cost

import (
	"math"

	"ops-engine/internal/collector"
	"ops-engine/internal/model"
	"ops-engine/internal/pricing"
)

// HoursPerMonth is the standard billing month used to project monthly cost.
const HoursPerMonth = 730.0

// Engine performs cost attribution.
type Engine struct {
	pricing   *pricing.Table
	cpuWeight float64
}

// NewEngine builds a cost engine. cpuWeight is the share (0..1) of node cost
// attributed to CPU; the remainder goes to memory.
func NewEngine(table *pricing.Table, cpuWeight float64) *Engine {
	if cpuWeight <= 0 || cpuWeight >= 1 {
		cpuWeight = 0.5
	}
	return &Engine{pricing: table, cpuWeight: cpuWeight}
}

// Rates holds the per-node cost rates derived from its hourly price. Exposed so
// the recommender can compute projected savings from sizing changes.
type Rates struct {
	Hourly      float64
	CPUPerCore  float64
	MemPerByte  float64
	PriceSource string
}

// Result bundles everything the cost engine produces for a snapshot.
type Result struct {
	Nodes      []model.Node
	Pods       []model.Pod
	Namespaces []model.NamespaceCost
	Summary    model.ClusterSummary
	// Rates is keyed by node name.
	Rates map[string]Rates
}

// Attribute computes cost for every pod and produces the rolled-up snapshot
// pieces (nodes with price, pods with cost, namespaces, cluster summary).
func (e *Engine) Attribute(state *collector.ClusterState) Result {
	rates := make(map[string]Rates, len(state.Nodes))
	nodes := make([]model.Node, 0, len(state.Nodes))
	var summary model.ClusterSummary

	for _, n := range state.Nodes {
		hourly, src := e.pricing.HourlyCost(n)
		alloc := n.Allocatable
		if alloc.CPUCores <= 0 {
			alloc.CPUCores = n.Capacity.CPUCores
		}
		if alloc.MemoryBytes <= 0 {
			alloc.MemoryBytes = n.Capacity.MemoryBytes
		}
		r := Rates{Hourly: hourly, PriceSource: src}
		if alloc.CPUCores > 0 {
			r.CPUPerCore = hourly * e.cpuWeight / alloc.CPUCores
		}
		if alloc.MemoryBytes > 0 {
			r.MemPerByte = hourly * (1 - e.cpuWeight) / alloc.MemoryBytes
		}
		rates[n.Name] = r

		n.HourlyCost = hourly
		n.PriceSource = src
		nodes = append(nodes, n)

		summary.Capacity.CPUCores += n.Capacity.CPUCores
		summary.Capacity.MemoryBytes += n.Capacity.MemoryBytes
		summary.TotalCostPerHour += hourly
	}

	nsAgg := map[string]*model.NamespaceCost{}
	allocatedPerHour := 0.0
	pods := make([]model.Pod, 0, len(state.Pods))

	for _, p := range state.Pods {
		r := rates[p.NodeName]

		// Charge for the greater of request and usage on each dimension.
		billCPU := math.Max(p.Requests.CPUCores, p.Usage.CPUCores)
		billMem := math.Max(p.Requests.MemoryBytes, p.Usage.MemoryBytes)
		costHr := billCPU*r.CPUPerCore + billMem*r.MemPerByte

		p.CostPerHour = costHr
		p.CostPerMonth = costHr * HoursPerMonth
		pods = append(pods, p)

		allocatedPerHour += costHr
		summary.Usage.CPUCores += p.Usage.CPUCores
		summary.Usage.MemoryBytes += p.Usage.MemoryBytes

		ns := nsAgg[p.Namespace]
		if ns == nil {
			ns = &model.NamespaceCost{Name: p.Namespace}
			nsAgg[p.Namespace] = ns
		}
		ns.PodCount++
		ns.Requests.CPUCores += p.Requests.CPUCores
		ns.Requests.MemoryBytes += p.Requests.MemoryBytes
		ns.Usage.CPUCores += p.Usage.CPUCores
		ns.Usage.MemoryBytes += p.Usage.MemoryBytes
		ns.CostPerHour += costHr
		ns.CostPerMonth += costHr * HoursPerMonth
	}

	namespaces := make([]model.NamespaceCost, 0, len(nsAgg))
	for _, ns := range nsAgg {
		namespaces = append(namespaces, *ns)
	}

	summary.NodeCount = len(nodes)
	summary.PodCount = len(pods)
	summary.NamespaceCount = len(namespaces)
	summary.TotalCostPerMonth = summary.TotalCostPerHour * HoursPerMonth
	summary.AllocatedCostPerMonth = allocatedPerHour * HoursPerMonth
	idle := (summary.TotalCostPerHour - allocatedPerHour) * HoursPerMonth
	summary.IdleCostPerMonth = math.Max(0, idle)

	return Result{
		Nodes:      nodes,
		Pods:       pods,
		Namespaces: namespaces,
		Summary:    summary,
		Rates:      rates,
	}
}

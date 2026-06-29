// Package recommend turns observed usage percentiles into min/max right-sizing
// suggestions and projects the monthly savings of adopting them.
//
//   - SuggestedMin (the request / floor) = max(P50 usage, a small floor).
//   - SuggestedMax (the limit / ceiling) = P99 usage * (1 + headroom).
//
// Containers are then classified as over/under-provisioned, optimal, or missing
// requests, and savings are estimated from the reduction in billed resources at
// the owning node's cost rates.
package recommend

import (
	"fmt"
	"math"

	"ops-engine/internal/cost"
	"ops-engine/internal/model"
)

const (
	cpuFloorCores = 0.01             // 10m
	memFloorBytes = 16 * 1024 * 1024 // 16Mi
	// overProvisionFactor: flag over-provisioning only when the current request
	// exceeds the suggested max by this factor, to avoid noisy tiny diffs.
	overProvisionFactor = 1.15
)

// Engine produces recommendations.
type Engine struct {
	headroom float64
}

// NewEngine builds a recommender. headroom (e.g. 0.20) is added on top of P99
// when sizing the suggested limit.
func NewEngine(headroom float64) *Engine {
	if headroom < 0 {
		headroom = 0.20
	}
	return &Engine{headroom: headroom}
}

// Generate computes recommendations across all pods/containers in the cost
// result and returns them plus the total projected monthly savings.
func (e *Engine) Generate(res cost.Result) ([]model.Recommendation, float64) {
	var recs []model.Recommendation
	var totalSavings float64

	for _, p := range res.Pods {
		rate := res.Rates[p.NodeName]
		for _, c := range p.Containers {
			rec := e.forContainer(p, c, rate)
			totalSavings += rec.MonthlySavings
			recs = append(recs, rec)
		}
	}
	return recs, totalSavings
}

func (e *Engine) forContainer(p model.Pod, c model.Container, rate cost.Rates) model.Recommendation {
	h := 1 + e.headroom

	suggestedMin := model.Resource{
		CPUCores:    math.Max(c.Usage.P50.CPUCores, cpuFloorCores),
		MemoryBytes: math.Max(c.Usage.P50.MemoryBytes, memFloorBytes),
	}
	suggestedMax := model.Resource{
		CPUCores:    math.Max(c.Usage.P99.CPUCores*h, suggestedMin.CPUCores),
		MemoryBytes: math.Max(c.Usage.P99.MemoryBytes*h, suggestedMin.MemoryBytes),
	}

	rec := model.Recommendation{
		Namespace:       p.Namespace,
		Pod:             p.Name,
		Container:       c.Name,
		CurrentRequests: c.Requests,
		CurrentLimits:   c.Limits,
		SuggestedMin:    suggestedMin,
		SuggestedMax:    suggestedMax,
	}

	switch {
	case c.Requests.CPUCores == 0 && c.Requests.MemoryBytes == 0:
		rec.Type = model.RecMissingRequests
		rec.Rationale = "No resource requests set; scheduler cannot bin-pack and cost is unattributable. Set requests near P50 usage."
		return rec

	case c.Usage.P95.CPUCores > c.Requests.CPUCores || c.Usage.P95.MemoryBytes > c.Requests.MemoryBytes:
		rec.Type = model.RecUnderProvisioned
		rec.Rationale = fmt.Sprintf("P95 usage (%.2f cores / %s) exceeds requests; risk of CPU throttling / OOM. Raise requests.",
			c.Usage.P95.CPUCores, humanBytes(c.Usage.P95.MemoryBytes))
		return rec

	case c.Requests.CPUCores > suggestedMax.CPUCores*overProvisionFactor ||
		c.Requests.MemoryBytes > suggestedMax.MemoryBytes*overProvisionFactor:
		rec.Type = model.RecOverProvisioned
		rec.MonthlySavings = savings(c, suggestedMin, rate)
		rec.Rationale = fmt.Sprintf("Requests far exceed P99 usage. Reduce to ~%.2f cores / %s to reclaim $%.2f/mo.",
			suggestedMin.CPUCores, humanBytes(suggestedMin.MemoryBytes), rec.MonthlySavings)
		return rec

	default:
		rec.Type = model.RecOptimal
		rec.Rationale = "Requests align with observed usage; no action needed."
		return rec
	}
}

// savings estimates monthly $ saved by reducing requests to suggestedMin, using
// the difference in billed (max of request and P95 usage) resources.
func savings(c model.Container, suggestedMin model.Resource, rate cost.Rates) float64 {
	curCPU := math.Max(c.Requests.CPUCores, c.Usage.P95.CPUCores)
	newCPU := math.Max(suggestedMin.CPUCores, c.Usage.P95.CPUCores)
	curMem := math.Max(c.Requests.MemoryBytes, c.Usage.P95.MemoryBytes)
	newMem := math.Max(suggestedMin.MemoryBytes, c.Usage.P95.MemoryBytes)

	perHour := (curCPU-newCPU)*rate.CPUPerCore + (curMem-newMem)*rate.MemPerByte
	return math.Max(0, perHour*cost.HoursPerMonth)
}

func humanBytes(b float64) string {
	const unit = 1024.0
	if b < unit {
		return fmt.Sprintf("%.0fB", b)
	}
	div, exp := unit, 0
	for n := b / unit; n >= unit && exp < 4; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f%ciB", b/div, "KMGT"[exp])
}

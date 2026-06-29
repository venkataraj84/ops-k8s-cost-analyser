package collector

import (
	"context"
	"fmt"
	"sync"
	"time"

	promapi "github.com/prometheus/client_golang/api"
	promv1 "github.com/prometheus/client_golang/api/prometheus/v1"
	"github.com/prometheus/common/model"

	dm "ops-engine/internal/model"
)

// promCollector enriches pods with usage stats from Prometheus.
//
// Current usage is queried on every Collect (cheap), while the multi-day
// percentile queries (expensive subqueries over the recommendation window) are
// cached and refreshed only every percentileTTL.
type promCollector struct {
	api    promv1.API
	window time.Duration

	mu          sync.Mutex
	percentiles map[string]dm.UsageStats // key -> percentile stats (no Current)
	lastPctl    time.Time
}

const percentileTTL = 10 * time.Minute

func newPromCollector(url string, window time.Duration) (*promCollector, error) {
	client, err := promapi.NewClient(promapi.Config{Address: url})
	if err != nil {
		return nil, fmt.Errorf("prometheus client: %w", err)
	}
	return &promCollector{
		api:         promv1.NewAPI(client),
		window:      window,
		percentiles: map[string]dm.UsageStats{},
	}, nil
}

const containerFilter = `container!="",container!="POD"`

func cpuRate() string {
	return fmt.Sprintf(`sum by (namespace,pod,container) (rate(container_cpu_usage_seconds_total{%s}[5m]))`, containerFilter)
}

func memWorkingSet() string {
	return fmt.Sprintf(`sum by (namespace,pod,container) (container_memory_working_set_bytes{%s})`, containerFilter)
}

// enrich fills usage stats on every container of every pod, in place.
func (pc *promCollector) enrich(ctx context.Context, pods []dm.Pod) error {
	curCPU, err := pc.queryVector(ctx, cpuRate())
	if err != nil {
		return err
	}
	curMem, err := pc.queryVector(ctx, memWorkingSet())
	if err != nil {
		return err
	}

	pctls := pc.percentileStats(ctx)

	for i := range pods {
		p := &pods[i]
		var podUsage dm.Resource
		for ci := range p.Containers {
			c := &p.Containers[ci]
			key := pc.key(p.Namespace, p.Name, c.Name)
			stats := pctls[key]
			stats.Current = dm.Resource{CPUCores: curCPU[key], MemoryBytes: curMem[key]}
			c.Usage = stats
			podUsage.CPUCores += stats.Current.CPUCores
			podUsage.MemoryBytes += stats.Current.MemoryBytes
		}
		p.Usage = podUsage
	}
	return nil
}

// percentileStats returns cached percentile stats, refreshing if stale.
func (pc *promCollector) percentileStats(ctx context.Context) map[string]dm.UsageStats {
	pc.mu.Lock()
	fresh := time.Since(pc.lastPctl) < percentileTTL && len(pc.percentiles) > 0
	cached := pc.percentiles
	pc.mu.Unlock()
	if fresh {
		return cached
	}

	win := promDuration(pc.window)
	cpuP50 := pc.queryQuiet(ctx, fmt.Sprintf(`quantile_over_time(0.5, %s[%s:5m])`, cpuRate(), win))
	cpuP95 := pc.queryQuiet(ctx, fmt.Sprintf(`quantile_over_time(0.95, %s[%s:5m])`, cpuRate(), win))
	cpuP99 := pc.queryQuiet(ctx, fmt.Sprintf(`quantile_over_time(0.99, %s[%s:5m])`, cpuRate(), win))
	cpuMax := pc.queryQuiet(ctx, fmt.Sprintf(`max_over_time(%s[%s:5m])`, cpuRate(), win))
	memP50 := pc.queryQuiet(ctx, fmt.Sprintf(`quantile_over_time(0.5, %s[%s:5m])`, memWorkingSet(), win))
	memP95 := pc.queryQuiet(ctx, fmt.Sprintf(`quantile_over_time(0.95, %s[%s:5m])`, memWorkingSet(), win))
	memP99 := pc.queryQuiet(ctx, fmt.Sprintf(`quantile_over_time(0.99, %s[%s:5m])`, memWorkingSet(), win))
	memMax := pc.queryQuiet(ctx, fmt.Sprintf(`max_over_time(%s[%s:5m])`, memWorkingSet(), win))

	stats := map[string]dm.UsageStats{}
	merge := func(m map[string]float64, set func(s *dm.UsageStats, v float64)) {
		for k, v := range m {
			s := stats[k]
			set(&s, v)
			stats[k] = s
		}
	}
	merge(cpuP50, func(s *dm.UsageStats, v float64) { s.P50.CPUCores = v })
	merge(cpuP95, func(s *dm.UsageStats, v float64) { s.P95.CPUCores = v })
	merge(cpuP99, func(s *dm.UsageStats, v float64) { s.P99.CPUCores = v })
	merge(cpuMax, func(s *dm.UsageStats, v float64) { s.Max.CPUCores = v })
	merge(memP50, func(s *dm.UsageStats, v float64) { s.P50.MemoryBytes = v })
	merge(memP95, func(s *dm.UsageStats, v float64) { s.P95.MemoryBytes = v })
	merge(memP99, func(s *dm.UsageStats, v float64) { s.P99.MemoryBytes = v })
	merge(memMax, func(s *dm.UsageStats, v float64) { s.Max.MemoryBytes = v })

	pc.mu.Lock()
	pc.percentiles = stats
	pc.lastPctl = time.Now()
	pc.mu.Unlock()
	return stats
}

// queryVector runs an instant query and returns a key->value map.
func (pc *promCollector) queryVector(ctx context.Context, query string) (map[string]float64, error) {
	val, warnings, err := pc.api.Query(ctx, query, time.Now())
	if err != nil {
		return nil, fmt.Errorf("prometheus query %q: %w", query, err)
	}
	_ = warnings
	out := map[string]float64{}
	vec, ok := val.(model.Vector)
	if !ok {
		return out, nil
	}
	for _, s := range vec {
		key := pc.key(string(s.Metric["namespace"]), string(s.Metric["pod"]), string(s.Metric["container"]))
		out[key] = float64(s.Value)
	}
	return out, nil
}

// queryQuiet is queryVector that swallows errors (returns empty), used for the
// best-effort percentile queries.
func (pc *promCollector) queryQuiet(ctx context.Context, query string) map[string]float64 {
	m, err := pc.queryVector(ctx, query)
	if err != nil {
		return map[string]float64{}
	}
	return m
}

func (pc *promCollector) key(ns, pod, container string) string {
	return ns + "|" + pod + "|" + container
}

// promDuration renders a Go duration as a Prometheus range, rounded to whole
// hours/days for sane subquery windows.
func promDuration(d time.Duration) string {
	hours := int(d.Hours())
	if hours <= 0 {
		hours = 1
	}
	if hours%24 == 0 {
		return fmt.Sprintf("%dd", hours/24)
	}
	return fmt.Sprintf("%dh", hours)
}

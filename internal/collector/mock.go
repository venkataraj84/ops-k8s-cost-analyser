package collector

import (
	"context"
	"fmt"
	"math"
	"math/rand"
	"sync"

	"ops-engine/internal/model"
)

// MockCollector generates realistic, slightly-jittering cluster state so the
// full pipeline and UI work without a real cluster. It keeps per-container
// usage baselines stable across ticks and only jitters the instantaneous
// sample, which makes the live WebSocket updates look natural.
type MockCollector struct {
	mu        sync.Mutex
	rng       *rand.Rand
	baselines map[string]model.UsageStats
	nodes     []model.Node
	specs     []podSpec
}

type podSpec struct {
	namespace string
	app       string
	node      string
	replicas  int
	cpuReq    float64 // cores
	memReqGiB float64
	// utilization fraction of request used on average (drives over/under flags)
	cpuUtil float64
	memUtil float64
}

const giB = 1024 * 1024 * 1024

// NewMock builds a mock collector with a fixed but realistic topology.
func NewMock() *MockCollector {
	m := &MockCollector{
		rng:       rand.New(rand.NewSource(42)),
		baselines: make(map[string]model.UsageStats),
	}

	m.nodes = []model.Node{
		{Name: "ip-10-0-1-21.ec2", InstanceType: "m6i.2xlarge", Region: "us-east-1", Provider: model.ProviderAWS,
			Capacity: model.Resource{CPUCores: 8, MemoryBytes: 32 * giB}, Allocatable: model.Resource{CPUCores: 7.8, MemoryBytes: 30 * giB}},
		{Name: "ip-10-0-1-44.ec2", InstanceType: "m6i.2xlarge", Region: "us-east-1", Provider: model.ProviderAWS,
			Capacity: model.Resource{CPUCores: 8, MemoryBytes: 32 * giB}, Allocatable: model.Resource{CPUCores: 7.8, MemoryBytes: 30 * giB}},
		{Name: "gke-prod-pool-7a2f", InstanceType: "e2-standard-8", Region: "us-central1", Provider: model.ProviderGCP,
			Capacity: model.Resource{CPUCores: 8, MemoryBytes: 32 * giB}, Allocatable: model.Resource{CPUCores: 7.9, MemoryBytes: 30 * giB}},
		{Name: "aks-sys-3391", InstanceType: "Standard_D8s_v5", Region: "eastus", Provider: model.ProviderAzure,
			Capacity: model.Resource{CPUCores: 8, MemoryBytes: 32 * giB}, Allocatable: model.Resource{CPUCores: 7.8, MemoryBytes: 30 * giB}},
	}

	m.specs = []podSpec{
		{namespace: "payments", app: "api", node: "ip-10-0-1-21.ec2", replicas: 4, cpuReq: 1.0, memReqGiB: 2, cpuUtil: 0.25, memUtil: 0.45},
		{namespace: "payments", app: "worker", node: "ip-10-0-1-44.ec2", replicas: 3, cpuReq: 0.5, memReqGiB: 1, cpuUtil: 0.85, memUtil: 0.7},
		{namespace: "checkout", app: "frontend", node: "gke-prod-pool-7a2f", replicas: 5, cpuReq: 0.5, memReqGiB: 1, cpuUtil: 0.15, memUtil: 0.3},
		{namespace: "checkout", app: "cart", node: "gke-prod-pool-7a2f", replicas: 2, cpuReq: 0.25, memReqGiB: 0.5, cpuUtil: 0.95, memUtil: 0.9},
		{namespace: "search", app: "indexer", node: "aks-sys-3391", replicas: 2, cpuReq: 2.0, memReqGiB: 4, cpuUtil: 0.35, memUtil: 0.6},
		{namespace: "observability", app: "prometheus", node: "ip-10-0-1-44.ec2", replicas: 1, cpuReq: 1.0, memReqGiB: 4, cpuUtil: 0.55, memUtil: 0.75},
		{namespace: "kube-system", app: "coredns", node: "aks-sys-3391", replicas: 2, cpuReq: 0.1, memReqGiB: 0.17, cpuUtil: 0.4, memUtil: 0.5},
	}
	return m
}

func (m *MockCollector) Name() string { return "mock" }

// Collect returns a fresh ClusterState with jittered instantaneous usage.
func (m *MockCollector) Collect(_ context.Context) (*ClusterState, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	var pods []model.Pod
	for _, s := range m.specs {
		for i := 0; i < s.replicas; i++ {
			pods = append(pods, m.buildPod(s, i))
		}
	}

	// Copy nodes so callers can't mutate our template.
	nodes := make([]model.Node, len(m.nodes))
	copy(nodes, m.nodes)

	return &ClusterState{Nodes: nodes, Pods: pods, Source: "mock"}, nil
}

func (m *MockCollector) buildPod(s podSpec, idx int) model.Pod {
	podName := fmt.Sprintf("%s-%s-%05d", s.app, randSuffix(m.rng), idx)
	key := s.namespace + "/" + s.app

	req := model.Resource{CPUCores: s.cpuReq, MemoryBytes: s.memReqGiB * giB}
	// Limits are typically 2x requests in this synthetic topology.
	lim := model.Resource{CPUCores: s.cpuReq * 2, MemoryBytes: s.memReqGiB * giB * 2}

	base, ok := m.baselines[key]
	if !ok {
		// Build stable percentile baselines from the spec's average utilization.
		avgCPU := s.cpuReq * s.cpuUtil
		avgMem := s.memReqGiB * giB * s.memUtil
		base = model.UsageStats{
			P50: model.Resource{CPUCores: avgCPU * 0.9, MemoryBytes: avgMem * 0.95},
			P95: model.Resource{CPUCores: avgCPU * 1.4, MemoryBytes: avgMem * 1.2},
			P99: model.Resource{CPUCores: avgCPU * 1.7, MemoryBytes: avgMem * 1.3},
			Max: model.Resource{CPUCores: math.Min(avgCPU*2.0, lim.CPUCores), MemoryBytes: math.Min(avgMem*1.5, lim.MemoryBytes)},
		}
		m.baselines[key] = base
	}

	// Jitter the current sample around P50 for a live feel.
	jitter := func(v float64) float64 { return v * (0.85 + 0.3*m.rng.Float64()) }
	current := model.Resource{
		CPUCores:    jitter(base.P50.CPUCores),
		MemoryBytes: jitter(base.P50.MemoryBytes),
	}
	usage := base
	usage.Current = current

	c := model.Container{Name: s.app, Requests: req, Limits: lim, Usage: usage}
	return model.Pod{
		Name:       podName,
		Namespace:  s.namespace,
		NodeName:   s.node,
		Phase:      "Running",
		Containers: []model.Container{c},
		Requests:   req,
		Usage:      current,
	}
}

var suffixRunes = []rune("abcdefghijklmnopqrstuvwxyz0123456789")

func randSuffix(rng *rand.Rand) string {
	b := make([]rune, 5)
	for i := range b {
		b[i] = suffixRunes[rng.Intn(len(suffixRunes))]
	}
	return string(b)
}

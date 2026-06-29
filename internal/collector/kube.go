package collector

import (
	"context"
	"fmt"
	"strings"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"

	"ops-engine/internal/model"
)

// kubeClient wraps a Kubernetes clientset and reads nodes/pods.
type kubeClient struct {
	cs *kubernetes.Clientset
}

// newKubeClient builds a clientset from an explicit kubeconfig path, the
// in-cluster config, or the default kubeconfig (in that order of preference).
func newKubeClient(kubeconfig string) (*kubeClient, error) {
	cfg, err := restConfig(kubeconfig)
	if err != nil {
		return nil, err
	}
	cs, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		return nil, fmt.Errorf("kube clientset: %w", err)
	}
	return &kubeClient{cs: cs}, nil
}

func restConfig(kubeconfig string) (*rest.Config, error) {
	if kubeconfig != "" {
		return clientcmd.BuildConfigFromFlags("", kubeconfig)
	}
	if cfg, err := rest.InClusterConfig(); err == nil {
		return cfg, nil
	}
	// Fall back to the default loading rules (~/.kube/config, $KUBECONFIG).
	rules := clientcmd.NewDefaultClientConfigLoadingRules()
	cc := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(rules, &clientcmd.ConfigOverrides{})
	return cc.ClientConfig()
}

// nodes returns the cluster nodes with provider/instance metadata resolved.
func (k *kubeClient) nodes(ctx context.Context) ([]model.Node, error) {
	list, err := k.cs.CoreV1().Nodes().List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("list nodes: %w", err)
	}
	out := make([]model.Node, 0, len(list.Items))
	for i := range list.Items {
		n := &list.Items[i]
		node := model.Node{
			Name:         n.Name,
			InstanceType: nodeLabel(n, "node.kubernetes.io/instance-type", "beta.kubernetes.io/instance-type"),
			Region:       nodeLabel(n, "topology.kubernetes.io/region", "failure-domain.beta.kubernetes.io/region"),
			Provider:     providerFromID(n.Spec.ProviderID),
			Capacity:     resourceFromList(n.Status.Capacity),
			Allocatable:  resourceFromList(n.Status.Allocatable),
		}
		out = append(out, node)
	}
	return out, nil
}

// pods returns running pods with per-container requests/limits.
func (k *kubeClient) pods(ctx context.Context) ([]model.Pod, error) {
	list, err := k.cs.CoreV1().Pods("").List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("list pods: %w", err)
	}
	out := make([]model.Pod, 0, len(list.Items))
	for i := range list.Items {
		p := &list.Items[i]
		if p.Status.Phase == corev1.PodSucceeded || p.Status.Phase == corev1.PodFailed {
			continue
		}
		var containers []model.Container
		var podReq model.Resource
		for ci := range p.Spec.Containers {
			c := &p.Spec.Containers[ci]
			req := resourceFromList(c.Resources.Requests)
			lim := resourceFromList(c.Resources.Limits)
			podReq.CPUCores += req.CPUCores
			podReq.MemoryBytes += req.MemoryBytes
			containers = append(containers, model.Container{
				Name:     c.Name,
				Requests: req,
				Limits:   lim,
			})
		}
		out = append(out, model.Pod{
			Name:       p.Name,
			Namespace:  p.Namespace,
			NodeName:   p.Spec.NodeName,
			Phase:      string(p.Status.Phase),
			Containers: containers,
			Requests:   podReq,
		})
	}
	return out, nil
}

func nodeLabel(n *corev1.Node, keys ...string) string {
	for _, key := range keys {
		if v, ok := n.Labels[key]; ok && v != "" {
			return v
		}
	}
	return ""
}

func providerFromID(providerID string) model.CloudProvider {
	switch {
	case strings.HasPrefix(providerID, "aws://"):
		return model.ProviderAWS
	case strings.HasPrefix(providerID, "gce://"):
		return model.ProviderGCP
	case strings.HasPrefix(providerID, "azure://"):
		return model.ProviderAzure
	default:
		return model.ProviderUnknown
	}
}

// resourceFromList converts a Kubernetes ResourceList into our Resource type.
func resourceFromList(rl corev1.ResourceList) model.Resource {
	var r model.Resource
	if cpu, ok := rl[corev1.ResourceCPU]; ok {
		r.CPUCores = float64(cpu.MilliValue()) / 1000.0
	}
	if mem, ok := rl[corev1.ResourceMemory]; ok {
		r.MemoryBytes = float64(mem.Value())
	}
	return r
}

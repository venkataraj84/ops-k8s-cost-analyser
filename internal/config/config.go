// Package config loads runtime configuration from environment variables and
// flags, with sane defaults so the tool runs out of the box with mock data.
package config

import (
	"os"
	"strconv"
	"time"
)

// Config is the fully-resolved runtime configuration.
type Config struct {
	// HTTP listen address for the API + WebSocket + static UI.
	ListenAddr string

	// ClusterName is the tenant identifier for everything this instance
	// collects. In a multi-tenant deployment each cluster runs its own
	// API+agent with a distinct ClusterName, all writing to a shared MongoDB.
	ClusterName string

	// Mongo holds persistence settings. When MongoURI is empty the engine runs
	// in-memory only (single tenant, no cross-cluster visibility).
	MongoURI string
	MongoDB  string

	// MigrateOnly runs database migrations and exits (used by the Helm hook Job
	// and CI). Requires MongoURI.
	MigrateOnly bool

	// Kubeconfig path (empty -> in-cluster config, then default kubeconfig).
	Kubeconfig string

	// PrometheusURL enables the Prometheus collector when set.
	PrometheusURL string

	// MockData forces the synthetic data generator (also used as a fallback
	// when the cluster/Prometheus are unreachable).
	MockData bool

	// Refresh intervals.
	ClusterInterval time.Duration
	CloudInterval   time.Duration

	// RecommendationWindow is the lookback for usage percentiles.
	RecommendationWindow time.Duration

	// Cost model knobs.
	CPUCostWeight float64 // share of node cost attributed to CPU (0..1)
	HeadroomPct   float64 // headroom added on top of P95/P99 for suggested max

	// Cloud provider toggles. Empty creds -> provider reports not_configured.
	AWS   AWSConfig
	GCP   GCPConfig
	Azure AzureConfig
}

// AWSConfig holds AWS Cost Explorer settings (credentials come from the
// standard AWS SDK credential chain).
type AWSConfig struct {
	Enabled bool
	Region  string
}

// GCPConfig holds GCP Cloud Billing settings. Actual spend is read from the
// standard BigQuery billing export, so a fully-qualified export table is needed.
type GCPConfig struct {
	Enabled        bool
	BillingAccount string // e.g. "billingAccounts/XXXXXX-XXXXXX-XXXXXX"
	ProjectID      string
	// BigQueryTable is the billing export table, e.g.
	// "my-proj.billing.gcp_billing_export_v1_0123AB_4567CD_89EF01".
	BigQueryTable string
}

// AzureConfig holds Azure Cost Management settings.
type AzureConfig struct {
	Enabled        bool
	SubscriptionID string
}

// Load resolves configuration from the environment.
func Load() Config {
	c := Config{
		ListenAddr:           env("OPS_LISTEN_ADDR", ":8080"),
		ClusterName:          env("OPS_CLUSTER_NAME", "default"),
		MongoURI:             env("OPS_MONGO_URI", ""),
		MongoDB:              env("OPS_MONGO_DB", "ops_engine"),
		MigrateOnly:          envBool("OPS_MIGRATE_ONLY", false),
		Kubeconfig:           env("OPS_KUBECONFIG", ""),
		PrometheusURL:        env("OPS_PROMETHEUS_URL", ""),
		MockData:             envBool("OPS_MOCK_DATA", false),
		ClusterInterval:      envDuration("OPS_CLUSTER_INTERVAL", 15*time.Second),
		CloudInterval:        envDuration("OPS_CLOUD_INTERVAL", time.Hour),
		RecommendationWindow: envDuration("OPS_REC_WINDOW", 7*24*time.Hour),
		CPUCostWeight:        envFloat("OPS_CPU_COST_WEIGHT", 0.5),
		HeadroomPct:          envFloat("OPS_HEADROOM_PCT", 0.20),
		AWS: AWSConfig{
			Enabled: envBool("OPS_AWS_ENABLED", false),
			Region:  env("OPS_AWS_REGION", "us-east-1"),
		},
		GCP: GCPConfig{
			Enabled:        envBool("OPS_GCP_ENABLED", false),
			BillingAccount: env("OPS_GCP_BILLING_ACCOUNT", ""),
			ProjectID:      env("OPS_GCP_PROJECT_ID", ""),
			BigQueryTable:  env("OPS_GCP_BIGQUERY_TABLE", ""),
		},
		Azure: AzureConfig{
			Enabled:        envBool("OPS_AZURE_ENABLED", false),
			SubscriptionID: env("OPS_AZURE_SUBSCRIPTION_ID", ""),
		},
	}
	return c
}

func env(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return def
}

func envBool(key string, def bool) bool {
	if v, ok := os.LookupEnv(key); ok {
		if b, err := strconv.ParseBool(v); err == nil {
			return b
		}
	}
	return def
}

func envFloat(key string, def float64) float64 {
	if v, ok := os.LookupEnv(key); ok {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			return f
		}
	}
	return def
}

func envDuration(key string, def time.Duration) time.Duration {
	if v, ok := os.LookupEnv(key); ok {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
	}
	return def
}

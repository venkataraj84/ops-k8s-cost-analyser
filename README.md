# ops-engine — Kubernetes Multi-Cloud Cost Engine

A **multi-tenant**, MongoDB-backed cost engine that continuously monitors
Kubernetes resources, attributes real cost down to every pod / namespace, blends
in live billing from **AWS, GCP and Azure**, and generates **min/max right-sizing
recommendations** — served to a decoupled React dashboard with near-zero read
latency.

```
 per cluster (tenant):
   Kubernetes API  ┐
   Prometheus      ├─► [ API+agent ] ─► cost + recommend ─► [ atomic Snapshot ] ─┬─► REST + WebSocket
   AWS/GCP/Azure   ┘     (local tenant, lock-free reads)                         └─► MongoDB (keyed by cluster)
                                                                                          ▲
   other clusters' API+agent ─────────────────────────────────────────────────────────────┘
                                                                                          │
                                                              UI image (nginx) ─► reads ALL tenants via any API
```

## Architecture

- **Multi-tenant by cluster name.** Each Kubernetes cluster runs its own
  `ops-engine-api` (API + agent) with a unique `OPS_CLUSTER_NAME`. All instances
  write snapshots to a **shared MongoDB**, keyed by cluster name — the tenant id.
- **Decoupled API and UI** ship as **separate images**
  ([Dockerfile.api](Dockerfile.api), [Dockerfile.ui](Dockerfile.ui)). The UI
  (nginx) serves the SPA and proxies `/api` + `/ws` to the API.
- **Low latency preserved.** Each API serves its *own* cluster from the in-memory
  atomic snapshot (lock-free); other tenants are read from MongoDB. The UI's
  cluster selector switches tenants live.
- **Kubernetes visibility.** A "Cluster details" view exposes the node inventory:
  instance type, region, provider, capacity/allocatable, per-node cost and price
  source.

## Why it's fast ("no latency")

Reads never touch Prometheus or cloud APIs. Background collectors refresh on a
timer, build an **immutable snapshot**, and publish it via an
`atomic.Pointer` swap. Every API request and WebSocket push is a single
lock-free load of pre-computed data — O(1), no mutex contention, no blocking I/O
on the request path. See [`internal/store/store.go`](internal/store/store.go).

## Features

- **Continuous monitoring agent** — fast cluster loop (15s) + slow cloud-billing
  loop (1h) running independently.
- **Cost attribution** — node price split across CPU/memory, allocated to pods by
  `max(request, usage)`, rolled up to namespaces and the cluster, with
  idle/unallocated cost surfaced.
- **Right-sizing recommendations** — min (request) and max (limit) suggestions
  from usage percentiles (P50/P95/P99), with over/under-provisioning flags and
  projected monthly savings.
- **Multi-cloud billing** — AWS Cost Explorer, GCP BigQuery billing export, Azure
  Cost Management. Unconfigured providers degrade gracefully to `not_configured`.
- **Live React dashboard** — overview, per-namespace and per-pod tables,
  recommendations, multi-cloud spend, streaming over WebSocket.
- **Works out of the box** — falls back to a realistic mock cluster when no
  cluster/Prometheus is reachable.

## Quick start

```bash
# Build the UI + binary and run against mock data
make run
# open http://localhost:8080
```

Or run the backend and UI separately for development:

```bash
# Terminal 1 — Go backend (API + WebSocket on :8080, mock data)
make dev

# Terminal 2 — Vite dev server on :5173 (proxies /api and /ws to :8080)
cd web && npm install && npm run dev
```

## Connecting to a real cluster

The engine auto-detects a kubeconfig / in-cluster config. Point it at Prometheus
to get live usage and percentile-based recommendations:

```bash
export OPS_PROMETHEUS_URL=http://localhost:9090
go run ./cmd/server
```

If the cluster probe fails it logs the reason and falls back to mock data.

## Cloud cost providers

All three are off by default. Enable the ones you use; credentials are read from
each cloud's standard SDK credential chain.

| Provider | Enable | Extra config | Credentials |
|----------|--------|--------------|-------------|
| AWS | `OPS_AWS_ENABLED=true` | `OPS_AWS_REGION` | AWS SDK chain (env, profile, IRSA) — needs Cost Explorer access |
| GCP | `OPS_GCP_ENABLED=true` | `OPS_GCP_PROJECT_ID`, `OPS_GCP_BIGQUERY_TABLE` | Application Default Credentials — needs BigQuery read on the billing export |
| Azure | `OPS_AZURE_ENABLED=true` | `OPS_AZURE_SUBSCRIPTION_ID` | `DefaultAzureCredential` — needs Cost Management Reader |

## Configuration

All configuration is via environment variables (defaults in parentheses):

| Variable | Default | Description |
|----------|---------|-------------|
| `OPS_LISTEN_ADDR` | `:8080` | HTTP listen address |
| `OPS_CLUSTER_NAME` | `default` | tenant identity for this instance |
| `OPS_MONGO_URI` | _(none)_ | MongoDB connection string; empty = single-tenant in-memory |
| `OPS_MONGO_DB` | `ops_engine` | MongoDB database name |
| `OPS_KUBECONFIG` | _(auto)_ | kubeconfig path; empty = in-cluster then default |
| `OPS_PROMETHEUS_URL` | _(none)_ | enables the Prometheus usage collector |
| `OPS_MOCK_DATA` | `false` | force the synthetic data generator |
| `OPS_CLUSTER_INTERVAL` | `15s` | cluster refresh cadence |
| `OPS_CLOUD_INTERVAL` | `1h` | cloud billing refresh cadence |
| `OPS_REC_WINDOW` | `168h` | lookback window for usage percentiles |
| `OPS_CPU_COST_WEIGHT` | `0.5` | share of node cost attributed to CPU |
| `OPS_HEADROOM_PCT` | `0.20` | headroom added to P99 for the suggested limit |
| `OPS_UI_DIR` | `web/dist` | directory of the built UI to serve |

## API

All data endpoints accept a `?cluster=<name>` query param to select the tenant
(defaults to this instance's local cluster).

| Endpoint | Description |
|----------|-------------|
| `GET /api/v1/clusters` | list of tenants (clusters) + summaries |
| `GET /api/v1/summary` | cluster totals + namespaces + clouds |
| `GET /api/v1/pods` | per-pod cost and usage |
| `GET /api/v1/nodes` | node inventory (Kubernetes details) |
| `GET /api/v1/namespaces` | per-namespace rollup |
| `GET /api/v1/recommendations` | min/max suggestions + savings |
| `GET /api/v1/clouds` | per-provider spend + status |
| `GET /api/v1/trend` | cost history for trends (MongoDB) |
| `GET /api/v1/snapshot` | the full snapshot |
| `GET /ws` | WebSocket live snapshot stream (per `?cluster=`) |
| `GET /healthz` | liveness/readiness |

## MongoDB & multi-tenancy

Set `OPS_MONGO_URI` to enable persistence and cross-cluster visibility. Run a
local MongoDB for testing:

```bash
make mongo   # docker run mongo:7 on :27017
OPS_MONGO_URI=mongodb://localhost:27017 OPS_CLUSTER_NAME=prod-us-east go run ./cmd/server
# start a second instance with a different OPS_CLUSTER_NAME to see two tenants
```

The UI's cluster selector lists every tenant from `/api/v1/clusters`; switching
streams that tenant's data (local = in-memory, remote = MongoDB).

### Migrations

MongoDB schema (collections + indexes) is managed by versioned migration files
in [`internal/migrate`](internal/migrate) (`0001_init_latest`, `0002_init_history`),
tracked in the `schema_migrations` collection. They run automatically when the
API connects to MongoDB, and can also be run explicitly:

```bash
make migrate          # apply pending migrations
make migrate-status   # show applied/pending
# or, against a specific database:
OPS_MONGO_URI=mongodb://host:27017 OPS_MONGO_DB=ops_engine go run ./cmd/migrate
```

In Helm, an external MongoDB gets a `pre-install`/`pre-upgrade` hook Job (the API
image in `OPS_MIGRATE_ONLY=true` mode); with an in-cluster dev MongoDB,
migrations run on API startup. Add a new migration by dropping a
`000N_*.go` file in `internal/migrate` that calls `Register(...)`.

## Deploy with Helm

The chart builds two deployments (API + UI), RBAC, and an optional in-cluster
MongoDB, with per-environment values files.

```bash
# Build the two images
make docker            # ops-engine-api:latest + ops-engine-ui:latest

# Dev: mock data + in-cluster MongoDB (no real cluster/creds needed)
make helm-dev

# Staging / Production (edit the values files for your registry, Mongo, clouds)
make helm-staging
make helm-prod

# Open the dashboard
kubectl -n ops-engine port-forward svc/dev-ops-engine-ui 80:80
```

Per-environment config lives in
[`deploy/helm/ops-engine/values-{dev,staging,prod}.yaml`](deploy/helm/ops-engine).
Cloud credentials should be provided via a Secret referenced in `api.envFrom`
(see `values-prod.yaml`), not inline.

## Project layout

```
cmd/server          entrypoint
cmd/migrate         standalone migration runner (apply / status)
internal/model      shared domain types (incl. tenant types)
internal/store      lock-free atomic snapshot store + pub/sub (local tenant)
internal/mongostore MongoDB persistence: per-tenant latest + history
internal/migrate    versioned MongoDB migrations + runner
internal/config     env-based configuration
internal/collector  kubernetes + prometheus collectors (and mock)
internal/pricing    node pricing with static fallback table
internal/cost       cost allocation engine
internal/recommend  min/max right-sizing recommender
internal/cloud      AWS / GCP / Azure cost providers
internal/agent      the continuous monitoring loop (persists to MongoDB)
internal/api        REST + WebSocket, tenant resolution
web/                React + TypeScript (Vite) dashboard (cluster selector)
Dockerfile.api      API + agent image
Dockerfile.ui       nginx image serving the SPA + proxy
deploy/helm/        Helm chart with per-env values
deploy/nginx/       nginx template for the UI image
```

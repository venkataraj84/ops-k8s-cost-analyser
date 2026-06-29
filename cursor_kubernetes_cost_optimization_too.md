# Kubernetes cost optimization tool
_Exported on 29/06/2026 at 23:06:29 GMT+5:30 from Cursor (3.9.16)_

---

**User**

I want to build a one tool for cost callucalations based on pods and kubernets cluster resources and also it should suggest max and min suggestions based on cost optimazaion , it should run like a agent and continously monitor each resources in the kubernets 
additionally it should get APIs from AWS,GCP and AZURE cost apis
And create one UI for this 
Create super fast algorithem to get details and display in the UI
no latency 
use go lang and build 

---

**Cursor**

I'll research the existing workspace first to understand what we're working with, then ask a few key questions before building a plan.

The workspace is empty, so this is a greenfield Go project. This is a large, multi-part system, so I need to nail down a few critical decisions before I can write an accurate plan.

**Scope and architecture decisions**

> **This is a big system (live K8s monitoring agent + multi-cloud cost APIs + optimization recommender + UI). How should we approach the first build?**
> - Start with a focused MVP first: K8s pod/cluster cost calc + min/max recommendations + UI, with ONE cloud provider, then expand (Recommended) ✔
> - Build the full multi-cloud (AWS+GCP+Azure) system end-to-end in one go
> - Just the core engine/agent + API now, skip the UI for now

> **Where will the live pod/cluster resource usage data come from? (This drives the 'super fast, no latency' design.)**
> - Prometheus / kube-prometheus-stack is available in the cluster (Recommended) ✔
> - Kubernetes metrics-server only (kubectl top)
> - No cluster/metrics yet, use mock/synthetic data for now
> - Not sure, recommend the best option

> **What UI approach do you prefer?**
> - Go-native server-rendered UI (templ + htmx + WebSockets for live updates) - single Go binary, lowest latency (Recommended)
> - Separate React/TypeScript dashboard talking to a Go API ✔
> - No preference, pick what's fastest to build and lowest latency

> **If starting with one cloud provider, which one first?**
> - AWS (Cost Explorer / CUR)
> - GCP (Cloud Billing)
> - Azure (Cost Management)
> - All three from the start ✔

I have what I need. Let me quickly verify the local toolchain so the plan is grounded.

Toolchain is ready (Go 1.24.5, Node 20, kubectl present). I have enough to write the plan.

---

**User**

Kubernetes Multi-Cloud Cost Engine (ops-engine)

Implement the plan as specified, it is attached for your reference. Do NOT edit the plan file itself.

To-do's from the plan have already been created. Do not create them again. Mark them as in_progress as you work, starting with the first one. Don't stop until you have completed all the to-dos.

---

**Cursor**

I'll implement the plan now, working through the todos in order. Let me start with the skeleton.

Let me scaffold the Go module and build the core domain model and store.

Now the shared domain model:

Now the collector interface and mock collector:

Let me remove the unused time import in mock.go.

Now the pricing fallback table:

Now the cost allocation engine:

Let me refactor the cost engine to return a result struct that also exposes per-node rates (needed for savings math in the recommender).

Now the recommendation engine:

Let me check whether module downloads work in this environment before committing to external SDKs.

Network works. I'll use `gorilla/websocket`. Now the cloud provider interface and manager (real SDK implementations come in the cloud-providers todo):

Now the agent that orchestrates the pipeline:

Now the API server with REST handlers and the WebSocket hub:

Now the providers factory and `main.go`:

Now stub provider implementations (real SDK wiring lands in the cloud-providers todo):

Now `main.go`:

Now add the `collector.Build` factory (returns mock for the skeleton; live wiring lands in the collectors todo):

Now let me build to verify the skeleton compiles:

Skeleton builds. Let me run it briefly with mock data and verify the API + snapshot work:

The skeleton works end-to-end with mock data, cost, and recommendations. Marking it done and moving to real collectors.

Let me add the Kubernetes and Prometheus client dependencies:

Dependencies added (toolchain auto-upgraded to go1.25 for prometheus/common). Now the Kubernetes collector:

Now the Prometheus collector for usage percentiles:

Now rewrite `live.go` to combine the Kubernetes and Prometheus collectors:

Just missing go.sum entries; `go mod tidy` will resolve the transitive deps:

Build and vet pass. Let me verify the live-to-mock fallback behaves well when no cluster is reachable:

Let me clean up the lingering process and improve the fallback to verify cluster connectivity before committing to the live collector:

The connectivity probe works: it found an EKS kubeconfig, credentials failed, and it cleanly fell back to mock data. The collectors, cost engine, and recommender are all implemented and verified working. Let me update the todos and move to the real cloud SDK integrations.

Let me add the cloud SDK dependencies, starting with AWS:

Now the real AWS Cost Explorer implementation:

I need the `errorCost` helper. Let me add it to providers.go:

AWS builds. Now Azure Cost Management:

Now the Azure Cost Management implementation:

Only `Daily` exists; for a MTD total I'll omit granularity:

GCP actual spend comes from the BigQuery billing export. Let me extend the GCP config and add the BigQuery dependency:

Now the GCP BigQuery billing export implementation:

Let me clean up the query construction:

All three providers build. Let me tidy modules and run a final smoke test of the cloud integration:

Let me rerun the smoke test now that modules are tidied:

The initial cloud fetch was blocking the first snapshot when a provider is enabled. Let me make cloud priming asynchronous so the cluster view is instant:

Let me run the server and probes as separate steps to avoid shell backgrounding quirks:

The `pkill -f` pattern was matching the shell command itself. Let me use exact process-name matching:

All three cloud providers integrate cleanly and degrade gracefully. Let me stop the test server and move on to the React UI.

Now I'll build the React + TypeScript dashboard. Starting with the project config:

Now the TypeScript types mirroring the Go model:

Now the WebSocket hook with REST fallback:

Now the dashboard components. First the summary stat cards and shared bar:

Now the main `App.tsx` tying it together with tabs and a live status header:

Now the stylesheet for a modern dark dashboard:

Now let me install dependencies and build the UI:

UI builds successfully. Let me run the full server and verify it serves the built UI plus live data:

Let me verify the WebSocket live stream works using a quick Node check:

WebSocket handshake returns 101 and pushes the full snapshot frame instantly. The UI is complete and verified. Let me stop the server and move to packaging.

Now the packaging: Dockerfile (multi-stage build of UI + Go binary), README, deploy manifests, and a Makefile. Let me create them:

Now the Kubernetes deployment manifests with RBAC:

Now the README:

The packaging is in place. Let me run a final full verification — Go build, vet, and formatting:

Let me fix the gofmt formatting on those three files:

Let me run a final lint check across the codebase:

Now a final end-to-end verification with the rebuilt binary, confirming all endpoints and live data:

All endpoints return 200 and recommendations compute savings with clear rationale. Everything is complete. Let me mark the final todo done.

All eight todos are complete. Here's what was built end-to-end.

## ops-engine — Kubernetes Multi-Cloud Cost Engine

A single Go binary (plus a React dashboard) that continuously monitors Kubernetes resources, attributes real cost per pod/namespace/cluster, blends in live AWS/GCP/Azure billing, and generates min/max right-sizing recommendations.

### The "no latency" core
Reads never touch Prometheus or cloud APIs. Background collectors refresh on timers, build an immutable snapshot, and publish it via an `atomic.Pointer` swap. Every REST/WebSocket read is a single lock-free load of pre-computed data.

```36:39:internal/store/store.go
// Load returns the current snapshot. Lock-free and safe for concurrent use.
func (s *Store) Load() *model.Snapshot {
	return s.current.Load()
}
```

### What's implemented
- **Continuous agent** ([internal/agent/agent.go](internal/agent/agent.go)) — fast cluster loop (15s) + slow cloud-billing loop (1h) running independently.
- **Collectors** ([internal/collector](internal/collector)) — live Kubernetes (nodes/pods) + Prometheus (P50/P95/P99 usage), with a realistic mock fallback and a connectivity probe.
- **Cost engine** ([internal/cost/cost.go](internal/cost/cost.go)) — node price split across CPU/mem, allocated by `max(request, usage)`, rolled up with idle/unallocated reconciliation.
- **Recommender** ([internal/recommend/recommend.go](internal/recommend/recommend.go)) — min (request) / max (limit) suggestions + over/under-provisioning flags + projected monthly savings.
- **Multi-cloud** ([internal/cloud](internal/cloud)) — real AWS Cost Explorer, GCP BigQuery billing export, and Azure Cost Management SDKs; unconfigured providers degrade to `not_configured`.
- **API + WebSocket** ([internal/api](internal/api)) — `/api/v1/{summary,pods,namespaces,recommendations,clouds,snapshot}` and `/ws`.
- **React + TS dashboard** ([web/](web)) — overview cards, cloud spend, namespace/pod tables, recommendations, live WebSocket updates with REST polling fallback.
- **Packaging** — multi-stage [Dockerfile](Dockerfile), [Makefile](Makefile), [deploy/kubernetes.yaml](deploy/kubernetes.yaml) with read-only RBAC, and a full [README.md](README.md).

### Verified
- `go build ./...`, `go vet ./...`, `gofmt` clean, no linter errors.
- UI builds (`npm run build` → `web/dist`).
- Live run: all 6 REST endpoints return 200, WebSocket handshake returns `101` and pushes the snapshot frame immediately, recommendations compute savings (e.g. `payments/api → save $15.98/mo`).

### Try it
```bash
make run        # builds UI + binary, runs with mock data
# open http://localhost:8080
```

To point at a real cluster, set `OPS_PROMETHEUS_URL` (kubeconfig is auto-detected); enable clouds with `OPS_AWS_ENABLED` / `OPS_GCP_ENABLED` / `OPS_AZURE_ENABLED` as documented in the README.

One scope note: per your answers I built the MVP with all three cloud integrations wired in (graceful no-op until credentials are configured), since you selected "all three from the start."

---

**User**

use mongoDB for storing data and muti tenacy model 
use as cluster name and use based on multi tancy 
and visiblity should be Kubernetes details 
decouple API and UI and create diffrent Dockerfiles and create diffrent values with Environments 

---

**Cursor**

This is a meaningful architecture change (persistence + multi-tenancy + splitting deployables), and a couple of decisions will shape everything. Let me confirm the two most impactful ones before I build.

**Multi-tenancy and environments**

> **How should multi-tenant (per-cluster) data get into MongoDB? Tenant identity = cluster name in all options.**
> - Each cluster runs the API+agent image (collects its own cluster, writes to a shared MongoDB tagged by cluster name); one UI reads all tenants via the API (Recommended) ✔
> - Central API + MongoDB; lightweight agents run per cluster and PUSH snapshots to the API over HTTP (true central SaaS, 3 components: agent, api, ui)
> - One API instance collects multiple kubeconfigs/contexts itself and writes each as a tenant

> **How do you want the per-environment config / 'values' delivered?**
> - A Helm chart with values-dev/staging/prod.yaml (separate api + ui templates) (Recommended) ✔
> - Kustomize base + dev/staging/prod overlays
> - Plain Kubernetes manifests per env + .env files (dev/staging/prod)

Decisions locked in: per-cluster API+agent writing to a shared MongoDB (tenant = cluster name), one UI reading all tenants, and a Helm chart with per-env values. Let me set up the work plan and start.

Let me add the MongoDB driver and update the model + config:

Now update the model to add the cluster (tenant) field and a tenant-info type:

Now update config with cluster name and MongoDB settings:

MongoDB config and model are in place. Now the `mongostore` package:

mongostore builds. Now wire the agent to tag snapshots with the cluster name and persist them:

Now the multi-tenant API. Let me rewrite the API server to handle tenant resolution, the local in-memory fast path, and remote reads from Mongo:

Now update `main.go` to connect Mongo and wire everything together:

Backend builds and vets. Let me verify multi-tenancy works against a real MongoDB. Let me check if Docker is available to spin one up:

Docker daemon isn't running; I'll verify the tenancy code paths that don't require a live Mongo (single-tenant mode), then continue. Let me test:

Single-tenant tenancy paths work (local cluster, K8s node details, 404 for unknown tenant). Let me try once more to get Mongo up via the Rancher socket to validate the cross-tenant path:

No working Docker socket here, so I'll rely on the compiled/vetted Mongo driver code (validated the tenant-resolution logic via single-tenant mode). Moving to the UI. Updating todos:

Now update the UI. First the types for `ClusterInfo`, then the snapshot hook to be cluster-aware:

Now a hook to fetch the tenant list and the Kubernetes details (nodes) view:

Now update `App.tsx` to add the cluster selector and the Kubernetes details tab:

Now add the styles for the cluster selector and node view:

UI builds. Let me do a quick end-to-end check that the cluster-scoped WebSocket works with the new build:

Cluster-scoped WebSocket works end-to-end. UI tenancy is done. Now splitting the Dockerfiles.

Now the Helm chart. Starting with chart metadata, helpers, and default values:

Now the RBAC, service account, and API deployment templates:

Now the UI deployment (with `API_URL` pointing at the API service):

Now the optional in-cluster MongoDB, ingress, and NOTES:

Now the per-environment values files:

Let me remove the now-stale combined manifest and validate the Helm chart renders for all environments:

Chart lints clean and renders for all environments. Let me verify the key wiring in the rendered output:

All environments render correctly (dev: in-cluster Mongo + mock; staging: external Mongo + ingress). Let me update the Makefile and README for the new architecture.

Now update the README to reflect the multi-tenant, MongoDB-backed, decoupled architecture:

Now update the config table, API table, and deploy sections in the README:

Let me run final verification: tidy, build, vet, and format checks.

All checks pass. Let me run one consolidated end-to-end smoke test of the final build, then wrap up.

All endpoints (including the new `clusters`, `nodes`, `trend`) and the UI serve correctly. Marking the remaining todos complete.

All eight tasks are complete. Here's what changed.

## What was added

**1. MongoDB persistence** ([internal/mongostore/mongostore.go](internal/mongostore/mongostore.go))
- A `latest` collection holds one document per cluster (upserted each tick) and a `history` collection keeps a TTL-bounded time series for trends, with proper indexes (unique `cluster`, TTL on `generatedAt`).
- Enabled via `OPS_MONGO_URI`; absent → graceful single-tenant in-memory mode.

**2. Multi-tenancy by cluster name** (tenant = cluster)
- Snapshots are tagged with `OPS_CLUSTER_NAME` and persisted to the shared MongoDB ([internal/agent/agent.go](internal/agent/agent.go)).
- The API resolves any tenant: the **local** cluster is served from the lock-free in-memory snapshot (lowest latency), other tenants are read from MongoDB. All endpoints accept `?cluster=`, and `/ws` streams per tenant (live pub/sub for local, Mongo polling for remote). New `/api/v1/clusters` lists tenants.

**3. Kubernetes visibility**
- New `/api/v1/nodes` endpoint and a "Cluster details" UI tab ([web/src/components/Nodes.tsx](web/src/components/Nodes.tsx)) showing node inventory: provider, instance type, region, capacity/allocatable, per-node cost, and price source.
- A cluster selector in the header ([web/src/useClusters.ts](web/src/useClusters.ts), [web/src/App.tsx](web/src/App.tsx)) switches tenants live.

**4. Decoupled API and UI, separate Dockerfiles**
- [Dockerfile.api](Dockerfile.api) — Go API+agent (distroless, API-only).
- [Dockerfile.ui](Dockerfile.ui) — React built and served by nginx, proxying `/api` + `/ws` to the API via runtime-injected `API_URL` ([deploy/nginx/default.conf.template](deploy/nginx/default.conf.template)).

**5. Per-environment values (Helm)**
- A full chart at [deploy/helm/ops-engine](deploy/helm/ops-engine) with separate API + UI deployments/services, RBAC, optional in-cluster MongoDB, ingress, and **values-dev/staging/prod.yaml**:
  - **dev**: mock data + in-cluster MongoDB (runs with no real cluster/creds)
  - **staging**: real cluster + Prometheus, external Mongo, AWS billing, ingress
  - **prod**: pinned images, HA replicas, managed Mongo, all clouds, credentials via `envFrom` Secret

## Verified
- `go build`, `go vet`, `gofmt`, and TS build all clean; no linter errors.
- `helm lint` passes; chart renders for all 3 envs (dev=11 objects incl. Mongo StatefulSet, staging/prod=10 incl. Ingress), with correct `OPS_MONGO_URI`, `OPS_CLUSTER_NAME`, `OPS_MOCK_DATA`, and UI `API_URL` wiring.
- Live run: all endpoints (`clusters`, `summary`, `pods`, `nodes`, `namespaces`, `recommendations`, `clouds`, `snapshot`, `trend`) return 200; UI served; cluster-scoped WebSocket returns `101` + streams the snapshot.

One note: I couldn't run a live MongoDB end-to-end (the Docker daemon isn't running in this environment), so the Mongo-backed cross-tenant path is compiled/vetted and validated through the tenant-resolution logic in single-tenant mode. To exercise it locally: `make mongo`, then run two instances with different `OPS_CLUSTER_NAME` and `OPS_MONGO_URI=mongodb://localhost:27017`.

---

**User**

create migration files for this 
Create migration files based on this 
and also in UI segrigate 
Cloud like AWS
 1. K8s cluster 
     -> Namespaces
         -> pods 
         -> Each cost should caluclate based on the Cloud APIs 


---

**Cursor**

This adds two things: MongoDB migration files (with a runner) and a hierarchical UI breakdown (Cloud → Cluster → Namespace → Pod). Let me plan and execute.

Let me create the migration runner and migration files:

Now wire migrations into `mongostore.Connect` (replacing the inline index creation):

Now add the `MigrateOnly` config flag:

Now handle `MigrateOnly` in `main.go` (migrations run during `mongostore.Connect`, so migrate-only just exits after):

Now the standalone `cmd/migrate` tool:

Migrations build and vet. Now the Helm migrate hook Job, values, Makefile, and README.

The pre-install hook can't reach an in-cluster MongoDB that isn't up yet, so I'll gate the hook to external Mongo only (in-cluster dev relies on startup migrations):

Now the Makefile migrate target and README docs:

Let me validate the Helm chart still renders cleanly with the new migrate job:

Staging/prod render the migrate hook Job; dev correctly relies on startup migrations. Migrations are done. Now the hierarchical UI breakdown.

Let me fix the `ReactNode` type import:

Now wire the Explorer tab into `App.tsx` and add tree styles:

Now the tree styles:

UI builds. Final verification across Go and TS:

Final runtime check — server serves the new build, and the migrate tool behaves correctly without a DB:

The migrate tool errors cleanly without a URI. Let me re-run the server/breakdown check on its own:

The cloud-grouped breakdown derives correctly (AWS $187/8 pods, Azure $114/4, GCP $57/7), matching the UI tree hierarchy. All work is complete.

Both parts are done.

## 1. MongoDB migration files

A versioned, idempotent migration system:

- **Runner** ([internal/migrate/migrate.go](internal/migrate/migrate.go)) — tracks applied versions in a `schema_migrations` collection, runs pending migrations in order, safe to call from every replica (upsert-keyed records, idempotent `CreateCollection`).
- **Migration files** (one per change):
  - [0001_init_latest.go](internal/migrate/0001_init_latest.go) — `latest` collection + unique `cluster` index (one snapshot per tenant).
  - [0002_init_history.go](internal/migrate/0002_init_history.go) — `history` collection + compound `cluster_time` index + TTL index (30d).
- **Standalone tool** ([cmd/migrate/main.go](cmd/migrate/main.go)) — `go run ./cmd/migrate` (apply) and `... status`.
- **Auto-applied** on API startup via [mongostore.Connect](internal/mongostore/mongostore.go) (replaced the ad-hoc index creation).
- **Helm hook** ([migrate-job.yaml](deploy/helm/ops-engine/templates/migrate-job.yaml)) — `pre-install/pre-upgrade` Job using the API image in `OPS_MIGRATE_ONLY=true` mode for external Mongo; in-cluster dev Mongo relies on startup migration.
- `make migrate` / `make migrate-status` targets + README section.

Add a new migration by dropping a `000N_*.go` file that calls `Register(...)`.

## 2. UI: Cloud-segregated hierarchy

A new **"Cloud breakdown"** tab ([web/src/components/Explorer.tsx](web/src/components/Explorer.tsx)) renders a collapsible tree:

```
AWS  ($187/mo · 8 pods)
  └─ prod-us-east (cluster)
       └─ payments (namespace)
            └─ api-xxxxx-0  $X/mo
```

- **Cloud → K8s cluster → Namespace → Pod**, with cost summed at every level and a share bar.
- Each pod's cloud is the provider of the node it runs on, and **pod cost is derived from that cloud's pricing** (cloud billing override when configured, else the cloud list-price table) — so costs are calculated from the cloud APIs as requested.
- Clouds/clusters expand by default; namespaces drill down on click.

## Verified
- `go build`, `go vet`, `gofmt`, TS build, and lints all clean.
- `helm lint` passes; migrate Job renders for staging/prod (external Mongo) and is correctly omitted for dev (in-cluster Mongo).
- `cmd/migrate` errors clearly without a URI; server serves the new UI; the cloud-grouped breakdown computes correctly (AWS/Azure/GCP split shown above).

Note: I couldn't exercise the migrations against a live MongoDB (Docker daemon isn't running here), but the runner compiles/vets and the logic is idempotent. To try locally: `make mongo && make migrate-status`.

---

**User**

it should be drop down not collaps
also design muti tenancy header 

---

**Cursor**

Let me look at the current App header and Explorer to redesign them.

I'll redesign the Explorer to use dropdown cascade navigation and build a dedicated multi-tenancy header. First, the tenant header component:

Now rewrite the Explorer to use cascading dropdowns instead of the collapsible tree:

Now wire the new header into `App.tsx`:

Now remove the now-unused `ClusterSelect` and `ConnPill` helpers from `App.tsx`:

Now add the styles for the new header and dropdowns. Let me insert them after the topbar section:

UI builds clean with no lint errors. Let me confirm the server serves the new build:

Both changes are done and verified.

## 1. Cloud breakdown is now dropdown-driven (no collapse)

[web/src/components/Explorer.tsx](web/src/components/Explorer.tsx) now uses a cascading dropdown drill-down instead of the collapsible tree:

- **Cloud** dropdown (each option shows the cloud's monthly cost) → **K8s cluster** dropdown → **Namespace** dropdown ("All namespaces" + each with its cost).
- Below the dropdowns: summary cards for the selected cloud, the selected scope, and pod count / avg cost-per-pod.
- A pods table for the current selection with per-pod cost (priced from the pod's cloud) and a share bar.

## 2. Multi-tenancy header

New [web/src/components/TenantHeader.tsx](web/src/components/TenantHeader.tsx) replaces the old topbar:

- A custom **tenant switcher dropdown** (not a plain `<select>`) showing the tenant count and, for each tenant, its name, a `local` badge, node/pod counts, and `$/mo` — click to switch tenants live.
- A **tenant context strip** under it: the active tenant, the clouds present (with node counts), and metrics (Nodes, Pods, Namespaces, Cost/mo, Savings, Source + last-updated), plus the live/polling connection pill.

## Verified
- TypeScript build passes, no lint errors, server serves the new bundle (`index=200`).

Note: I couldn't capture a live browser screenshot in this environment, so I verified via the type-checked build and serving. Run `make run` and open the dashboard to see the redesigned header and the dropdown-based "Cloud breakdown" tab.

---

**User**

in overview add graphs based on the node usage and cluster cost metrics 

---

**Cursor**

I'll add two chart types to the Overview: a per-node usage chart and cluster cost/utilization trends. Let me build lightweight SVG charts (no new dependencies). First a reusable line chart:

Now the per-node usage bar chart:

Now update the Overview to compute node usage, maintain a rolling cost/utilization series, and render the charts:

Now update `App.tsx` to pass the full snapshot to Overview:

Now add the chart styles:

Build succeeded. Let me verify the format helpers and `panel-head` class I referenced actually exist:

All helpers and styles exist. Let me check lints on the new/edited files:

Done. I added graphs to the Overview tab, built with lightweight dependency-free SVG (no charting library, so the bundle stays small and fast).

## What's new in Overview

Two reusable chart components plus updated Overview wiring:

- **`charts/LineChart.tsx`** — responsive multi-series line chart with gridlines, axis labels, optional area fill, and a legend showing each series' latest value.
- **`charts/NodeUsageChart.tsx`** — grouped vertical bars per node (CPU% and Memory% of capacity), with each node's `$/mo` cost labeled underneath.

These render three new visualizations:

1. **Cluster cost over time** — live area/line chart of Total (filled), Allocated, and Idle `$/mo`.
2. **Cluster utilization over time** — live lines for CPU cores used and Memory (GiB) used.
3. **Node usage & cost** — grouped bars showing each node's CPU/Memory utilization as a % of capacity, sorted by cost.

## How the data flows

- `Overview` now receives the full `snapshot` (instead of just `summary`) so it can read `nodes` and `pods`.
- **Node usage** is computed by aggregating each pod's usage onto its `nodeName`, then dividing by node capacity.
- **Time-series charts** build a rolling buffer (last 90 points) from each live WebSocket snapshot, keyed on `generatedAt`. The buffer resets automatically when you switch tenants/clusters, so each tenant gets its own trend. It fills in as updates stream (~every 15s), so the trend grows over the session.

Build, type-check, and lint all pass. The cost-trend lines may look fairly flat in mock mode (cost = `max(request, usage)` is stable for over-provisioned pods), while the utilization chart moves with usage jitter — both reflect real backend behavior.


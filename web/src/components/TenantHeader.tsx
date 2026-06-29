import { useMemo, useRef, useState, useEffect } from "react";
import type { ClusterInfo, Snapshot } from "../types";
import type { ConnState } from "../useSnapshot";
import { usd, timeAgo } from "../format";

const PROVIDER_LABEL: Record<string, string> = {
  aws: "AWS",
  gcp: "GCP",
  azure: "Azure",
  unknown: "Other",
};

// TenantHeader is the multi-tenancy command bar: brand, a rich tenant (cluster)
// switcher showing every tenant with its cost, and a strip of context chips for
// the active tenant.
export function TenantHeader({
  clusters,
  selected,
  onSelect,
  snapshot,
  conn,
}: {
  clusters: ClusterInfo[];
  selected: string | null;
  onSelect: (c: string) => void;
  snapshot: Snapshot | null;
  conn: ConnState;
}) {
  const current = clusters.find((c) => c.cluster === selected) ?? null;

  const clouds = useMemo(() => {
    if (!snapshot) return [];
    const set = new Map<string, number>();
    for (const n of snapshot.nodes) {
      const p = n.provider || "unknown";
      set.set(p, (set.get(p) ?? 0) + 1);
    }
    return [...set.entries()].sort((a, b) => b[1] - a[1]);
  }, [snapshot]);

  return (
    <header className="tenant-header">
      <div className="th-top">
        <div className="brand">
          <span className="logo">◆</span>
          <div>
            <div className="brand-name">ops-engine</div>
            <div className="brand-sub">Kubernetes Multi-Cloud Cost Engine</div>
          </div>
        </div>

        <div className="th-switch">
          <TenantSwitcher clusters={clusters} selected={selected} current={current} onSelect={onSelect} />
          <ConnPill conn={conn} />
        </div>
      </div>

      <div className="th-strip">
        <span className="th-chip th-tenant-chip">
          <span className="th-chip-k">tenant</span>
          <span className="th-chip-v">{selected ?? "—"}</span>
        </span>
        <div className="th-clouds">
          {clouds.map(([p, n]) => (
            <span key={p} className={`th-cloud cloud-chip-${p}`}>
              {PROVIDER_LABEL[p] ?? p}
              <em>{n}</em>
            </span>
          ))}
        </div>
        <div className="th-spacer" />
        <Metric label="Nodes" value={snapshot ? String(snapshot.summary.nodeCount) : "—"} />
        <Metric label="Pods" value={snapshot ? String(snapshot.summary.podCount) : "—"} />
        <Metric label="Namespaces" value={snapshot ? String(snapshot.summary.namespaceCount) : "—"} />
        <Metric label="Cost / mo" value={snapshot ? usd(snapshot.summary.totalCostPerMonth) : "—"} tone="primary" />
        <Metric label="Savings" value={snapshot ? usd(snapshot.summary.potentialSavings) : "—"} tone="good" />
        <Metric
          label="Source"
          value={snapshot ? snapshot.dataSource : "—"}
          sub={snapshot ? `updated ${timeAgo(snapshot.generatedAt)}` : undefined}
        />
      </div>
    </header>
  );
}

// TenantSwitcher is a custom dropdown listing every tenant with rich detail.
function TenantSwitcher({
  clusters,
  selected,
  current,
  onSelect,
}: {
  clusters: ClusterInfo[];
  selected: string | null;
  current: ClusterInfo | null;
  onSelect: (c: string) => void;
}) {
  const [open, setOpen] = useState(false);
  const ref = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const onDoc = (e: MouseEvent) => {
      if (ref.current && !ref.current.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener("mousedown", onDoc);
    return () => document.removeEventListener("mousedown", onDoc);
  }, []);

  return (
    <div className="tenant-switcher" ref={ref}>
      <button className="ts-button" onClick={() => setOpen((o) => !o)} disabled={clusters.length === 0}>
        <span className="ts-icon">⎈</span>
        <span className="ts-text">
          <span className="ts-label">Tenant ({clusters.length})</span>
          <span className="ts-value">
            {selected ?? "select cluster"}
            {current?.local && <span className="ts-local">local</span>}
          </span>
        </span>
        <span className="ts-caret">{open ? "▴" : "▾"}</span>
      </button>

      {open && (
        <div className="ts-menu">
          {clusters.length === 0 && <div className="ts-empty">No clusters reporting yet</div>}
          {clusters.map((c) => (
            <button
              key={c.cluster}
              className={`ts-item ${c.cluster === selected ? "ts-item-active" : ""}`}
              onClick={() => {
                onSelect(c.cluster);
                setOpen(false);
              }}
            >
              <span className="ts-item-main">
                <span className="ts-item-name">{c.cluster}</span>
                {c.local && <span className="ts-local">local</span>}
              </span>
              <span className="ts-item-meta">
                {c.nodeCount} nodes · {c.podCount} pods
              </span>
              <span className="ts-item-cost">{usd(c.totalCostPerMonth)}/mo</span>
            </button>
          ))}
        </div>
      )}
    </div>
  );
}

function Metric({
  label,
  value,
  sub,
  tone,
}: {
  label: string;
  value: string;
  sub?: string;
  tone?: "primary" | "good";
}) {
  return (
    <div className="th-metric">
      <div className="th-metric-label">{label}</div>
      <div className={`th-metric-value ${tone ? `th-${tone}` : ""}`}>{value}</div>
      {sub && <div className="th-metric-sub">{sub}</div>}
    </div>
  );
}

function ConnPill({ conn }: { conn: ConnState }) {
  const map: Record<ConnState, string> = {
    connecting: "connecting",
    live: "live",
    polling: "polling",
    down: "offline",
  };
  return (
    <span className={`conn conn-${conn}`}>
      <span className="dot" /> {map[conn]}
    </span>
  );
}

import { useMemo, useState, useEffect } from "react";
import type { Snapshot } from "../types";
import { usd } from "../format";
import { Bar } from "./Bar";

const PROVIDER_LABEL: Record<string, string> = {
  aws: "AWS",
  gcp: "Google Cloud",
  azure: "Azure",
  unknown: "Unknown / unscheduled",
};

interface PodLeaf {
  name: string;
  namespace: string;
  cost: number;
  nodeName: string;
}

// Index the snapshot as cloud -> namespace -> pods, with pod cost (already
// priced from the pod's cloud) summed at each level.
function index(snap: Snapshot) {
  const nodeProvider = new Map<string, string>();
  for (const n of snap.nodes) nodeProvider.set(n.name, n.provider || "unknown");

  const byCloud = new Map<string, PodLeaf[]>();
  for (const p of snap.pods) {
    const provider = nodeProvider.get(p.nodeName) ?? "unknown";
    if (!byCloud.has(provider)) byCloud.set(provider, []);
    byCloud.get(provider)!.push({
      name: p.name,
      namespace: p.namespace,
      cost: p.costPerMonth,
      nodeName: p.nodeName,
    });
  }
  return byCloud;
}

const sum = (pods: PodLeaf[]) => pods.reduce((s, p) => s + p.cost, 0);

export function Explorer({ snapshot }: { snapshot: Snapshot }) {
  const byCloud = useMemo(() => index(snapshot), [snapshot]);

  const clouds = useMemo(
    () => [...byCloud.keys()].sort((a, b) => sum(byCloud.get(b)!) - sum(byCloud.get(a)!)),
    [byCloud],
  );

  const [cloud, setCloud] = useState<string>("");
  const [namespace, setNamespace] = useState<string>("__all__");

  // Keep the cloud selection valid as data changes.
  useEffect(() => {
    if (clouds.length === 0) return;
    if (!cloud || !clouds.includes(cloud)) setCloud(clouds[0]);
  }, [clouds, cloud]);

  const cloudPods = cloud ? byCloud.get(cloud) ?? [] : [];

  const namespaces = useMemo(() => {
    const m = new Map<string, number>();
    for (const p of cloudPods) m.set(p.namespace, (m.get(p.namespace) ?? 0) + p.cost);
    return [...m.entries()].sort((a, b) => b[1] - a[1]);
  }, [cloudPods]);

  useEffect(() => {
    if (namespace !== "__all__" && !namespaces.some(([n]) => n === namespace)) {
      setNamespace("__all__");
    }
  }, [namespaces, namespace]);

  const visiblePods = useMemo(() => {
    const list = namespace === "__all__" ? cloudPods : cloudPods.filter((p) => p.namespace === namespace);
    return [...list].sort((a, b) => b.cost - a.cost);
  }, [cloudPods, namespace]);

  const total = useMemo(() => clouds.reduce((s, c) => s + sum(byCloud.get(c)!), 0), [clouds, byCloud]);
  const cloudCost = sum(cloudPods);
  const shownCost = sum(visiblePods);
  const maxPod = visiblePods.reduce((m, p) => Math.max(m, p.cost), 0);

  return (
    <div className="panel">
      <div className="panel-head">
        <h2>Cost breakdown by cloud</h2>
        <div className="node-meta">
          <span className="strong">{usd(total)}/mo total</span>
        </div>
      </div>
      <p className="explorer-hint">
        Drill down with the dropdowns: Cloud → Kubernetes cluster → namespace → pods. Pod cost is
        derived from the pricing of the cloud its node runs on.
      </p>

      <div className="drill">
        <Drop
          label="Cloud"
          value={cloud}
          onChange={setCloud}
          options={clouds.map((c) => ({
            value: c,
            label: `${PROVIDER_LABEL[c] ?? c} — ${usd(sum(byCloud.get(c)!))}/mo`,
          }))}
        />
        <span className="drill-arrow">→</span>
        <Drop
          label="K8s cluster"
          value={snapshot.cluster}
          onChange={() => {}}
          options={[{ value: snapshot.cluster, label: snapshot.cluster }]}
          disabled
        />
        <span className="drill-arrow">→</span>
        <Drop
          label="Namespace"
          value={namespace}
          onChange={setNamespace}
          options={[
            { value: "__all__", label: `All namespaces — ${usd(cloudCost)}/mo` },
            ...namespaces.map(([n, c]) => ({ value: n, label: `${n} — ${usd(c)}/mo` })),
          ]}
        />
      </div>

      <div className="drill-summary">
        <SumCard label={PROVIDER_LABEL[cloud] ?? cloud} sub="selected cloud" value={usd(cloudCost)} />
        <SumCard
          label={namespace === "__all__" ? "All namespaces" : namespace}
          sub="selected scope"
          value={usd(shownCost)}
        />
        <SumCard label={`${visiblePods.length}`} sub="pods" value={`${usd(visiblePods.length ? shownCost / visiblePods.length : 0, 2)}/pod`} />
      </div>

      <table className="table">
        <thead>
          <tr>
            <th>Pod</th>
            <th>Namespace</th>
            <th>Node</th>
            <th className="num">Cost / mo</th>
            <th className="bar-col">Share</th>
          </tr>
        </thead>
        <tbody>
          {visiblePods.map((p) => (
            <tr key={`${p.namespace}/${p.name}`}>
              <td className="mono ellipsis" title={p.name}>
                {p.name}
              </td>
              <td className="mono">{p.namespace}</td>
              <td className="mono ellipsis" title={p.nodeName}>
                {p.nodeName}
              </td>
              <td className="num strong">{usd(p.cost, 2)}</td>
              <td className="bar-col">
                <Bar value={maxPod ? p.cost / maxPod : 0} tone="ok" />
              </td>
            </tr>
          ))}
          {visiblePods.length === 0 && (
            <tr>
              <td colSpan={5} className="empty-row">
                No pods for this selection.
              </td>
            </tr>
          )}
        </tbody>
      </table>
    </div>
  );
}

function Drop({
  label,
  value,
  onChange,
  options,
  disabled,
}: {
  label: string;
  value: string;
  onChange: (v: string) => void;
  options: Array<{ value: string; label: string }>;
  disabled?: boolean;
}) {
  return (
    <label className="drill-field">
      <span className="drill-label">{label}</span>
      <select
        className="select drill-select"
        value={value}
        disabled={disabled}
        onChange={(e) => onChange(e.target.value)}
      >
        {options.map((o) => (
          <option key={o.value} value={o.value}>
            {o.label}
          </option>
        ))}
      </select>
    </label>
  );
}

function SumCard({ label, sub, value }: { label: string; sub: string; value: string }) {
  return (
    <div className="sum-card">
      <div className="sum-label" title={label}>
        {label}
      </div>
      <div className="sum-value">{value}</div>
      <div className="sum-sub">{sub}</div>
    </div>
  );
}

import type { Node } from "../types";
import { usd, cores, bytes } from "../format";

const PROVIDER_LABEL: Record<string, string> = {
  aws: "AWS",
  gcp: "GCP",
  azure: "Azure",
  unknown: "—",
};

// Nodes shows the Kubernetes cluster details: node inventory, instance types,
// region/provider, capacity and per-node cost.
export function Nodes({ nodes, dataSource }: { nodes: Node[]; dataSource: string }) {
  const sorted = [...nodes].sort((a, b) => b.hourlyCost - a.hourlyCost);
  const totalHourly = sorted.reduce((s, n) => s + n.hourlyCost, 0);
  const byProvider = sorted.reduce<Record<string, number>>((acc, n) => {
    acc[n.provider] = (acc[n.provider] ?? 0) + 1;
    return acc;
  }, {});

  return (
    <div className="panel">
      <div className="panel-head">
        <h2>Kubernetes cluster details</h2>
        <div className="node-meta">
          <span className="source-tag">source: {dataSource}</span>
          <span>{sorted.length} nodes</span>
          <span>{usd(totalHourly * 730)}/mo</span>
        </div>
      </div>
      <div className="provider-chips">
        {Object.entries(byProvider).map(([p, n]) => (
          <span key={p} className={`chip cloud-chip-${p}`}>
            {PROVIDER_LABEL[p] ?? p}: {n}
          </span>
        ))}
      </div>
      <table className="table">
        <thead>
          <tr>
            <th>Node</th>
            <th>Provider</th>
            <th>Instance type</th>
            <th>Region</th>
            <th className="num">CPU (cores)</th>
            <th className="num">Memory</th>
            <th className="num">Hourly</th>
            <th className="num">Monthly</th>
            <th>Price source</th>
          </tr>
        </thead>
        <tbody>
          {sorted.map((n) => (
            <tr key={n.name}>
              <td className="mono ellipsis" title={n.name}>
                {n.name}
              </td>
              <td>
                <span className={`badge cloud-badge-${n.provider}`}>
                  {PROVIDER_LABEL[n.provider] ?? n.provider}
                </span>
              </td>
              <td className="mono">{n.instanceType || "—"}</td>
              <td>{n.region || "—"}</td>
              <td className="num">
                {cores(n.allocatable.cpuCores)} / {cores(n.capacity.cpuCores)}
              </td>
              <td className="num">
                {bytes(n.allocatable.memoryBytes)} / {bytes(n.capacity.memoryBytes)}
              </td>
              <td className="num">{usd(n.hourlyCost, 3)}</td>
              <td className="num strong">{usd(n.hourlyCost * 730)}</td>
              <td>
                <span className={`price-${n.priceSource}`}>{n.priceSource}</span>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

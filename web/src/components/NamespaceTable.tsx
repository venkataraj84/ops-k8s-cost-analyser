import type { NamespaceCost } from "../types";
import { usd, cores, bytes } from "../format";
import { Bar, utilizationTone } from "./Bar";

export function NamespaceTable({ namespaces }: { namespaces: NamespaceCost[] }) {
  const sorted = [...namespaces].sort((a, b) => b.costPerMonth - a.costPerMonth);
  const max = sorted.reduce((m, n) => Math.max(m, n.costPerMonth), 0);

  return (
    <div className="panel">
      <div className="panel-head">
        <h2>Cost by namespace</h2>
      </div>
      <table className="table">
        <thead>
          <tr>
            <th>Namespace</th>
            <th className="num">Pods</th>
            <th className="num">CPU (used/req)</th>
            <th className="num">Memory (used/req)</th>
            <th className="num">Monthly cost</th>
            <th className="bar-col">Share</th>
          </tr>
        </thead>
        <tbody>
          {sorted.map((n) => (
            <tr key={n.name}>
              <td className="mono">{n.name}</td>
              <td className="num">{n.podCount}</td>
              <td className="num">
                {cores(n.usage.cpuCores)} / {cores(n.requests.cpuCores)}
              </td>
              <td className="num">
                {bytes(n.usage.memoryBytes)} / {bytes(n.requests.memoryBytes)}
              </td>
              <td className="num strong">{usd(n.costPerMonth)}</td>
              <td className="bar-col">
                <Bar
                  value={max ? n.costPerMonth / max : 0}
                  tone={utilizationTone(n.usage.cpuCores, n.requests.cpuCores)}
                />
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

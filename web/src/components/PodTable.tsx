import { useMemo, useState } from "react";
import type { Pod } from "../types";
import { usd, cores, bytes } from "../format";
import { Bar, utilizationTone } from "./Bar";

type SortKey = "cost" | "cpu" | "mem" | "name";

export function PodTable({ pods }: { pods: Pod[] }) {
  const [query, setQuery] = useState("");
  const [sort, setSort] = useState<SortKey>("cost");

  const rows = useMemo(() => {
    const q = query.trim().toLowerCase();
    const filtered = q
      ? pods.filter((p) => p.name.toLowerCase().includes(q) || p.namespace.toLowerCase().includes(q))
      : pods;
    const sorted = [...filtered].sort((a, b) => {
      switch (sort) {
        case "cpu":
          return b.usage.cpuCores - a.usage.cpuCores;
        case "mem":
          return b.usage.memoryBytes - a.usage.memoryBytes;
        case "name":
          return a.name.localeCompare(b.name);
        default:
          return b.costPerMonth - a.costPerMonth;
      }
    });
    return sorted.slice(0, 200);
  }, [pods, query, sort]);

  return (
    <div className="panel">
      <div className="panel-head">
        <h2>Pods ({pods.length})</h2>
        <div className="controls">
          <input
            className="search"
            placeholder="Filter by pod or namespace…"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
          />
          <select className="select" value={sort} onChange={(e) => setSort(e.target.value as SortKey)}>
            <option value="cost">Sort: cost</option>
            <option value="cpu">Sort: CPU usage</option>
            <option value="mem">Sort: memory usage</option>
            <option value="name">Sort: name</option>
          </select>
        </div>
      </div>
      <table className="table">
        <thead>
          <tr>
            <th>Pod</th>
            <th>Namespace</th>
            <th className="num">CPU</th>
            <th className="bar-col">CPU util</th>
            <th className="num">Memory</th>
            <th className="bar-col">Mem util</th>
            <th className="num">Monthly</th>
          </tr>
        </thead>
        <tbody>
          {rows.map((p) => (
            <tr key={`${p.namespace}/${p.name}`}>
              <td className="mono ellipsis" title={p.name}>
                {p.name}
              </td>
              <td className="mono">{p.namespace}</td>
              <td className="num">
                {cores(p.usage.cpuCores)} / {cores(p.requests.cpuCores)}
              </td>
              <td className="bar-col">
                <Bar
                  value={p.requests.cpuCores ? p.usage.cpuCores / p.requests.cpuCores : 0}
                  tone={utilizationTone(p.usage.cpuCores, p.requests.cpuCores)}
                />
              </td>
              <td className="num">
                {bytes(p.usage.memoryBytes)} / {bytes(p.requests.memoryBytes)}
              </td>
              <td className="bar-col">
                <Bar
                  value={p.requests.memoryBytes ? p.usage.memoryBytes / p.requests.memoryBytes : 0}
                  tone={utilizationTone(p.usage.memoryBytes, p.requests.memoryBytes)}
                />
              </td>
              <td className="num strong">{usd(p.costPerMonth, 2)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

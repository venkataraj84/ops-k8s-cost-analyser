import { useMemo, useState } from "react";
import type { Recommendation, RecommendationType } from "../types";
import { usd, cores, bytes } from "../format";

const TYPE_LABEL: Record<RecommendationType, string> = {
  over_provisioned: "Over-provisioned",
  under_provisioned: "Under-provisioned",
  optimal: "Optimal",
  missing_requests: "Missing requests",
};

const FILTERS: Array<{ key: RecommendationType | "all"; label: string }> = [
  { key: "all", label: "All" },
  { key: "over_provisioned", label: "Over-provisioned" },
  { key: "under_provisioned", label: "Under-provisioned" },
  { key: "missing_requests", label: "Missing requests" },
  { key: "optimal", label: "Optimal" },
];

export function Recommendations({ recs }: { recs: Recommendation[] }) {
  const [filter, setFilter] = useState<RecommendationType | "all">("all");

  const rows = useMemo(() => {
    const r = filter === "all" ? recs : recs.filter((x) => x.type === filter);
    return [...r].sort((a, b) => b.monthlySavings - a.monthlySavings);
  }, [recs, filter]);

  const totalSavings = recs.reduce((s, r) => s + r.monthlySavings, 0);

  return (
    <div className="panel">
      <div className="panel-head">
        <h2>Right-sizing recommendations</h2>
        <div className="savings-pill">Potential savings {usd(totalSavings)}/mo</div>
      </div>
      <div className="filter-row">
        {FILTERS.map((f) => (
          <button
            key={f.key}
            className={`chip ${filter === f.key ? "chip-active" : ""}`}
            onClick={() => setFilter(f.key)}
          >
            {f.label}
          </button>
        ))}
      </div>
      <table className="table">
        <thead>
          <tr>
            <th>Workload</th>
            <th>Status</th>
            <th className="num">Current req (CPU / mem)</th>
            <th className="num">Suggested min</th>
            <th className="num">Suggested max</th>
            <th className="num">Savings/mo</th>
            <th>Rationale</th>
          </tr>
        </thead>
        <tbody>
          {rows.map((r, i) => (
            <tr key={`${r.namespace}/${r.pod}/${r.container}/${i}`}>
              <td className="mono ellipsis" title={`${r.namespace}/${r.pod}`}>
                <span className="ns">{r.namespace}</span>/{r.container}
              </td>
              <td>
                <span className={`badge rec-${r.type}`}>{TYPE_LABEL[r.type]}</span>
              </td>
              <td className="num">
                {cores(r.currentRequests.cpuCores)} / {bytes(r.currentRequests.memoryBytes)}
              </td>
              <td className="num">
                {cores(r.suggestedMin.cpuCores)} / {bytes(r.suggestedMin.memoryBytes)}
              </td>
              <td className="num">
                {cores(r.suggestedMax.cpuCores)} / {bytes(r.suggestedMax.memoryBytes)}
              </td>
              <td className="num strong">{r.monthlySavings > 0 ? usd(r.monthlySavings) : "—"}</td>
              <td className="rationale">{r.rationale}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

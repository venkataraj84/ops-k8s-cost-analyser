import { useEffect, useMemo, useRef, useState } from "react";
import type { Snapshot } from "../types";
import { usd, cores, bytes, ratio, pct } from "../format";
import { Bar } from "./Bar";
import { LineChart } from "./charts/LineChart";
import { NodeUsageChart, type NodeDatum } from "./charts/NodeUsageChart";

const GiB = 1024 * 1024 * 1024;
const MAX_POINTS = 90;

interface SeriesPoint extends Record<string, number> {
  t: number;
  total: number;
  allocated: number;
  idle: number;
  cpuUsed: number;
  memUsedGiB: number;
}

export function Overview({ snapshot }: { snapshot: Snapshot }) {
  const summary = snapshot.summary;
  const cpuUtil = ratio(summary.usage.cpuCores, summary.capacity.cpuCores);
  const memUtil = ratio(summary.usage.memoryBytes, summary.capacity.memoryBytes);

  // Rolling time series built from live snapshots (resets when the tenant changes).
  const [series, setSeries] = useState<SeriesPoint[]>([]);
  const clusterRef = useRef<string>("");
  useEffect(() => {
    const point: SeriesPoint = {
      t: Date.parse(snapshot.generatedAt) || Date.now(),
      total: summary.totalCostPerMonth,
      allocated: summary.allocatedCostPerMonth,
      idle: summary.idleCostPerMonth,
      cpuUsed: summary.usage.cpuCores,
      memUsedGiB: summary.usage.memoryBytes / GiB,
    };
    setSeries((prev) => {
      if (clusterRef.current !== snapshot.cluster) {
        clusterRef.current = snapshot.cluster;
        return [point];
      }
      if (prev.length && prev[prev.length - 1].t === point.t) return prev;
      return [...prev, point].slice(-MAX_POINTS);
    });
  }, [snapshot.cluster, snapshot.generatedAt, summary]);

  // Per-node usage: aggregate pod usage onto its node and compare to capacity.
  const nodeData: NodeDatum[] = useMemo(() => {
    const usageByNode = new Map<string, { cpu: number; mem: number }>();
    for (const p of snapshot.pods) {
      const u = usageByNode.get(p.nodeName) ?? { cpu: 0, mem: 0 };
      u.cpu += p.usage.cpuCores;
      u.mem += p.usage.memoryBytes;
      usageByNode.set(p.nodeName, u);
    }
    return snapshot.nodes
      .map((node) => {
        const u = usageByNode.get(node.name) ?? { cpu: 0, mem: 0 };
        return {
          name: node.name,
          provider: node.provider,
          cpuPct: node.capacity.cpuCores ? u.cpu / node.capacity.cpuCores : 0,
          memPct: node.capacity.memoryBytes ? u.mem / node.capacity.memoryBytes : 0,
          costPerMonth: node.hourlyCost * 730,
        };
      })
      .sort((a, b) => b.costPerMonth - a.costPerMonth);
  }, [snapshot.nodes, snapshot.pods]);

  return (
    <>
      <div className="cards">
        <Stat
          title="Total monthly cost"
          value={usd(summary.totalCostPerMonth)}
          sub={`${usd(summary.totalCostPerHour, 2)}/hr · ${summary.nodeCount} nodes`}
          tone="primary"
        />
        <Stat
          title="Idle / unallocated"
          value={usd(summary.idleCostPerMonth)}
          sub={`${pct(ratio(summary.idleCostPerMonth, summary.totalCostPerMonth))} of spend wasted`}
          tone="warn"
        />
        <Stat
          title="Potential savings"
          value={usd(summary.potentialSavings)}
          sub="from right-sizing requests"
          tone="good"
        />
        <Stat
          title="Workloads"
          value={`${summary.podCount}`}
          sub={`pods across ${summary.namespaceCount} namespaces`}
        />
        <div className="card util-card">
          <div className="card-title">Cluster CPU</div>
          <div className="util-value">
            {cores(summary.usage.cpuCores)} / {cores(summary.capacity.cpuCores)} cores
          </div>
          <Bar value={cpuUtil} tone={cpuUtil > 0.85 ? "danger" : "ok"} label={pct(cpuUtil)} />
        </div>
        <div className="card util-card">
          <div className="card-title">Cluster Memory</div>
          <div className="util-value">
            {bytes(summary.usage.memoryBytes)} / {bytes(summary.capacity.memoryBytes)}
          </div>
          <Bar value={memUtil} tone={memUtil > 0.85 ? "danger" : "ok"} label={pct(memUtil)} />
        </div>
      </div>

      <div className="chart-grid">
        <div className="panel">
          <div className="panel-head">
            <h2>Cluster cost over time</h2>
            <span className="chart-note">$/mo · live</span>
          </div>
          <LineChart
            data={series}
            areaKey="total"
            yFormat={(n) => usd(n)}
            series={[
              { key: "total", label: "Total", color: "#4f8cff" },
              { key: "allocated", label: "Allocated", color: "#2ecc71" },
              { key: "idle", label: "Idle", color: "#f5a623" },
            ]}
          />
        </div>

        <div className="panel">
          <div className="panel-head">
            <h2>Cluster utilization over time</h2>
            <span className="chart-note">live</span>
          </div>
          <LineChart
            data={series}
            series={[
              { key: "cpuUsed", label: "CPU (cores)", color: "#4f8cff" },
              { key: "memUsedGiB", label: "Memory (GiB)", color: "#2ecc71" },
            ]}
            yFormat={(n) => (n >= 10 ? `${Math.round(n)}` : n.toFixed(1))}
          />
        </div>
      </div>

      <div className="panel">
        <div className="panel-head">
          <h2>Node usage &amp; cost</h2>
          <span className="chart-note">% of capacity per node</span>
        </div>
        <NodeUsageChart nodes={nodeData} />
      </div>
    </>
  );
}

function Stat({
  title,
  value,
  sub,
  tone,
}: {
  title: string;
  value: string;
  sub?: string;
  tone?: "primary" | "warn" | "good";
}) {
  return (
    <div className={`card stat-card ${tone ? `stat-${tone}` : ""}`}>
      <div className="card-title">{title}</div>
      <div className="stat-value">{value}</div>
      {sub && <div className="stat-sub">{sub}</div>}
    </div>
  );
}

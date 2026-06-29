import { usd } from "../../format";

export interface NodeDatum {
  name: string;
  provider: string;
  cpuPct: number; // 0..1
  memPct: number; // 0..1
  costPerMonth: number;
}

const W = 640;
const H = 220;
const PAD = { l: 36, r: 12, t: 12, b: 46 };
const CPU_COLOR = "#4f8cff";
const MEM_COLOR = "#2ecc71";

// NodeUsageChart draws grouped vertical bars (CPU% + Memory%) per node.
export function NodeUsageChart({ nodes }: { nodes: NodeDatum[] }) {
  if (nodes.length === 0) return <div className="chart-empty">no nodes</div>;

  const innerW = W - PAD.l - PAD.r;
  const innerH = H - PAD.t - PAD.b;
  const groupW = innerW / nodes.length;
  const barW = Math.min(26, (groupW - 14) / 2);

  const y = (f: number) => PAD.t + innerH - f * innerH;

  const shortName = (s: string) => {
    const base = s.split(".")[0];
    return base.length > 14 ? base.slice(0, 13) + "…" : base;
  };

  return (
    <div className="chart">
      <svg viewBox={`0 0 ${W} ${H}`} preserveAspectRatio="none" className="chart-svg" role="img">
        {[0, 0.25, 0.5, 0.75, 1].map((f, i) => (
          <g key={i}>
            <line x1={PAD.l} x2={W - PAD.r} y1={y(f)} y2={y(f)} className="chart-grid" />
            <text x={PAD.l - 6} y={y(f) + 3} textAnchor="end" className="chart-axis">
              {Math.round(f * 100)}
            </text>
          </g>
        ))}

        {nodes.map((node, i) => {
          const gx = PAD.l + i * groupW + groupW / 2;
          const cpuH = Math.max(1, Math.min(1, node.cpuPct) * innerH);
          const memH = Math.max(1, Math.min(1, node.memPct) * innerH);
          return (
            <g key={node.name}>
              <rect x={gx - barW - 2} y={PAD.t + innerH - cpuH} width={barW} height={cpuH} rx={2} fill={CPU_COLOR} />
              <rect x={gx + 2} y={PAD.t + innerH - memH} width={barW} height={memH} rx={2} fill={MEM_COLOR} />
              <text x={gx} y={H - PAD.b + 16} textAnchor="middle" className="chart-axis">
                {shortName(node.name)}
              </text>
              <text x={gx} y={H - PAD.b + 30} textAnchor="middle" className="chart-axis chart-axis-dim">
                {usd(node.costPerMonth)}/mo
              </text>
            </g>
          );
        })}
      </svg>

      <div className="chart-legend">
        <span className="legend-item">
          <span className="legend-swatch" style={{ background: CPU_COLOR }} />
          CPU %
        </span>
        <span className="legend-item">
          <span className="legend-swatch" style={{ background: MEM_COLOR }} />
          Memory %
        </span>
      </div>
    </div>
  );
}

interface Series {
  key: string;
  label: string;
  color: string;
}

interface Props {
  data: Array<Record<string, number>>; // each row has `t` (ms) + metric keys
  series: Series[];
  height?: number;
  yFormat?: (n: number) => string;
  areaKey?: string; // optional series key to fill as an area
}

const W = 640;
const PAD = { l: 48, r: 14, t: 14, b: 24 };

// LineChart is a dependency-free, responsive multi-series SVG line chart.
export function LineChart({ data, series, height = 200, yFormat = (n) => `${Math.round(n)}`, areaKey }: Props) {
  if (data.length === 0) {
    return <div className="chart-empty">collecting data…</div>;
  }

  const innerW = W - PAD.l - PAD.r;
  const innerH = height - PAD.t - PAD.b;

  let yMax = 0;
  for (const row of data) for (const s of series) yMax = Math.max(yMax, row[s.key] ?? 0);
  yMax = yMax <= 0 ? 1 : yMax * 1.15;

  const n = data.length;
  const x = (i: number) => PAD.l + (n <= 1 ? innerW / 2 : (i / (n - 1)) * innerW);
  const y = (v: number) => PAD.t + innerH - (v / yMax) * innerH;

  const gridLines = [0, 0.25, 0.5, 0.75, 1].map((f) => ({
    v: yMax * f,
    y: PAD.t + innerH - f * innerH,
  }));

  const linePath = (key: string) =>
    data.map((row, i) => `${i === 0 ? "M" : "L"}${x(i).toFixed(1)},${y(row[key] ?? 0).toFixed(1)}`).join(" ");

  const areaPath = (key: string) => {
    const top = data
      .map((row, i) => `${i === 0 ? "M" : "L"}${x(i).toFixed(1)},${y(row[key] ?? 0).toFixed(1)}`)
      .join(" ");
    return `${top} L${x(n - 1).toFixed(1)},${(PAD.t + innerH).toFixed(1)} L${x(0).toFixed(1)},${(PAD.t + innerH).toFixed(1)} Z`;
  };

  const tLabel = (ms: number) => {
    const d = new Date(ms);
    return `${String(d.getHours()).padStart(2, "0")}:${String(d.getMinutes()).padStart(2, "0")}`;
  };

  return (
    <div className="chart">
      <svg viewBox={`0 0 ${W} ${height}`} preserveAspectRatio="none" className="chart-svg" role="img">
        {gridLines.map((g, i) => (
          <g key={i}>
            <line x1={PAD.l} x2={W - PAD.r} y1={g.y} y2={g.y} className="chart-grid" />
            <text x={PAD.l - 6} y={g.y + 3} textAnchor="end" className="chart-axis">
              {yFormat(g.v)}
            </text>
          </g>
        ))}

        {areaKey && <path d={areaPath(areaKey)} className="chart-area" />}

        {series.map((s) => (
          <path key={s.key} d={linePath(s.key)} fill="none" stroke={s.color} strokeWidth={2} />
        ))}

        <text x={PAD.l} y={height - 6} textAnchor="start" className="chart-axis">
          {tLabel(data[0].t)}
        </text>
        <text x={W - PAD.r} y={height - 6} textAnchor="end" className="chart-axis">
          {tLabel(data[n - 1].t)}
        </text>
      </svg>

      <div className="chart-legend">
        {series.map((s) => (
          <span key={s.key} className="legend-item">
            <span className="legend-swatch" style={{ background: s.color }} />
            {s.label}
            <span className="legend-val">{yFormat(data[n - 1][s.key] ?? 0)}</span>
          </span>
        ))}
      </div>
    </div>
  );
}

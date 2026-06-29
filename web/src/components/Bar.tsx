interface BarProps {
  value: number; // 0..1
  label?: string;
  tone?: "ok" | "warn" | "danger" | "neutral";
}

// Bar is a thin horizontal utilization meter.
export function Bar({ value, label, tone = "neutral" }: BarProps) {
  const pct = Math.max(0, Math.min(1, value)) * 100;
  return (
    <div className="bar">
      <div className={`bar-fill bar-${tone}`} style={{ width: `${pct}%` }} />
      {label && <span className="bar-label">{label}</span>}
    </div>
  );
}

// utilizationTone picks a color based on how close usage is to the request.
export function utilizationTone(used: number, req: number): "ok" | "warn" | "danger" | "neutral" {
  if (!req) return "neutral";
  const r = used / req;
  if (r > 1) return "danger";
  if (r < 0.3) return "warn";
  return "ok";
}

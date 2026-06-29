import type { CloudCost } from "../types";
import { usd } from "../format";

const LABELS: Record<string, string> = {
  aws: "AWS",
  gcp: "Google Cloud",
  azure: "Azure",
};

export function CloudCosts({ clouds }: { clouds: CloudCost[] }) {
  return (
    <div className="panel">
      <div className="panel-head">
        <h2>Cloud spend (month-to-date)</h2>
      </div>
      <div className="cloud-grid">
        {clouds.map((c) => (
          <CloudCard key={c.provider} c={c} />
        ))}
      </div>
    </div>
  );
}

function CloudCard({ c }: { c: CloudCost }) {
  const connected = c.status === "connected";
  const services = c.byService
    ? Object.entries(c.byService)
        .sort((a, b) => b[1] - a[1])
        .slice(0, 4)
    : [];

  return (
    <div className={`cloud-card cloud-${c.provider}`}>
      <div className="cloud-head">
        <span className="cloud-name">{LABELS[c.provider] ?? c.provider}</span>
        <span className={`badge badge-${c.status}`}>{c.status.replace("_", " ")}</span>
      </div>
      {connected ? (
        <>
          <div className="cloud-amount">{usd(c.monthToDate)}</div>
          {c.forecast > 0 && <div className="cloud-forecast">forecast {usd(c.forecast)}</div>}
          <ul className="cloud-services">
            {services.map(([svc, amt]) => (
              <li key={svc}>
                <span className="svc-name" title={svc}>
                  {svc}
                </span>
                <span className="svc-amt">{usd(amt)}</span>
              </li>
            ))}
          </ul>
        </>
      ) : (
        <div className="cloud-msg">{c.message ?? "Not configured"}</div>
      )}
    </div>
  );
}

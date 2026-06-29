import { useEffect, useState } from "react";
import type { ClusterInfo } from "./types";

// useClusters loads the list of tenants (clusters) and refreshes periodically so
// newly-reporting clusters appear without a manual reload.
export function useClusters(): ClusterInfo[] {
  const [clusters, setClusters] = useState<ClusterInfo[]>([]);

  useEffect(() => {
    let active = true;
    const load = async () => {
      try {
        const r = await fetch("/api/v1/clusters");
        if (!r.ok) return;
        const data: ClusterInfo[] = await r.json();
        if (active) {
          data.sort((a, b) => {
            if (a.local !== b.local) return a.local ? -1 : 1;
            return a.cluster.localeCompare(b.cluster);
          });
          setClusters(data);
        }
      } catch {
        /* keep last known list */
      }
    };
    void load();
    const t = window.setInterval(load, 10000);
    return () => {
      active = false;
      clearInterval(t);
    };
  }, []);

  return clusters;
}

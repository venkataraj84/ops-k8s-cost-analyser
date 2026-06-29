import { useEffect, useState } from "react";
import { useSnapshot } from "./useSnapshot";
import { useClusters } from "./useClusters";
import { TenantHeader } from "./components/TenantHeader";
import { Overview } from "./components/Overview";
import { CloudCosts } from "./components/CloudCosts";
import { NamespaceTable } from "./components/NamespaceTable";
import { PodTable } from "./components/PodTable";
import { Nodes } from "./components/Nodes";
import { Explorer } from "./components/Explorer";
import { Recommendations } from "./components/Recommendations";

type Tab = "overview" | "breakdown" | "cluster" | "pods" | "recommendations";

export default function App() {
  const clusters = useClusters();
  const [selected, setSelected] = useState<string | null>(null);
  const [tab, setTab] = useState<Tab>("overview");

  // Default the tenant selection to the local cluster (or the first reported).
  useEffect(() => {
    if (selected || clusters.length === 0) return;
    const local = clusters.find((c) => c.local) ?? clusters[0];
    setSelected(local.cluster);
  }, [clusters, selected]);

  const { snapshot, conn } = useSnapshot(selected);

  return (
    <div className="app">
      <TenantHeader
        clusters={clusters}
        selected={selected}
        onSelect={setSelected}
        snapshot={snapshot}
        conn={conn}
      />

      <nav className="tabs">
        <TabButton id="overview" tab={tab} setTab={setTab} label="Overview" />
        <TabButton id="breakdown" tab={tab} setTab={setTab} label="Cloud breakdown" />
        <TabButton id="cluster" tab={tab} setTab={setTab} label="Cluster details" />
        <TabButton id="pods" tab={tab} setTab={setTab} label="Pods" />
        <TabButton id="recommendations" tab={tab} setTab={setTab} label="Recommendations" />
      </nav>

      <main className="content">
        {!snapshot ? (
          <div className="loading">
            {selected ? `Loading ${selected}…` : "Discovering clusters…"}
          </div>
        ) : tab === "overview" ? (
          <>
            <Overview snapshot={snapshot} />
            <CloudCosts clouds={snapshot.clouds} />
            <NamespaceTable namespaces={snapshot.namespaces} />
          </>
        ) : tab === "breakdown" ? (
          <Explorer snapshot={snapshot} />
        ) : tab === "cluster" ? (
          <Nodes nodes={snapshot.nodes} dataSource={snapshot.dataSource} />
        ) : tab === "pods" ? (
          <PodTable pods={snapshot.pods} />
        ) : (
          <Recommendations recs={snapshot.recommendations} />
        )}
      </main>
    </div>
  );
}

function TabButton({
  id,
  tab,
  setTab,
  label,
}: {
  id: Tab;
  tab: Tab;
  setTab: (t: Tab) => void;
  label: string;
}) {
  return (
    <button className={`tab ${tab === id ? "tab-active" : ""}`} onClick={() => setTab(id)}>
      {label}
    </button>
  );
}

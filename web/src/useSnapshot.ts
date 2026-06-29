import { useEffect, useRef, useState } from "react";
import type { Snapshot } from "./types";

export type ConnState = "connecting" | "live" | "polling" | "down";

interface Result {
  snapshot: Snapshot | null;
  conn: ConnState;
}

// useSnapshot streams the live snapshot for a tenant (cluster) over WebSocket.
// If the socket can't be established it falls back to polling the REST snapshot
// endpoint, so the UI always shows current data. Changing `cluster` reconnects.
export function useSnapshot(cluster: string | null): Result {
  const [snapshot, setSnapshot] = useState<Snapshot | null>(null);
  const [conn, setConn] = useState<ConnState>("connecting");
  const pollTimer = useRef<number | null>(null);
  const retryTimer = useRef<number | null>(null);

  useEffect(() => {
    if (!cluster) return;
    let closed = false;
    let ws: WebSocket | null = null;
    const qs = `?cluster=${encodeURIComponent(cluster)}`;

    // Reset view when switching tenants.
    setSnapshot(null);
    setConn("connecting");

    const startPolling = () => {
      if (pollTimer.current != null) return;
      setConn("polling");
      const poll = async () => {
        try {
          const r = await fetch(`/api/v1/snapshot${qs}`);
          if (r.ok) setSnapshot(await r.json());
        } catch {
          setConn("down");
        }
      };
      void poll();
      pollTimer.current = window.setInterval(poll, 5000);
    };

    const stopPolling = () => {
      if (pollTimer.current != null) {
        clearInterval(pollTimer.current);
        pollTimer.current = null;
      }
    };

    const connect = () => {
      const proto = location.protocol === "https:" ? "wss" : "ws";
      try {
        ws = new WebSocket(`${proto}://${location.host}/ws${qs}`);
      } catch {
        startPolling();
        return;
      }

      ws.onopen = () => {
        if (closed) return;
        stopPolling();
        setConn("live");
      };
      ws.onmessage = (ev) => {
        try {
          setSnapshot(JSON.parse(ev.data) as Snapshot);
        } catch {
          /* ignore malformed frame */
        }
      };
      ws.onerror = () => {
        startPolling();
      };
      ws.onclose = () => {
        if (closed) return;
        startPolling();
        // Try to re-establish the socket after a short delay.
        retryTimer.current = window.setTimeout(connect, 4000);
      };
    };

    connect();

    return () => {
      closed = true;
      stopPolling();
      if (retryTimer.current != null) clearTimeout(retryTimer.current);
      ws?.close();
    };
  }, [cluster]);

  return { snapshot, conn };
}

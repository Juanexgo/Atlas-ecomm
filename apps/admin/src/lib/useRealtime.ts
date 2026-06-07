// WebSocket hook for the Command Center. Server domain events (order.placed,
// inventory.level_changed, fraud.scored, ...) arrive here and are pushed straight
// into the TanStack Query cache so realtime and fetched data share one store.
import { useEffect, useRef } from "react";
import { useQueryClient } from "@tanstack/react-query";

export interface RealtimeEvent {
  topic: string;
  payload: unknown;
  at: string;
}

const WS_URL = import.meta.env.VITE_WS_URL ?? realtimeURL();

function realtimeURL() {
  if (typeof window === "undefined") return "ws://localhost:8080/api/v1/ws";
  const protocol = window.location.protocol === "https:" ? "wss:" : "ws:";
  return `${protocol}//${window.location.host}/api/v1/ws`;
}

export function useRealtime(onEvent?: (e: RealtimeEvent) => void) {
  const qc = useQueryClient();
  const ref = useRef<WebSocket | null>(null);

  useEffect(() => {
    let alive = true;
    let retry = 0;

    function connect() {
      const ws = new WebSocket(WS_URL);
      ref.current = ws;
      ws.onopen = () => { retry = 0; };
      ws.onmessage = (msg) => {
        const e = JSON.parse(msg.data) as RealtimeEvent;
        // Invalidate the relevant read models so screens refetch / update live.
        if (e.topic.startsWith("order")) qc.invalidateQueries({ queryKey: ["orders"] });
        if (e.topic.startsWith("inventory")) {
          qc.invalidateQueries({ queryKey: ["analytics"] });
          qc.invalidateQueries({ queryKey: ["inventory"] });
        }
        if (e.topic.startsWith("fraud")) qc.invalidateQueries({ queryKey: ["fraud"] });
        onEvent?.(e);
      };
      ws.onclose = () => {
        if (!alive) return;
        retry = Math.min(retry + 1, 6);
        setTimeout(connect, 500 * 2 ** retry); // exponential backoff
      };
    }
    connect();
    return () => { alive = false; ref.current?.close(); };
  }, [qc, onEvent]);
}

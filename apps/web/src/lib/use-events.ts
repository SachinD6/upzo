"use client";

import { useEffect, useRef, useState } from "react";
import { buildApiUrl } from "./utils";
import type { UpzoStreamEvent } from "./types";

export type StreamState = "connecting" | "live" | "reconnecting" | "offline";

export function useEventStream(
  enabled: boolean,
  onEvent?: (event: UpzoStreamEvent) => void,
) {
  const [state, setState] = useState<StreamState>(
    enabled ? "connecting" : "offline",
  );
  const [lastEventAt, setLastEventAt] = useState<number | null>(null);
  const onEventRef = useRef(onEvent);

  useEffect(() => {
    onEventRef.current = onEvent;
  }, [onEvent]);

  useEffect(() => {
    if (!enabled || typeof EventSource === "undefined") {
      setState("offline");
      return;
    }

    let closed = false;
    let source: EventSource | null = null;
    let reconnectTimer: ReturnType<typeof setTimeout> | null = null;
    let attempt = 0;

    const handlePayload = (type: string, raw: string) => {
      setLastEventAt(Date.now());
      let parsed: unknown = raw;
      try {
        parsed = JSON.parse(raw);
      } catch {
        // leave raw string
      }
      onEventRef.current?.({ type, data: parsed });
    };

    const connect = () => {
      if (closed) return;
      setState(attempt === 0 ? "connecting" : "reconnecting");

      try {
        source = new EventSource(buildApiUrl("/api/v1/events"), {
          withCredentials: true,
        });
      } catch {
        setState("offline");
        return;
      }

      source.onopen = () => {
        attempt = 0;
        setState("live");
      };

      const namedEvents = [
        "check_result",
        "monitor_status",
        "incident_updated",
      ];
      for (const evt of namedEvents) {
        source.addEventListener(evt, (e) => {
          const msg = e as MessageEvent<string>;
          handlePayload(evt, msg.data);
        });
      }

      source.onmessage = (e) => {
        handlePayload("message", e.data);
      };

      source.onerror = () => {
        source?.close();
        source = null;
        if (closed) return;
        attempt += 1;
        setState("reconnecting");
        const delay = Math.min(15000, 1000 * 2 ** Math.min(attempt, 4));
        reconnectTimer = setTimeout(connect, delay);
      };
    };

    connect();

    return () => {
      closed = true;
      if (reconnectTimer) clearTimeout(reconnectTimer);
      source?.close();
    };
  }, [enabled]);

  return { state, lastEventAt };
}

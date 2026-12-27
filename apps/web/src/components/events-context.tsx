"use client";

import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useRef,
} from "react";
import { useEventStream, type StreamState } from "@/lib/use-events";
import type { UpzoStreamEvent } from "@/lib/types";

type Listener = (event: UpzoStreamEvent) => void;

interface EventsContextValue {
  state: StreamState;
  subscribe: (listener: Listener) => () => void;
}

const EventsContext = createContext<EventsContextValue>({
  state: "offline",
  subscribe: () => () => {},
});

export function EventsProvider({
  enabled,
  children,
}: {
  enabled: boolean;
  children: React.ReactNode;
}) {
  const listenersRef = useRef<Set<Listener>>(new Set());

  const handleEvent = useCallback((event: UpzoStreamEvent) => {
    for (const listener of listenersRef.current) {
      try {
        listener(event);
      } catch {
        // isolate subscriber errors
      }
    }
  }, []);

  const { state } = useEventStream(enabled, handleEvent);

  const subscribe = useCallback((listener: Listener) => {
    listenersRef.current.add(listener);
    return () => {
      listenersRef.current.delete(listener);
    };
  }, []);

  return (
    <EventsContext.Provider value={{ state, subscribe }}>
      {children}
    </EventsContext.Provider>
  );
}

export function useEventsContext() {
  return useContext(EventsContext);
}

export function useStreamListener(listener: Listener) {
  const { subscribe, state } = useEventsContext();
  const ref = useRef(listener);

  useEffect(() => {
    ref.current = listener;
  }, [listener]);

  useEffect(() => {
    return subscribe((evt) => ref.current(evt));
  }, [subscribe]);

  return state;
}

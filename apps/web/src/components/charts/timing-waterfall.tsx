"use client";

import { useState } from "react";
import { cn, formatLatency } from "@/lib/utils";

export interface TimingPhases {
  dns_ms: number;
  tcp_ms: number;
  tls_ms: number;
  ttfb_ms: number;
  transfer_ms: number;
  latency_ms: number;
}

const PHASE_DEFS = [
  { key: "dns_ms", label: "DNS", color: "var(--wf-dns)", desc: "Name resolution" },
  { key: "tcp_ms", label: "TCP", color: "var(--wf-tcp)", desc: "TCP handshake" },
  { key: "tls_ms", label: "TLS", color: "var(--wf-tls)", desc: "TLS negotiation" },
  { key: "ttfb_ms", label: "TTFB", color: "var(--wf-ttfb)", desc: "Time to first byte" },
  { key: "transfer_ms", label: "Transfer", color: "var(--wf-transfer)", desc: "Body download" },
] as const;

export function TimingWaterfall({
  timing,
  maxTotalMs,
  compact = false,
}: {
  timing: TimingPhases;
  maxTotalMs?: number;
  compact?: boolean;
}) {
  const [hovered, setHovered] = useState<string | null>(null);

  const sum =
    timing.dns_ms +
    timing.tcp_ms +
    timing.tls_ms +
    timing.ttfb_ms +
    timing.transfer_ms;
  const total = Math.max(timing.latency_ms, sum, 1);
  const scale = Math.max(maxTotalMs ?? total, total, 1);

  const activePhase = PHASE_DEFS.find((p) => p.key === hovered);

  return (
    <div className="space-y-1.5">
      <div
        className={cn(
          "relative flex w-full items-center overflow-hidden rounded bg-subtle",
          compact ? "h-3" : "h-5",
        )}
        onMouseLeave={() => setHovered(null)}
      >
        {PHASE_DEFS.map((phase) => {
          const val = timing[phase.key];
          if (!val || val <= 0) return null;
          const pct = Math.max((val / scale) * 100, 1.5);
          const isActive = hovered === phase.key;
          return (
            <div
              key={phase.key}
              onMouseEnter={() => setHovered(phase.key)}
              style={{
                width: `${pct}%`,
                backgroundColor: phase.color,
              }}
              title={`${phase.label}: ${formatLatency(val)}`}
              className={cn(
                "h-full transition-opacity duration-100 first:rounded-l last:rounded-r border-r border-surface/70 last:border-r-0",
                hovered && !isActive ? "opacity-35" : "opacity-90",
              )}
            />
          );
        })}
        {sum === 0 && (
          <div className="px-2 text-[10px] font-mono text-muted">
            {formatLatency(timing.latency_ms)} total
          </div>
        )}
      </div>

      {!compact && (
        <div className="flex flex-wrap items-center justify-between gap-2 text-[11px]">
          <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
            {PHASE_DEFS.map((phase) => {
              const val = timing[phase.key];
              const isActive = hovered === phase.key;
              return (
                <button
                  key={phase.key}
                  type="button"
                  onMouseEnter={() => setHovered(phase.key)}
                  onMouseLeave={() => setHovered(null)}
                  className={cn(
                    "inline-flex items-center gap-1 font-mono tabular-nums transition-opacity",
                    hovered && !isActive ? "opacity-45" : "opacity-100",
                  )}
                >
                  <span
                    className="h-2 w-2 rounded-[2px] shrink-0"
                    style={{ backgroundColor: phase.color }}
                  />
                  <span className="font-sans text-muted">{phase.label}</span>
                  <span className="text-ink font-medium">{val}ms</span>
                </button>
              );
            })}
          </div>
          {activePhase && (
            <span className="text-[11px] text-secondary">
              {activePhase.desc}:{" "}
              <span className="font-mono font-medium text-ink tabular-nums">
                {timing[activePhase.key]} ms
              </span>
            </span>
          )}
        </div>
      )}
    </div>
  );
}

export function WaterfallLegend() {
  return (
    <div className="flex flex-wrap items-center gap-3 text-[11px] text-secondary">
      {PHASE_DEFS.map((phase) => (
        <span key={phase.key} className="inline-flex items-center gap-1.5">
          <span
            className="h-2 w-2 rounded-[2px]"
            style={{ backgroundColor: phase.color }}
          />
          {phase.label}
        </span>
      ))}
    </div>
  );
}

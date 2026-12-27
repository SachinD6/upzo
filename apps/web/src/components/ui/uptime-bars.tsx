"use client";

import { useMemo, useState } from "react";
import { cn, formatLatency, formatShortDate, formatUptime } from "@/lib/utils";
import type { DailyBar } from "@/lib/types";

function getBarColor(status: DailyBar["status"]): string {
  switch (status) {
    case "up":
      return "bg-[var(--status-up)]";
    case "degraded":
      return "bg-[var(--status-degraded)]";
    case "down":
      return "bg-[var(--status-down)]";
    case "maintenance":
      return "bg-[var(--status-maintenance)]";
    default:
      return "bg-border";
  }
}

function getBarLabel(status: DailyBar["status"]): string {
  switch (status) {
    case "up":
      return "Operational";
    case "degraded":
      return "Degraded";
    case "down":
      return "Outage";
    case "maintenance":
      return "Maintenance";
    default:
      return "No data";
  }
}

export function UptimeBars({
  bars,
  days = 90,
  heightClass = "h-8",
  showLabels = true,
  compact = false,
  className,
}: {
  bars?: DailyBar[];
  days?: number;
  heightClass?: string;
  showLabels?: boolean;
  compact?: boolean;
  className?: string;
}) {
  const [hoveredIdx, setHoveredIdx] = useState<number | null>(null);

  const normalizedBars = useMemo<DailyBar[]>(() => {
    const source = bars ?? [];
    if (source.length >= days) {
      return source.slice(source.length - days);
    }
    // Pad leading days with no_data so bar strip always aligns cleanly right-to-left.
    const padCount = days - source.length;
    const today = new Date();
    const padded: DailyBar[] = [];
    for (let i = 0; i < padCount; i++) {
      const d = new Date(today);
      d.setUTCDate(d.getUTCDate() - (days - 1 - i));
      padded.push({
        date: d.toISOString().slice(0, 10),
        status: "no_data",
        uptime_pct: 0,
        total_checks: 0,
        failed_checks: 0,
        avg_latency_ms: 0,
      });
    }
    return [...padded, ...source];
  }, [bars, days]);

  const activeBar = hoveredIdx !== null ? normalizedBars[hoveredIdx] : null;
  const activePct =
    hoveredIdx !== null
      ? (hoveredIdx / Math.max(1, normalizedBars.length - 1)) * 100
      : 50;

  return (
    <div className={cn("relative select-none", className)}>
      {activeBar && !compact && (
        <div
          className="pointer-events-none absolute -top-2 z-30 w-52 -translate-y-full rounded-lg border border-border bg-elevated px-3 py-2 shadow-[var(--shadow-md)] transition-[left] duration-75"
          style={{
            left: `clamp(104px, ${activePct}%, calc(100% - 104px))`,
            transform: "translate(-50%, -100%)",
          }}
        >
          <div className="flex items-center justify-between gap-2">
            <span className="text-[11px] font-medium text-ink">
              {formatShortDate(activeBar.date)}
            </span>
            <span
              className={cn(
                "text-[10px] font-medium",
                activeBar.status === "up" && "text-[var(--status-up)]",
                activeBar.status === "degraded" && "text-[var(--status-degraded)]",
                activeBar.status === "down" && "text-[var(--status-down)]",
                activeBar.status === "maintenance" && "text-[var(--status-maintenance)]",
                activeBar.status === "no_data" && "text-muted",
              )}
            >
              {getBarLabel(activeBar.status)}
            </span>
          </div>
          {activeBar.status === "no_data" || activeBar.total_checks === 0 ? (
            <p className="mt-1 text-[11px] text-muted">No checks recorded</p>
          ) : (
            <div className="mt-1.5 grid grid-cols-3 gap-2 border-t border-border pt-1.5 font-mono text-[11px] tabular-nums">
              <div>
                <div className="text-[9px] uppercase tracking-wider text-muted font-sans">
                  Uptime
                </div>
                <div className="font-medium text-ink">
                  {formatUptime(activeBar.uptime_pct, 2)}
                </div>
              </div>
              <div>
                <div className="text-[9px] uppercase tracking-wider text-muted font-sans">
                  Failed
                </div>
                <div
                  className={cn(
                    "font-medium",
                    activeBar.failed_checks > 0
                      ? "text-[var(--status-down)]"
                      : "text-ink",
                  )}
                >
                  {activeBar.failed_checks}
                </div>
              </div>
              <div>
                <div className="text-[9px] uppercase tracking-wider text-muted font-sans">
                  Latency
                </div>
                <div className="font-medium text-ink">
                  {formatLatency(activeBar.avg_latency_ms)}
                </div>
              </div>
            </div>
          )}
        </div>
      )}

      <div
        className={cn(
          "flex items-end w-full",
          compact ? "gap-[1.5px]" : "gap-[2px]",
          heightClass,
        )}
        onMouseLeave={() => setHoveredIdx(null)}
        role="img"
        aria-label={`${days}-day uptime history`}
      >
        {normalizedBars.map((bar, idx) => {
          const isHovered = hoveredIdx === idx;
          return (
            <button
              key={`${bar.date}-${idx}`}
              type="button"
              onMouseEnter={() => setHoveredIdx(idx)}
              onFocus={() => setHoveredIdx(idx)}
              onBlur={() => setHoveredIdx(null)}
              title={
                compact
                  ? `${bar.date}: ${bar.status === "no_data" ? "No data" : `${formatUptime(bar.uptime_pct, 2)} (${bar.failed_checks} failed)`}`
                  : undefined
              }
              aria-label={`${formatShortDate(bar.date)}: ${getBarLabel(bar.status)}`}
              className={cn(
                "flex-1 min-w-[2px] h-full rounded-[2px] transition-all duration-150 focus:outline-none focus-visible:ring-1 focus-visible:ring-ink",
                getBarColor(bar.status),
                bar.status === "no_data" ? "opacity-55" : "opacity-90",
                isHovered && "opacity-100 -translate-y-0.5 scale-x-[1.15]",
              )}
            />
          );
        })}
      </div>

      {showLabels && (
        <div className="mt-1.5 flex items-center justify-between text-[11px] text-muted">
          <span>{days} days ago</span>
          <span className="h-px flex-1 mx-3 bg-border" />
          <span>Today</span>
        </div>
      )}
    </div>
  );
}

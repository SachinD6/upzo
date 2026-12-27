"use client";

import {
  Area,
  AreaChart,
  CartesianGrid,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";
import { formatDateTime, formatLatency, formatUptime } from "@/lib/utils";
import type { RollupPoint } from "@/lib/types";

interface TooltipPayloadItem {
  payload?: RollupPoint;
}

function CustomTooltip({
  active,
  payload,
}: {
  active?: boolean;
  payload?: TooltipPayloadItem[];
}) {
  if (!active || !payload?.length) return null;
  const pt = payload[0]?.payload;
  if (!pt) return null;

  return (
    <div className="rounded-lg border border-border bg-elevated px-3 py-2 shadow-[var(--shadow-md)]">
      <div className="text-[11px] font-medium text-ink">
        {formatDateTime(pt.bucket)}
      </div>
      <div className="mt-1.5 space-y-1 font-mono text-[11px] tabular-nums">
        <div className="flex items-center justify-between gap-5">
          <span className="flex items-center gap-1.5 text-secondary font-sans">
            <span className="h-1.5 w-1.5 rounded-full bg-[var(--status-up)]" />
            Average
          </span>
          <span className="font-medium text-ink">
            {formatLatency(pt.avg_latency_ms)}
          </span>
        </div>
        <div className="flex items-center justify-between gap-5">
          <span className="flex items-center gap-1.5 text-secondary font-sans">
            <span className="h-1.5 w-1.5 rounded-full bg-[var(--status-degraded)]" />
            p95
          </span>
          <span className="font-medium text-ink">
            {formatLatency(pt.p95_latency_ms)}
          </span>
        </div>
        <div className="flex items-center justify-between gap-5 border-t border-border pt-1">
          <span className="text-muted font-sans">Uptime</span>
          <span className="text-ink">{formatUptime(pt.uptime_pct, 2)}</span>
        </div>
        <div className="flex items-center justify-between gap-5">
          <span className="text-muted font-sans">Checks</span>
          <span className="text-secondary">
            {pt.ok_checks}/{pt.total_checks}
          </span>
        </div>
      </div>
    </div>
  );
}

export function LatencyChart({ data }: { data: RollupPoint[] }) {
  if (!data.length) {
    return (
      <div className="flex h-60 items-center justify-center rounded-lg border border-dashed border-border bg-subtle/40 text-xs text-muted">
        Not enough telemetry points yet to plot latency.
      </div>
    );
  }

  return (
    <div className="h-64 w-full">
      <ResponsiveContainer width="100%" height="100%">
        <AreaChart
          data={data}
          margin={{ top: 8, right: 8, left: -12, bottom: 0 }}
        >
          <defs>
            <linearGradient id="upzoAvgGrad" x1="0" y1="0" x2="0" y2="1">
              <stop offset="5%" stopColor="var(--status-up)" stopOpacity={0.22} />
              <stop offset="95%" stopColor="var(--status-up)" stopOpacity={0.01} />
            </linearGradient>
            <linearGradient id="upzoP95Grad" x1="0" y1="0" x2="0" y2="1">
              <stop offset="5%" stopColor="var(--status-degraded)" stopOpacity={0.14} />
              <stop offset="95%" stopColor="var(--status-degraded)" stopOpacity={0.0} />
            </linearGradient>
          </defs>
          <CartesianGrid
            strokeDasharray="3 3"
            vertical={false}
            stroke="var(--border)"
          />
          <XAxis
            dataKey="bucket"
            tickLine={false}
            axisLine={false}
            minTickGap={42}
            tickFormatter={(val: string) => {
              const d = new Date(val);
              if (Number.isNaN(d.getTime())) return val;
              return `${String(d.getHours()).padStart(2, "0")}:${String(d.getMinutes()).padStart(2, "0")}`;
            }}
          />
          <YAxis
            tickLine={false}
            axisLine={false}
            tickFormatter={(v: number) => `${Math.round(v)}ms`}
            width={56}
          />
          <Tooltip
            content={<CustomTooltip />}
            cursor={{ stroke: "var(--border-strong)", strokeDasharray: "3 3" }}
          />
          <Area
            type="monotone"
            dataKey="p95_latency_ms"
            stroke="var(--status-degraded)"
            strokeWidth={1.3}
            strokeDasharray="4 3"
            fill="url(#upzoP95Grad)"
            isAnimationActive={false}
          />
          <Area
            type="monotone"
            dataKey="avg_latency_ms"
            stroke="var(--status-up)"
            strokeWidth={1.8}
            fill="url(#upzoAvgGrad)"
            isAnimationActive={false}
          />
        </AreaChart>
      </ResponsiveContainer>
    </div>
  );
}

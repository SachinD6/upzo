"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import {
  ArrowLeft,
  ChevronDown,
  ChevronRight,
  Pencil,
  Play,
  ShieldCheck,
  Terminal,
  Trash2,
} from "lucide-react";
import { api } from "@/lib/api";
import {
  buildApiUrl,
  cn,
  daysUntil,
  formatDateTime,
  formatInterval,
  formatLatency,
  formatRelativeTime,
  formatUptime,
} from "@/lib/utils";
import { INCIDENT_STATUS_META, MONITOR_TYPE_LABELS } from "@/lib/status";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { StatusPill } from "@/components/ui/status-dot";
import { Switch } from "@/components/ui/switch";
import { CopyButton } from "@/components/ui/copy-button";
import { UptimeBars } from "@/components/ui/uptime-bars";
import { LatencyChart } from "@/components/charts/latency-chart";
import {
  TimingWaterfall,
  WaterfallLegend,
} from "@/components/charts/timing-waterfall";
import { Skeleton, KpiGridSkeleton } from "@/components/ui/skeleton";
import { ErrorState } from "@/components/ui/error-state";
import { MonitorDrawer } from "@/components/monitors/monitor-drawer";
import { useToast } from "@/components/ui/toast";
import { useStreamListener } from "@/components/events-context";
import type { MonitorDetailResponse } from "@/lib/types";

export default function MonitorDetailPage() {
  const params = useParams<{ id: string }>();
  const router = useRouter();
  const toast = useToast();
  const id = params.id;

  const [detail, setDetail] = useState<MonitorDetailResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [running, setRunning] = useState(false);
  const [editOpen, setEditOpen] = useState(false);
  const [expandedRow, setExpandedRow] = useState<string | null>(null);

  const loadDetail = useCallback(
    async (quiet = false) => {
      if (!id) return;
      if (!quiet) setLoading(true);
      try {
        const res = await api.getMonitor(id);
        setDetail(res);
        setError(null);
      } catch (err) {
        setError(
          err instanceof Error ? err.message : "Failed to load monitor.",
        );
      } finally {
        setLoading(false);
      }
    },
    [id],
  );

  useEffect(() => {
    loadDetail();
  }, [loadDetail]);

  useStreamListener((evt) => {
    if (evt.type === "check_result" || evt.type === "monitor_status") {
      loadDetail(true);
    }
  });

  const monitor = detail?.monitor;

  const uptime90d = useMemo(() => {
    const bars = detail?.bars ?? [];
    const active = bars.filter((b) => b.total_checks > 0);
    if (!active.length) return null;
    const avg =
      active.reduce((sum, b) => sum + b.uptime_pct, 0) / active.length;
    return avg;
  }, [detail?.bars]);

  const avgLatency = useMemo(() => {
    const rollups = detail?.rollups ?? [];
    if (rollups.length) {
      return (
        rollups.reduce((sum, r) => sum + r.avg_latency_ms, 0) / rollups.length
      );
    }
    return monitor?.last_latency_ms ?? null;
  }, [detail?.rollups, monitor?.last_latency_ms]);

  const maxRegionLatency = useMemo(() => {
    const regions = detail?.regions ?? [];
    return regions.reduce((max, r) => Math.max(max, r.latency_ms), 1);
  }, [detail?.regions]);

  const handleRunCheck = async () => {
    if (!monitor) return;
    setRunning(true);
    try {
      const result = await api.runCheck(monitor.id);
      toast.success(
        result.ok ? "Check succeeded" : "Check failed",
        `${result.region} · ${formatLatency(result.latency_ms)}`,
      );
      loadDetail(true);
    } catch (err) {
      toast.error(
        "Check failed",
        err instanceof Error ? err.message : undefined,
      );
    } finally {
      setRunning(false);
    }
  };

  const handleTogglePause = async (active: boolean) => {
    if (!monitor) return;
    try {
      await api.pauseMonitor(monitor.id, !active);
      toast.success(!active ? "Monitor paused" : "Monitor resumed", monitor.name);
      loadDetail(true);
    } catch (err) {
      toast.error(
        "Could not update monitor",
        err instanceof Error ? err.message : undefined,
      );
    }
  };

  const handleDelete = async () => {
    if (!monitor) return;
    if (!window.confirm(`Delete monitor "${monitor.name}"?`)) return;
    try {
      await api.deleteMonitor(monitor.id);
      toast.success("Monitor deleted", monitor.name);
      router.replace("/monitors");
    } catch (err) {
      toast.error(
        "Delete failed",
        err instanceof Error ? err.message : undefined,
      );
    }
  };

  if (loading) {
    return (
      <div className="space-y-6">
        <Skeleton className="h-7 w-56" />
        <KpiGridSkeleton count={6} />
        <Skeleton className="h-32 rounded-xl" />
        <Skeleton className="h-72 rounded-xl" />
      </div>
    );
  }

  if (error || !monitor) {
    return (
      <div className="space-y-4">
        <Link
          href="/monitors"
          className="inline-flex items-center gap-1.5 text-xs text-secondary hover:text-ink"
        >
          <ArrowLeft className="h-3.5 w-3.5" strokeWidth={1.6} />
          Back to monitors
        </Link>
        <ErrorState
          title="Monitor unavailable"
          message={error ?? "Monitor not found."}
          onRetry={() => loadDetail()}
        />
      </div>
    );
  }

  const tlsDays = daysUntil(monitor.last_tls_expiry);
  const badgeUrl =
    typeof window !== "undefined"
      ? `${window.location.origin}${buildApiUrl(`/api/v1/public/badge/${monitor.slug}.svg`)}`
      : buildApiUrl(`/api/v1/public/badge/${monitor.slug}.svg`);
  const heartbeatUrl = monitor.heartbeat_token
    ? typeof window !== "undefined"
      ? `${window.location.origin}${buildApiUrl(`/api/v1/heartbeat/${monitor.heartbeat_token}`)}`
      : buildApiUrl(`/api/v1/heartbeat/${monitor.heartbeat_token}`)
    : null;
  const isLocalOrigin =
    typeof window !== "undefined" &&
    ["localhost", "127.0.0.1", "::1", "[::1]"].includes(window.location.hostname);

  return (
    <div className="space-y-6 animate-fade-in">
      {/* Breadcrumb + Header */}
      <div className="space-y-3">
        <Link
          href="/monitors"
          className="inline-flex items-center gap-1.5 text-xs font-medium text-secondary hover:text-ink transition-colors"
        >
          <ArrowLeft className="h-3.5 w-3.5" strokeWidth={1.6} />
          Monitors
        </Link>

        <div className="flex flex-col lg:flex-row lg:items-start justify-between gap-4">
          <div className="min-w-0">
            <div className="flex flex-wrap items-center gap-2.5">
              <h1 className="text-xl font-semibold tracking-tight text-ink">
                {monitor.name}
              </h1>
              <StatusPill status={monitor.status} />
              <span className="rounded border border-border bg-subtle px-1.5 py-0.5 font-mono text-[10px] uppercase text-secondary">
                {MONITOR_TYPE_LABELS[monitor.type]}
              </span>
            </div>
            <div className="mt-1.5 flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-secondary">
              <span className="font-mono text-ink/90 break-all">
                {monitor.target}
              </span>
              <span className="text-muted">·</span>
              <span>
                Checked{" "}
                <span className="font-mono text-ink">
                  {formatRelativeTime(monitor.last_checked_at)}
                </span>
              </span>
              <span className="text-muted">·</span>
              <span>Every {formatInterval(monitor.interval_seconds)}</span>
            </div>
          </div>

          <div className="flex flex-wrap items-center gap-2 shrink-0">
            <div className="flex items-center gap-2 rounded-lg border border-border bg-surface px-2.5 h-8">
              <span className="text-xs text-secondary">
                {monitor.paused ? "Paused" : "Active"}
              </span>
              <Switch
                size="sm"
                checked={!monitor.paused}
                onCheckedChange={handleTogglePause}
                label="Toggle monitor active"
              />
            </div>
            <CopyButton
              value={`![${monitor.name}](${badgeUrl})`}
              label="Badge SVG"
              size="sm"
            />
            <Button
              variant="outline"
              size="sm"
              onClick={() => setEditOpen(true)}
            >
              <Pencil className="h-3.5 w-3.5" strokeWidth={1.5} />
              Edit
            </Button>
            <Button
              variant="primary"
              size="sm"
              loading={running}
              disabled={monitor.type === "heartbeat"}
              onClick={handleRunCheck}
            >
              <Play className="h-3.5 w-3.5" strokeWidth={1.6} />
              Run check
            </Button>
            <Button
              variant="ghost"
              size="icon"
              className="hover:text-[var(--status-down)]"
              onClick={handleDelete}
              aria-label="Delete monitor"
              title="Delete monitor"
            >
              <Trash2 className="h-3.5 w-3.5" strokeWidth={1.5} />
            </Button>
          </div>
        </div>
      </div>

      {isLocalOrigin && (
        <p className="rounded-lg border border-border bg-subtle/60 px-3 py-2 text-xs text-secondary">
          You are viewing Upzo on localhost. Copied badge links use this address and only work on this machine. Open Upzo through its public domain before sharing a badge.
        </p>
      )}

      {/* KPI row */}
      <div className="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-6 gap-3">
        <MetricCard
          label="Uptime 24h"
          value={formatUptime(monitor.uptime_24h, 3)}
        />
        <MetricCard
          label="Uptime 30d"
          value={formatUptime(monitor.uptime_30d, 3)}
        />
        <MetricCard
          label="Uptime 90d"
          value={formatUptime(uptime90d, 3)}
        />
        <MetricCard label="Avg latency" value={formatLatency(avgLatency)} />
        <MetricCard
          label="SSL expiry"
          value={
            tlsDays === null
              ? "—"
              : tlsDays < 0
                ? "Expired"
                : `${tlsDays}d`
          }
          accent={
            tlsDays !== null && tlsDays <= 7
              ? "down"
              : tlsDays !== null && tlsDays <= 14
                ? "degraded"
                : undefined
          }
        />
        <MetricCard
          label="Quorum rule"
          value={`${monitor.quorum_threshold}/${Math.max(1, monitor.regions?.length ?? 1)}`}
          hint={`${monitor.failure_threshold} fail · ${monitor.recovery_threshold} rec`}
        />
      </div>

      {/* Heartbeat snippet */}
      {monitor.type === "heartbeat" && heartbeatUrl && (
        <section className="rounded-xl border border-border bg-surface p-4 space-y-2.5">
          <div className="flex items-center justify-between gap-3">
            <div className="flex items-center gap-2 text-sm font-semibold text-ink">
              <Terminal className="h-4 w-4 text-secondary" strokeWidth={1.6} />
              Heartbeat ping endpoint
            </div>
            <CopyButton
              value={`curl -fsS -X POST "${heartbeatUrl}"`}
              label="Copy curl"
            />
          </div>
          <p className="text-xs text-secondary">
            Send an inbound GET or POST request from your cron job, worker, or backup script every{" "}
            <span className="font-mono text-ink">
              {formatInterval(monitor.interval_seconds)}
            </span>
            .
          </p>
          <pre className="overflow-x-auto rounded-lg border border-border bg-canvas px-3.5 py-2.5 font-mono text-xs text-ink">
            {`curl -fsS -X POST "${heartbeatUrl}"`}
          </pre>
        </section>
      )}

      {/* 90-day uptime bars */}
      <section className="rounded-xl border border-border bg-surface p-5 space-y-3">
        <div className="flex items-center justify-between gap-2">
          <h2 className="text-sm font-semibold text-ink">
            90-day uptime history
          </h2>
          <span className="font-mono text-xs font-medium text-ink tabular-nums">
            {formatUptime(uptime90d, 3)}
          </span>
        </div>
        <UptimeBars bars={detail?.bars} days={90} heightClass="h-9" />
      </section>

      {/* Latency chart */}
      <section className="rounded-xl border border-border bg-surface p-5 space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <h2 className="text-sm font-semibold text-ink">Response time</h2>
            <p className="text-xs text-secondary mt-0.5">
              Aggregated average and p95 latency rollups.
            </p>
          </div>
          <div className="flex items-center gap-4 text-[11px] text-secondary">
            <span className="inline-flex items-center gap-1.5">
              <span className="h-2 w-2 rounded-full bg-[var(--status-up)]" />
              Average
            </span>
            <span className="inline-flex items-center gap-1.5">
              <span className="h-0.5 w-3 border-t border-dashed border-[var(--status-degraded)]" />
              p95
            </span>
          </div>
        </div>
        <LatencyChart data={detail?.rollups ?? []} />
      </section>

      {/* Region comparison + timing waterfall */}
      <section className="rounded-xl border border-border bg-surface overflow-hidden">
        <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-2 border-b border-border px-5 py-3.5">
          <div>
            <h2 className="text-sm font-semibold text-ink">
              Regional timing waterfall
            </h2>
            <p className="text-xs text-secondary mt-0.5">
              Latest phase breakdown from each probe region.
            </p>
          </div>
          <WaterfallLegend />
        </div>

        {(detail?.regions ?? []).length === 0 ? (
          <div className="px-5 py-10 text-center text-xs text-muted">
            No regional probe results recorded yet.
          </div>
        ) : (
          <div className="divide-y divide-border">
            {(detail?.regions ?? []).map((region) => (
              <div key={region.region} className="px-5 py-4 space-y-2.5">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="flex items-center gap-2.5">
                    <span className="font-mono text-xs font-semibold text-ink">
                      {region.region}
                    </span>
                    <StatusPill
                      status={region.ok ? "up" : "down"}
                      label={
                        region.ok
                          ? region.status_code
                            ? `OK · ${region.status_code}`
                            : "OK"
                          : region.status_code
                            ? `Fail · ${region.status_code}`
                            : "Failed"
                      }
                      pulse={false}
                    />
                    {region.tls_expiry && (
                      <span className="inline-flex items-center gap-1 text-[11px] text-muted">
                        <ShieldCheck className="h-3 w-3" strokeWidth={1.6} />
                        TLS {daysUntil(region.tls_expiry)}d
                      </span>
                    )}
                  </div>
                  <div className="flex items-center gap-3 font-mono text-xs tabular-nums">
                    <span className="text-ink font-semibold">
                      {formatLatency(region.latency_ms)}
                    </span>
                    <span className="text-muted text-[11px]">
                      {formatRelativeTime(region.checked_at)}
                    </span>
                  </div>
                </div>
                <TimingWaterfall
                  timing={region}
                  maxTotalMs={maxRegionLatency}
                />
                {region.error_message && (
                  <p className="font-mono text-[11px] text-[var(--status-down)] break-all">
                    {region.error_message}
                  </p>
                )}
              </div>
            ))}
          </div>
        )}
      </section>

      {/* Bottom split: Recent checks + Monitor incidents */}
      <div className="grid grid-cols-1 xl:grid-cols-3 gap-5">
        <section className="xl:col-span-2 rounded-xl border border-border bg-surface overflow-hidden">
          <div className="border-b border-border px-5 py-3.5">
            <h2 className="text-sm font-semibold text-ink">Recent checks</h2>
          </div>
          {(detail?.recent_results ?? []).length === 0 ? (
            <div className="px-5 py-10 text-center text-xs text-muted">
              No checks recorded yet.
            </div>
          ) : (
            <div className="divide-y divide-border">
              {(detail?.recent_results ?? []).slice(0, 25).map((r, idx) => {
                const key = `${r.time}-${r.region}-${idx}`;
                const isOpen = expandedRow === key;
                const hasDetails = Boolean(
                  r.error_message || (r.meta && Object.keys(r.meta).length > 0),
                );
                return (
                  <div key={key}>
                    <button
                      type="button"
                      onClick={() => setExpandedRow(isOpen ? null : key)}
                      className="flex w-full items-center gap-3 px-4 py-2.5 text-left hover:bg-subtle/50 transition-colors cursor-pointer"
                    >
                      <span className="text-muted w-3.5 shrink-0">
                        {hasDetails ? (
                          isOpen ? (
                            <ChevronDown className="h-3.5 w-3.5" />
                          ) : (
                            <ChevronRight className="h-3.5 w-3.5" />
                          )
                        ) : null}
                      </span>
                      <span
                        className={cn(
                          "h-2 w-2 rounded-full shrink-0",
                          r.ok
                            ? "bg-[var(--status-up)]"
                            : "bg-[var(--status-down)]",
                        )}
                      />
                      <span className="font-mono text-[11px] text-secondary w-36 shrink-0 tabular-nums">
                        {formatDateTime(r.time)}
                      </span>
                      <span className="rounded bg-subtle px-1.5 py-0.5 font-mono text-[10px] text-secondary shrink-0">
                        {r.region}
                      </span>
                      <span className="font-mono text-xs text-ink shrink-0 w-10">
                        {r.status_code || "—"}
                      </span>
                      <span className="truncate text-[11px] text-[var(--status-down)] flex-1">
                        {r.error_message || ""}
                      </span>
                      <span className="font-mono text-xs tabular-nums text-ink shrink-0">
                        {formatLatency(r.latency_ms)}
                      </span>
                    </button>
                    {isOpen && (
                      <div className="border-t border-border bg-canvas/60 px-5 py-3 space-y-2.5">
                        <TimingWaterfall timing={r} />
                        {r.error_message && (
                          <div className="rounded-lg border border-[var(--status-down-border)] bg-[var(--status-down-soft)] px-3 py-2 font-mono text-[11px] text-[var(--status-down)] break-all">
                            {r.error_message}
                          </div>
                        )}
                        {r.meta && Object.keys(r.meta).length > 0 && (
                          <pre className="overflow-x-auto rounded-lg border border-border bg-surface p-3 font-mono text-[11px] text-secondary">
                            {JSON.stringify(r.meta, null, 2)}
                          </pre>
                        )}
                      </div>
                    )}
                  </div>
                );
              })}
            </div>
          )}
        </section>

        <section className="rounded-xl border border-border bg-surface overflow-hidden h-fit">
          <div className="border-b border-border px-4 py-3.5">
            <h2 className="text-sm font-semibold text-ink">Incidents</h2>
          </div>
          {(detail?.incidents ?? []).length === 0 ? (
            <div className="px-4 py-10 text-center text-xs text-muted">
              No incidents for this monitor.
            </div>
          ) : (
            <div className="divide-y divide-border">
              {(detail?.incidents ?? []).map((inc) => (
                <Link
                  key={inc.id}
                  href={`/incidents?id=${inc.id}`}
                  className="block px-4 py-3 hover:bg-subtle/50 transition-colors"
                >
                  <div className="flex items-center justify-between gap-2">
                    <span className="text-[13px] font-medium text-ink truncate">
                      {inc.title}
                    </span>
                    <Badge
                      variant={
                        inc.status === "resolved"
                          ? "up"
                          : inc.status === "monitoring"
                            ? "maintenance"
                            : "down"
                      }
                    >
                      {INCIDENT_STATUS_META[inc.status].label}
                    </Badge>
                  </div>
                  <div className="mt-1 font-mono text-[11px] text-muted tabular-nums">
                    {formatDateTime(inc.started_at)}
                  </div>
                </Link>
              ))}
            </div>
          )}
        </section>
      </div>

      <MonitorDrawer
        open={editOpen}
        onClose={() => setEditOpen(false)}
        monitor={monitor}
        onSaved={() => loadDetail(true)}
      />
    </div>
  );
}

function MetricCard({
  label,
  value,
  hint,
  accent,
}: {
  label: string;
  value: string;
  hint?: string;
  accent?: "degraded" | "down";
}) {
  return (
    <div className="rounded-xl border border-border bg-surface p-3.5">
      <div className="text-[11px] font-medium text-muted">{label}</div>
      <div
        className={cn(
          "mt-1 font-mono text-lg font-semibold tabular-nums tracking-tight",
          accent === "down"
            ? "text-[var(--status-down)]"
            : accent === "degraded"
              ? "text-[var(--status-degraded)]"
              : "text-ink",
        )}
      >
        {value}
      </div>
      {hint && <div className="mt-0.5 text-[10px] text-muted">{hint}</div>}
    </div>
  );
}

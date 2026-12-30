"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import {
  Activity,
  ArrowLeft,
  CalendarClock,
  ChevronDown,
  ChevronRight,
  Clock,
  ExternalLink,
  Gauge,
  Globe,
  HeartPulse,
  Info,
  Layers,
  Pause,
  Pencil,
  Play,
  Plug,
  Radio,
  Server,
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
import { INCIDENT_STATUS_META } from "@/lib/status";
import { PageHeader } from "@/components/ui/page-header";
import {
  StatTile,
  Surface,
  SurfaceHeader,
  SurfaceSection,
  type StatTileTone,
} from "@/components/ui/surface";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { StatusPill } from "@/components/ui/status-dot";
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
import { useAuth } from "@/components/providers";
import { canMutate } from "@/lib/roles";
import type { MonitorDetailResponse, MonitorType } from "@/lib/types";

const CHECK_TYPE_META: Record<
  MonitorType,
  { code: string; icon: React.ComponentType<{ className?: string; strokeWidth?: number }> }
> = {
  http: { code: "HTTP", icon: Globe },
  tcp: { code: "TCP", icon: Plug },
  dns: { code: "DNS", icon: Server },
  tls: { code: "TLS", icon: ShieldCheck },
  ping: { code: "PING", icon: Radio },
  domain: { code: "DOMAIN", icon: CalendarClock },
  heartbeat: { code: "HEARTBEAT", icon: HeartPulse },
};

function uptimeTone(pct?: number | null): StatTileTone {
  if (pct === undefined || pct === null || Number.isNaN(pct)) return "default";
  if (pct >= 99.5) return "up";
  if (pct >= 95) return "degraded";
  return "down";
}

export default function MonitorDetailPage() {
  const params = useParams<{ id: string }>();
  const router = useRouter();
  const toast = useToast();
  const { user } = useAuth();
  const writable = canMutate(user?.role);
  const id = params.id;

  const [detail, setDetail] = useState<MonitorDetailResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [running, setRunning] = useState(false);
  const [togglingPause, setTogglingPause] = useState(false);
  const [editOpen, setEditOpen] = useState(false);
  const [deleteOpen, setDeleteOpen] = useState(false);
  const [deleting, setDeleting] = useState(false);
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
      const data = evt.data as
        | { monitor_id?: string; id?: string }
        | null
        | undefined;
      const evtMonitorId =
        evt.type === "check_result"
          ? data?.monitor_id
          : (data?.id ?? data?.monitor_id);
      if (evtMonitorId && evtMonitorId !== id) return;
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

  const p95Latency = useMemo(() => {
    const rollups = detail?.rollups ?? [];
    if (!rollups.length) return null;
    return Math.max(...rollups.map((r) => r.p95_latency_ms));
  }, [detail?.rollups]);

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

  const handleTogglePause = async () => {
    if (!monitor) return;
    const nextPaused = !monitor.paused;
    setTogglingPause(true);
    try {
      await api.pauseMonitor(monitor.id, nextPaused);
      toast.success(
        nextPaused ? "Monitor paused" : "Monitor resumed",
        monitor.name,
      );
      await loadDetail(true);
    } catch (err) {
      toast.error(
        "Could not update monitor",
        err instanceof Error ? err.message : undefined,
      );
    } finally {
      setTogglingPause(false);
    }
  };

  const handleConfirmDelete = async () => {
    if (!monitor) return;
    setDeleting(true);
    try {
      await api.deleteMonitor(monitor.id);
      toast.success("Monitor deleted", monitor.name);
      setDeleteOpen(false);
      router.replace("/monitors");
    } catch (err) {
      toast.error(
        "Delete failed",
        err instanceof Error ? err.message : undefined,
      );
    } finally {
      setDeleting(false);
    }
  };

  if (loading) {
    return (
      <div className="space-y-6">
        <Skeleton className="h-8 w-64" />
        <KpiGridSkeleton count={4} />
        <Skeleton className="h-36 rounded-2xl" />
        <Skeleton className="h-72 rounded-2xl" />
      </div>
    );
  }

  if (error || !monitor) {
    return (
      <div className="space-y-4">
        <Link
          href="/monitors"
          className="inline-flex items-center gap-1.5 text-xs font-medium text-secondary hover:text-ink transition-colors"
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

  const typeMeta = CHECK_TYPE_META[monitor.type] ?? CHECK_TYPE_META.http;
  const TypeIcon = typeMeta.icon;

  const expiryDays = daysUntil(monitor.last_tls_expiry);
  const warnDays = monitor.tls_warn_days || 14;
  const isHttpTarget = /^https?:\/\//i.test(monitor.target);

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
    ["localhost", "127.0.0.1", "::1", "[::1]"].includes(
      window.location.hostname,
    );

  // Contextual 4th StatTile
  const contextualTile = (() => {
    if (monitor.type === "http" || monitor.type === "tls") {
      const tone: StatTileTone =
        expiryDays === null
          ? "default"
          : expiryDays <= 7
            ? "down"
            : expiryDays <= warnDays
              ? "degraded"
              : "up";
      return {
        label: "TLS Expiry",
        value:
          expiryDays === null
            ? "-"
            : expiryDays < 0
              ? "Expired"
              : `${expiryDays}d`,
        tone,
        hint:
          expiryDays === null
            ? `Warn threshold ${warnDays}d`
            : `Warn below ${warnDays}d`,
        icon: <ShieldCheck className="h-3.5 w-3.5" strokeWidth={1.6} />,
      };
    }

    if (monitor.type === "domain") {
      const tone: StatTileTone =
        expiryDays === null
          ? "default"
          : expiryDays <= 7
            ? "down"
            : expiryDays <= warnDays
              ? "degraded"
              : "up";
      return {
        label: "Domain Expiry",
        value:
          expiryDays === null
            ? "-"
            : expiryDays < 0
              ? "Expired"
              : `${expiryDays}d`,
        tone,
        hint: `RDAP warn below ${warnDays}d`,
        icon: <CalendarClock className="h-3.5 w-3.5" strokeWidth={1.6} />,
      };
    }

    if (monitor.type === "heartbeat") {
      const effectiveGrace =
        monitor.heartbeat_grace_seconds > 0
          ? monitor.heartbeat_grace_seconds
          : Math.max(1, Math.floor(monitor.interval_seconds / 2));
      return {
        label: "Heartbeat Grace",
        value: formatInterval(effectiveGrace),
        tone: "default" as StatTileTone,
        hint: `Expected every ${formatInterval(monitor.interval_seconds)}`,
        icon: <HeartPulse className="h-3.5 w-3.5" strokeWidth={1.6} />,
      };
    }

    return {
      label: "Quorum Rule",
      value: `${monitor.quorum_threshold}/${Math.max(1, monitor.regions?.length ?? 1)}`,
      tone: "default" as StatTileTone,
      hint: `${monitor.failure_threshold} fail, ${monitor.recovery_threshold} recovery`,
      icon: <Layers className="h-3.5 w-3.5" strokeWidth={1.6} />,
    };
  })();

  const recentResults = detail?.recent_results ?? [];
  const monitorIncidents = detail?.incidents ?? [];

  return (
    <div className="space-y-6 animate-fade-in">
      <PageHeader
        eyebrow={
          <Link
            href="/monitors"
            className="inline-flex items-center gap-1.5 text-xs font-medium text-secondary hover:text-ink transition-colors"
          >
            <ArrowLeft className="h-3.5 w-3.5" strokeWidth={1.6} />
            Monitors
          </Link>
        }
        title={monitor.name}
        badge={
          <div className="flex items-center gap-2">
            <StatusPill status={monitor.status} />
            <span className="inline-flex items-center gap-1 rounded-md border border-border bg-subtle px-1.5 py-0.5 font-mono text-[10px] font-medium uppercase tracking-[0.03em] text-secondary">
              <TypeIcon className="h-3 w-3 text-muted" strokeWidth={1.6} />
              {typeMeta.code}
            </span>
          </div>
        }
        description={
          <span className="flex flex-wrap items-center gap-x-2.5 gap-y-1 text-[12.5px]">
            {isHttpTarget ? (
              <a
                href={monitor.target}
                target="_blank"
                rel="noopener noreferrer"
                className="inline-flex items-center gap-1 font-mono text-ink/90 hover:underline underline-offset-2 break-all"
              >
                {monitor.target}
                <ExternalLink className="h-3 w-3 text-muted shrink-0" strokeWidth={1.6} />
              </a>
            ) : (
              <span className="font-mono text-ink/90 break-all">
                {monitor.target}
              </span>
            )}
            <span className="text-muted">·</span>
            <span>
              Checked{" "}
              <span className="font-mono text-ink">
                {formatRelativeTime(monitor.last_checked_at)}
              </span>
            </span>
            <span className="text-muted">·</span>
            <span>Every {formatInterval(monitor.interval_seconds)}</span>
          </span>
        }
        actions={
          <>
            {writable && (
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
            )}
            {writable && (
              <Button
                variant="outline"
                size="sm"
                loading={togglingPause}
                onClick={handleTogglePause}
              >
                {monitor.paused ? (
                  <>
                    <Play className="h-3.5 w-3.5" strokeWidth={1.6} />
                    Resume
                  </>
                ) : (
                  <>
                    <Pause className="h-3.5 w-3.5" strokeWidth={1.6} />
                    Pause
                  </>
                )}
              </Button>
            )}
            {writable && (
              <Button
                variant="outline"
                size="sm"
                onClick={() => setEditOpen(true)}
              >
                <Pencil className="h-3.5 w-3.5" strokeWidth={1.5} />
                Edit
              </Button>
            )}
            <CopyButton
              value={`![${monitor.name}](${badgeUrl})`}
              label="Badge SVG"
              size="sm"
            />
            {writable && (
              <Button
                variant="ghost"
                size="icon"
                className="hover:text-[var(--status-down)]"
                onClick={() => setDeleteOpen(true)}
                aria-label="Delete monitor"
                title="Delete monitor"
              >
                <Trash2 className="h-3.5 w-3.5" strokeWidth={1.5} />
              </Button>
            )}
          </>
        }
      />

      {isLocalOrigin && (
        <div className="flex items-start gap-2.5 rounded-xl border border-border bg-subtle/60 px-3.5 py-2.5 text-[12px] text-secondary leading-5">
          <Info className="h-4 w-4 shrink-0 text-muted mt-0.5" strokeWidth={1.6} />
          <p>
            You are viewing Upzo on localhost. Copied Badge SVG URLs point to this local address and only work on this machine. Open Upzo through its public domain before embedding badges externally.
          </p>
        </div>
      )}

      {/* 4-card StatTile KPI strip */}
      <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-3.5">
        <StatTile
          label="24h Uptime"
          value={formatUptime(monitor.uptime_24h, 3)}
          tone={uptimeTone(monitor.uptime_24h)}
          hint={
            uptime90d !== null
              ? `90d rolling: ${formatUptime(uptime90d, 3)}`
              : "Rolling 24h availability"
          }
          icon={<Activity className="h-3.5 w-3.5" strokeWidth={1.6} />}
        />
        <StatTile
          label="30d Uptime"
          value={formatUptime(monitor.uptime_30d, 3)}
          tone={uptimeTone(monitor.uptime_30d)}
          hint={`Check interval ${formatInterval(monitor.interval_seconds)}`}
          icon={<Clock className="h-3.5 w-3.5" strokeWidth={1.6} />}
        />
        <StatTile
          label="Avg Latency"
          value={formatLatency(avgLatency)}
          hint={
            p95Latency !== null
              ? `Peak p95: ${formatLatency(p95Latency)}`
              : `Latest: ${formatLatency(monitor.last_latency_ms)}`
          }
          icon={<Gauge className="h-3.5 w-3.5" strokeWidth={1.6} />}
        />
        <StatTile
          label={contextualTile.label}
          value={contextualTile.value}
          tone={contextualTile.tone}
          hint={contextualTile.hint}
          icon={contextualTile.icon}
        />
      </div>

      {/* Heartbeat curl snippet card */}
      {monitor.type === "heartbeat" && heartbeatUrl && (
        <Surface className="overflow-hidden">
          <SurfaceHeader
            icon={<Terminal className="h-4 w-4" strokeWidth={1.6} />}
            title="Heartbeat ping endpoint"
            description={`Send an inbound GET or POST ping from your cron job, worker, or backup script every ${formatInterval(monitor.interval_seconds)}.`}
            actions={
              <CopyButton
                value={`curl -fsS -X POST "${heartbeatUrl}"`}
                label="Copy curl"
                size="sm"
              />
            }
          />
          <SurfaceSection padding="md">
            <pre className="overflow-x-auto rounded-xl border border-border bg-canvas px-4 py-3 font-mono text-[12px] text-ink">
              {`curl -fsS -X POST "${heartbeatUrl}"`}
            </pre>
          </SurfaceSection>
        </Surface>
      )}

      {/* 90-day uptime history */}
      <Surface className="overflow-hidden">
        <SurfaceHeader
          title="90-day uptime history"
          description="Daily availability rollup across probe regions."
          actions={
            <span className="font-mono text-xs font-semibold text-ink tabular-nums">
              {formatUptime(uptime90d, 3)}
            </span>
          }
        />
        <SurfaceSection padding="md">
          <UptimeBars bars={detail?.bars} days={90} heightClass="h-9" />
        </SurfaceSection>
      </Surface>

      {/* Response latency */}
      <Surface className="overflow-hidden">
        <SurfaceHeader
          title="Response latency"
          description="Aggregated average and p95 latency rollups."
          actions={
            <div className="flex items-center gap-4 text-[11.5px] text-secondary">
              <span className="inline-flex items-center gap-1.5">
                <span className="h-2 w-2 rounded-full bg-[var(--status-up)]" />
                Average
              </span>
              <span className="inline-flex items-center gap-1.5">
                <span className="h-0.5 w-3 border-t border-dashed border-[var(--status-degraded)]" />
                p95
              </span>
            </div>
          }
        />
        <SurfaceSection padding="md">
          <LatencyChart data={detail?.rollups ?? []} />
        </SurfaceSection>
      </Surface>

      {/* Regional timing breakdown */}
      <Surface className="overflow-hidden">
        <SurfaceHeader
          title="Regional timing breakdown"
          description="Latest phase breakdown from each probe region."
          actions={<WaterfallLegend />}
        />

        {(detail?.regions ?? []).length === 0 ? (
          <div className="px-5 py-10 text-center text-xs text-muted">
            No regional probe results recorded yet.
          </div>
        ) : (
          <div className="divide-y divide-border">
            {(detail?.regions ?? []).map((region) => {
              const regionTlsDays = daysUntil(region.tls_expiry);
              return (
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
                      {regionTlsDays !== null && (
                        <span className="inline-flex items-center gap-1 text-[11px] text-muted">
                          <ShieldCheck className="h-3 w-3" strokeWidth={1.6} />
                          {monitor.type === "domain" ? "Domain" : "TLS"}{" "}
                          {regionTlsDays < 0 ? "expired" : `${regionTlsDays}d`}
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
              );
            })}
          </div>
        )}
      </Surface>

      {/* Recent checks + Monitor incidents */}
      <div className="grid grid-cols-1 xl:grid-cols-3 gap-5">
        <Surface className="xl:col-span-2 overflow-hidden">
          <SurfaceHeader
            title="Recent checks"
            description="Click any check to expand phase timing and failure evidence."
            badge={
              recentResults.length > 0 ? (
                <Badge variant="neutral" className="font-mono tabular-nums">
                  {Math.min(25, recentResults.length)}
                </Badge>
              ) : undefined
            }
          />
          {recentResults.length === 0 ? (
            <div className="px-5 py-10 text-center text-xs text-muted">
              No checks recorded yet.
            </div>
          ) : (
            <div className="divide-y divide-border">
              {recentResults.slice(0, 25).map((r, idx) => {
                const key = `${r.time}-${r.region}-${idx}`;
                const isOpen = expandedRow === key;
                return (
                  <div key={key}>
                    <button
                      type="button"
                      onClick={() => setExpandedRow(isOpen ? null : key)}
                      className="flex w-full items-center gap-3 px-4 py-2.5 text-left hover:bg-subtle/50 transition-colors cursor-pointer"
                    >
                      <span className="text-muted w-3.5 shrink-0">
                        {isOpen ? (
                          <ChevronDown className="h-3.5 w-3.5" />
                        ) : (
                          <ChevronRight className="h-3.5 w-3.5" />
                        )}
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
                      <span className="rounded-md bg-subtle px-1.5 py-0.5 font-mono text-[10px] text-secondary shrink-0">
                        {r.region}
                      </span>
                      <span className="font-mono text-xs text-ink shrink-0 w-10">
                        {r.status_code || "-"}
                      </span>
                      <span className="truncate text-[11px] text-[var(--status-down)] flex-1">
                        {r.error_message || ""}
                      </span>
                      <span className="font-mono text-xs tabular-nums text-ink shrink-0">
                        {formatLatency(r.latency_ms)}
                      </span>
                    </button>
                    {isOpen && (
                      <div className="border-t border-border bg-subtle/30 px-5 py-3.5 space-y-3">
                        <TimingWaterfall timing={r} />
                        {r.error_message && (
                          <div className="rounded-xl border border-[var(--status-down-border)] bg-[var(--status-down-soft)] px-3.5 py-2.5 font-mono text-[11px] text-[var(--status-down)] break-all">
                            {r.error_message}
                          </div>
                        )}
                        {r.meta && Object.keys(r.meta).length > 0 && (
                          <div className="space-y-1">
                            <div className="text-[11px] font-medium text-muted">
                              Failure evidence
                            </div>
                            <pre className="overflow-x-auto rounded-xl border border-border bg-surface p-3 font-mono text-[11px] text-secondary">
                              {JSON.stringify(r.meta, null, 2)}
                            </pre>
                          </div>
                        )}
                      </div>
                    )}
                  </div>
                );
              })}
            </div>
          )}
        </Surface>

        <Surface className="overflow-hidden h-fit">
          <SurfaceHeader
            title="Monitor incidents"
            badge={
              monitorIncidents.length > 0 ? (
                <Badge variant="neutral" className="font-mono tabular-nums">
                  {monitorIncidents.length}
                </Badge>
              ) : undefined
            }
          />
          {monitorIncidents.length === 0 ? (
            <div className="px-4 py-10 text-center text-xs text-muted">
              No incidents for this monitor.
            </div>
          ) : (
            <div className="divide-y divide-border">
              {monitorIncidents.map((inc) => (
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
        </Surface>
      </div>

      <MonitorDrawer
        open={editOpen}
        onClose={() => setEditOpen(false)}
        monitor={monitor}
        onSaved={() => loadDetail(true)}
      />

      <ConfirmDialog
        open={deleteOpen}
        onClose={() => setDeleteOpen(false)}
        onConfirm={handleConfirmDelete}
        title="Delete monitor"
        description={`Delete "${monitor.name}" and stop all scheduled checks? This action cannot be undone.`}
        confirmLabel="Delete monitor"
        variant="danger"
        loading={deleting}
      />
    </div>
  );
}

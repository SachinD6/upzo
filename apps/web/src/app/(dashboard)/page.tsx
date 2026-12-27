"use client";

import { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import {
  Activity,
  AlertTriangle,
  ArrowRight,
  ArrowUpRight,
  Check,
  Clock,
  Plus,
  RefreshCw,
} from "lucide-react";
import { api } from "@/lib/api";
import { useStreamListener } from "@/components/events-context";
import {
  cn,
  formatCompactNumber,
  formatDuration,
  formatLatency,
  formatRelativeTime,
  formatUptime,
} from "@/lib/utils";
import { INCIDENT_STATUS_META, MONITOR_TYPE_LABELS } from "@/lib/status";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { StatusDot, StatusPill } from "@/components/ui/status-dot";
import { KpiGridSkeleton, TableRowsSkeleton } from "@/components/ui/skeleton";
import { ErrorState } from "@/components/ui/error-state";
import { EmptyState } from "@/components/ui/empty-state";
import { LiveStreamBadge } from "@/components/app-shell";
import { MonitorDrawer } from "@/components/monitors/monitor-drawer";
import { useToast } from "@/components/ui/toast";
import type { Incident, Monitor, OverviewResponse } from "@/lib/types";

export default function OverviewPage() {
  const toast = useToast();
  const [overview, setOverview] = useState<OverviewResponse | null>(null);
  const [monitors, setMonitors] = useState<Monitor[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [ackingId, setAckingId] = useState<string | null>(null);

  const loadData = useCallback(async (quiet = false) => {
    if (!quiet) setLoading(true);
    try {
      const [ov, mon] = await Promise.all([
        api.overview(),
        api.listMonitors(),
      ]);
      setOverview(ov);
      setMonitors(mon.monitors ?? []);
      setError(null);
    } catch (err) {
      setError(
        err instanceof Error ? err.message : "Failed to load overview.",
      );
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    loadData();
  }, [loadData]);

  const streamState = useStreamListener((evt) => {
    if (
      evt.type === "monitor_status" ||
      evt.type === "incident_updated"
    ) {
      loadData(true);
    }
  });

  const handleAck = async (inc: Incident) => {
    setAckingId(inc.id);
    try {
      await api.ackIncident(inc.id);
      toast.success("Incident acknowledged", inc.title);
      loadData(true);
    } catch (err) {
      toast.error(
        "Failed to acknowledge",
        err instanceof Error ? err.message : undefined,
      );
    } finally {
      setAckingId(null);
    }
  };

  const activeIncidents = (overview?.recent_incidents ?? []).filter(
    (inc) => inc.status !== "resolved",
  );

  return (
    <div className="space-y-6 animate-fade-in">
      {/* Header */}
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
        <div>
          <div className="flex items-center gap-2.5">
            <h1 className="text-xl font-semibold tracking-tight text-ink">
              Overview
            </h1>
            <LiveStreamBadge state={streamState} />
          </div>
          <p className="mt-0.5 text-[13px] text-secondary">
            Real-time health across all monitored services and probe regions.
          </p>
        </div>
        <div className="flex items-center gap-2">
          <Button
            variant="outline"
            size="sm"
            onClick={() => loadData(true)}
            aria-label="Refresh overview"
          >
            <RefreshCw className="h-3.5 w-3.5" strokeWidth={1.6} />
            Refresh
          </Button>
          <Button
            variant="primary"
            size="sm"
            onClick={() => setDrawerOpen(true)}
          >
            <Plus className="h-3.5 w-3.5" strokeWidth={1.8} />
            New monitor
          </Button>
        </div>
      </div>

      {error && <ErrorState message={error} onRetry={() => loadData()} />}

      {/* KPI Strip */}
      {loading ? (
        <KpiGridSkeleton count={6} />
      ) : (
        <div className="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-6 gap-3">
          <KpiCard
            label="Operational"
            value={`${overview?.up_count ?? 0}/${overview?.total_monitors ?? 0}`}
            detail={
              (overview?.down_count ?? 0) > 0
                ? `${overview?.down_count} down`
                : (overview?.degraded_count ?? 0) > 0
                  ? `${overview?.degraded_count} degraded`
                  : "All healthy"
            }
            accent={
              (overview?.down_count ?? 0) > 0
                ? "down"
                : (overview?.degraded_count ?? 0) > 0
                  ? "degraded"
                  : "up"
            }
          />
          <KpiCard
            label="Active incidents"
            value={String(overview?.active_incidents ?? 0)}
            detail={
              (overview?.active_incidents ?? 0) > 0
                ? "Needs attention"
                : "No open outages"
            }
            accent={(overview?.active_incidents ?? 0) > 0 ? "down" : "neutral"}
          />
          <KpiCard
            label="24h uptime"
            value={formatUptime(overview?.global_uptime_24h, 3)}
            detail="Global rolling"
            accent="neutral"
          />
          <KpiCard
            label="Avg latency"
            value={formatLatency(overview?.avg_latency_ms)}
            detail="Across active probes"
            accent="neutral"
          />
          <KpiCard
            label="Online probes"
            value={String(overview?.online_probes ?? 0)}
            detail="Connected regions"
            accent="neutral"
          />
          <KpiCard
            label="24h checks"
            value={formatCompactNumber(overview?.checks_last_24h)}
            detail="Executed probes"
            accent="neutral"
          />
        </div>
      )}

      {/* Active incident callout strip */}
      {activeIncidents.length > 0 && (
        <div className="space-y-2">
          {activeIncidents.slice(0, 3).map((inc) => {
            const meta = INCIDENT_STATUS_META[inc.status];
            return (
              <div
                key={inc.id}
                className="flex flex-col sm:flex-row sm:items-center justify-between gap-3 rounded-xl border border-[var(--status-down-border)] bg-[var(--status-down-soft)] px-4 py-3"
              >
                <div className="flex items-start gap-3 min-w-0">
                  <AlertTriangle
                    className="h-4 w-4 shrink-0 text-[var(--status-down)] mt-0.5"
                    strokeWidth={1.7}
                  />
                  <div className="min-w-0">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="text-[13px] font-semibold text-ink truncate">
                        {inc.title}
                      </span>
                      <Badge variant={inc.status === "investigating" ? "down" : "degraded"}>
                        {meta.label}
                      </Badge>
                      <span className="font-mono text-[11px] text-secondary tabular-nums">
                        {formatDuration(inc.started_at)}
                      </span>
                    </div>
                    {inc.summary && (
                      <p className="mt-0.5 text-xs text-secondary line-clamp-1">
                        {inc.summary}
                      </p>
                    )}
                  </div>
                </div>
                <div className="flex items-center gap-2 shrink-0">
                  {!inc.acknowledged_at && (
                    <Button
                      variant="outline"
                      size="xs"
                      loading={ackingId === inc.id}
                      onClick={() => handleAck(inc)}
                    >
                      <Check className="h-3 w-3" strokeWidth={1.7} />
                      Acknowledge
                    </Button>
                  )}
                  <Link href={`/incidents?id=${inc.id}`}>
                    <Button variant="secondary" size="xs">
                      Open
                      <ArrowRight className="h-3 w-3" strokeWidth={1.6} />
                    </Button>
                  </Link>
                </div>
              </div>
            );
          })}
        </div>
      )}

      {/* Main content split */}
      <div className="grid grid-cols-1 xl:grid-cols-3 gap-5">
        {/* Monitor health list */}
        <section className="xl:col-span-2 space-y-3">
          <div className="flex items-center justify-between">
            <h2 className="text-sm font-semibold text-ink">Services</h2>
            <Link
              href="/monitors"
              className="inline-flex items-center gap-1 text-xs font-medium text-secondary hover:text-ink transition-colors"
            >
              View all
              <ArrowUpRight className="h-3.5 w-3.5" strokeWidth={1.5} />
            </Link>
          </div>

          {loading ? (
            <TableRowsSkeleton rows={5} />
          ) : monitors.length === 0 ? (
            <EmptyState
              icon={<Activity className="h-5 w-5" strokeWidth={1.5} />}
              title="No monitors configured yet"
              description="Add your first HTTP, TCP, DNS, TLS, or heartbeat check to start tracking uptime and latency."
              action={
                <Button
                  variant="primary"
                  size="sm"
                  onClick={() => setDrawerOpen(true)}
                >
                  <Plus className="h-3.5 w-3.5" strokeWidth={1.8} />
                  Create first monitor
                </Button>
              }
            />
          ) : (
            <div className="rounded-xl border border-border bg-surface divide-y divide-border overflow-hidden">
              {monitors.slice(0, 12).map((m) => (
                <Link
                  key={m.id}
                  href={`/monitors/${m.id}`}
                  className="flex items-center gap-3 px-4 py-3 hover:bg-subtle/60 transition-colors group"
                >
                  <StatusDot status={m.status} size="sm" />
                  <div className="min-w-0 flex-1">
                    <div className="flex items-center gap-2">
                      <span className="truncate text-[13px] font-medium text-ink group-hover:text-ink">
                        {m.name}
                      </span>
                      <span className="hidden sm:inline-flex rounded border border-border bg-canvas px-1.5 py-0 font-mono text-[10px] uppercase text-muted">
                        {MONITOR_TYPE_LABELS[m.type]}
                      </span>
                    </div>
                    <div className="truncate font-mono text-[11px] text-muted mt-0.5">
                      {m.target}
                    </div>
                  </div>
                  <div className="hidden md:flex flex-col items-end font-mono text-[11px] tabular-nums w-20">
                    <span className="text-ink font-medium">
                      {formatLatency(m.last_latency_ms)}
                    </span>
                    <span className="text-muted text-[10px]">
                      {formatRelativeTime(m.last_checked_at)}
                    </span>
                  </div>
                  <div className="font-mono text-xs font-medium tabular-nums text-ink w-16 text-right">
                    {formatUptime(m.uptime_24h ?? m.uptime_30d, 2)}
                  </div>
                </Link>
              ))}
            </div>
          )}
        </section>

        {/* Right rail: Slowest monitors + Recent incidents */}
        <aside className="space-y-5">
          {/* Slowest monitors */}
          <section className="space-y-3">
            <h2 className="text-sm font-semibold text-ink">Slowest monitors</h2>
            <div className="rounded-xl border border-border bg-surface divide-y divide-border overflow-hidden">
              {(overview?.slowest_monitors ?? []).length === 0 ? (
                <div className="px-4 py-8 text-center text-xs text-muted">
                  No latency samples yet.
                </div>
              ) : (
                (overview?.slowest_monitors ?? []).slice(0, 5).map((m) => (
                  <Link
                    key={m.id}
                    href={`/monitors/${m.id}`}
                    className="flex items-center justify-between gap-3 px-3.5 py-2.5 hover:bg-subtle/60 transition-colors"
                  >
                    <div className="flex items-center gap-2 min-w-0">
                      <StatusDot status={m.status} size="xs" pulse={false} />
                      <span className="truncate text-[13px] text-ink">
                        {m.name}
                      </span>
                    </div>
                    <span className="font-mono text-xs tabular-nums text-secondary shrink-0">
                      {formatLatency(m.last_latency_ms)}
                    </span>
                  </Link>
                ))
              )}
            </div>
          </section>

          {/* Recent incidents */}
          <section className="space-y-3">
            <div className="flex items-center justify-between">
              <h2 className="text-sm font-semibold text-ink">
                Recent incidents
              </h2>
              <Link
                href="/incidents"
                className="text-xs font-medium text-secondary hover:text-ink transition-colors"
              >
                History
              </Link>
            </div>
            <div className="rounded-xl border border-border bg-surface divide-y divide-border overflow-hidden">
              {(overview?.recent_incidents ?? []).length === 0 ? (
                <div className="flex flex-col items-center gap-1.5 px-4 py-8 text-center">
                  <Clock className="h-4 w-4 text-muted" strokeWidth={1.5} />
                  <p className="text-xs text-muted">
                    No recent incidents recorded.
                  </p>
                </div>
              ) : (
                (overview?.recent_incidents ?? []).slice(0, 5).map((inc) => (
                  <Link
                    key={inc.id}
                    href={`/incidents?id=${inc.id}`}
                    className="block px-3.5 py-2.5 hover:bg-subtle/60 transition-colors"
                  >
                    <div className="flex items-center justify-between gap-2">
                      <span className="truncate text-[13px] font-medium text-ink">
                        {inc.title}
                      </span>
                      <StatusPill
                        status={inc.status === "resolved" ? "up" : inc.status === "monitoring" ? "maintenance" : "down"}
                        label={INCIDENT_STATUS_META[inc.status].label}
                        pulse={false}
                      />
                    </div>
                    <div className="mt-1 flex items-center justify-between text-[11px] text-muted">
                      <span>{inc.monitor_name || "Manual"}</span>
                      <span className="font-mono tabular-nums">
                        {formatRelativeTime(inc.started_at)}
                      </span>
                    </div>
                  </Link>
                ))
              )}
            </div>
          </section>
        </aside>
      </div>

      <MonitorDrawer
        open={drawerOpen}
        onClose={() => setDrawerOpen(false)}
        onSaved={() => loadData(true)}
      />
    </div>
  );
}

function KpiCard({
  label,
  value,
  detail,
  accent,
}: {
  label: string;
  value: string;
  detail: string;
  accent: "up" | "degraded" | "down" | "neutral";
}) {
  return (
    <div className="rounded-xl border border-border bg-surface p-3.5 transition-colors hover:border-border-strong">
      <div className="text-[11px] font-medium text-muted">{label}</div>
      <div
        className={cn(
          "mt-1.5 font-mono text-[22px] font-semibold tracking-tight tabular-nums leading-7",
          accent === "up" && "text-[var(--status-up)]",
          accent === "degraded" && "text-[var(--status-degraded)]",
          accent === "down" && "text-[var(--status-down)]",
          accent === "neutral" && "text-ink",
        )}
      >
        {value}
      </div>
      <div className="mt-1 text-[11px] text-secondary truncate">{detail}</div>
    </div>
  );
}

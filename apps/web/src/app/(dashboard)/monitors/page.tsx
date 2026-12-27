"use client";

import { Suspense, useCallback, useEffect, useMemo, useState } from "react";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import {
  Activity,
  Play,
  Plus,
  Search,
  Trash2,
} from "lucide-react";
import { api } from "@/lib/api";
import {
  cn,
  formatInterval,
  formatLatency,
  formatRelativeTime,
  formatUptime,
} from "@/lib/utils";
import { MONITOR_TYPE_LABELS } from "@/lib/status";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { StatusDot, StatusPill } from "@/components/ui/status-dot";
import { Switch } from "@/components/ui/switch";
import { TableRowsSkeleton } from "@/components/ui/skeleton";
import { EmptyState } from "@/components/ui/empty-state";
import { ErrorState } from "@/components/ui/error-state";
import { MonitorDrawer } from "@/components/monitors/monitor-drawer";
import { useToast } from "@/components/ui/toast";
import { useStreamListener } from "@/components/events-context";
import type { Monitor, MonitorStatus } from "@/lib/types";

const STATUS_FILTERS: Array<{ value: "all" | MonitorStatus; label: string }> = [
  { value: "all", label: "All" },
  { value: "up", label: "Up" },
  { value: "degraded", label: "Degraded" },
  { value: "down", label: "Down" },
  { value: "maintenance", label: "Maintenance" },
  { value: "paused", label: "Paused" },
];

function MonitorsPageContent() {
  const searchParams = useSearchParams();
  const toast = useToast();

  const [monitors, setMonitors] = useState<Monitor[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [statusFilter, setStatusFilter] = useState<"all" | MonitorStatus>("all");
  const [query, setQuery] = useState("");
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [checkingId, setCheckingId] = useState<string | null>(null);
  const [deletingId, setDeletingId] = useState<string | null>(null);

  useEffect(() => {
    if (searchParams.get("new") === "1") {
      setDrawerOpen(true);
    }
  }, [searchParams]);

  const loadMonitors = useCallback(async (quiet = false) => {
    if (!quiet) setLoading(true);
    try {
      const res = await api.listMonitors();
      setMonitors(res.monitors ?? []);
      setError(null);
    } catch (err) {
      setError(
        err instanceof Error ? err.message : "Failed to load monitors.",
      );
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    loadMonitors();
  }, [loadMonitors]);

  useStreamListener((evt) => {
    if (evt.type === "monitor_status") {
      loadMonitors(true);
    }
  });

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    return monitors.filter((m) => {
      if (statusFilter !== "all" && m.status !== statusFilter) return false;
      if (!q) return true;
      return (
        m.name.toLowerCase().includes(q) ||
        m.target.toLowerCase().includes(q) ||
        m.slug.toLowerCase().includes(q) ||
        (m.tags ?? []).some((t) => t.toLowerCase().includes(q))
      );
    });
  }, [monitors, statusFilter, query]);

  const counts = useMemo(() => {
    const map: Record<string, number> = { all: monitors.length };
    for (const m of monitors) {
      map[m.status] = (map[m.status] ?? 0) + 1;
    }
    return map;
  }, [monitors]);

  const handleTogglePause = async (m: Monitor, active: boolean) => {
    const nextPaused = !active;
    // Optimistic update
    setMonitors((prev) =>
      prev.map((item) =>
        item.id === m.id
          ? { ...item, paused: nextPaused, status: nextPaused ? "paused" : "unknown" }
          : item,
      ),
    );
    try {
      const updated = await api.pauseMonitor(m.id, nextPaused);
      setMonitors((prev) =>
        prev.map((item) => (item.id === m.id ? updated : item)),
      );
      toast.success(nextPaused ? "Monitor paused" : "Monitor resumed", m.name);
    } catch (err) {
      loadMonitors(true);
      toast.error(
        "Action failed",
        err instanceof Error ? err.message : undefined,
      );
    }
  };

  const handleRunCheck = async (m: Monitor) => {
    setCheckingId(m.id);
    try {
      const result = await api.runCheck(m.id);
      toast.success(
        result.ok ? "Check passed" : "Check failed",
        `${m.name} · ${result.status_code || ""} ${formatLatency(result.latency_ms)}`.trim(),
      );
      loadMonitors(true);
    } catch (err) {
      toast.error(
        "Check failed",
        err instanceof Error ? err.message : undefined,
      );
    } finally {
      setCheckingId(null);
    }
  };

  const handleDelete = async (m: Monitor) => {
    if (!window.confirm(`Delete monitor "${m.name}"? This cannot be undone.`)) {
      return;
    }
    setDeletingId(m.id);
    try {
      await api.deleteMonitor(m.id);
      setMonitors((prev) => prev.filter((item) => item.id !== m.id));
      toast.success("Monitor deleted", m.name);
    } catch (err) {
      toast.error(
        "Delete failed",
        err instanceof Error ? err.message : undefined,
      );
    } finally {
      setDeletingId(null);
    }
  };

  return (
    <div className="space-y-5 animate-fade-in">
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
        <div>
          <h1 className="text-xl font-semibold tracking-tight text-ink">
            Monitors
          </h1>
          <p className="mt-0.5 text-[13px] text-secondary">
            Manage HTTP, TCP, DNS, TLS, and heartbeat checks across regions.
          </p>
        </div>
        <Button
          variant="primary"
          size="sm"
          onClick={() => setDrawerOpen(true)}
        >
          <Plus className="h-3.5 w-3.5" strokeWidth={1.8} />
          New monitor
        </Button>
      </div>

      {/* Filter bar */}
      <div className="flex flex-col lg:flex-row lg:items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-1.5">
          {STATUS_FILTERS.map((f) => {
            const active = statusFilter === f.value;
            const count = counts[f.value] ?? 0;
            return (
              <button
                key={f.value}
                type="button"
                onClick={() => setStatusFilter(f.value)}
                className={cn(
                  "inline-flex items-center gap-1.5 rounded-full border px-3 py-1 text-xs font-medium transition-colors cursor-pointer",
                  active
                    ? "border-ink bg-ink text-canvas"
                    : "border-border bg-surface text-secondary hover:text-ink hover:border-border-strong",
                )}
              >
                {f.label}
                <span
                  className={cn(
                    "font-mono text-[10px] tabular-nums",
                    active ? "opacity-75" : "text-muted",
                  )}
                >
                  {count}
                </span>
              </button>
            );
          })}
        </div>

        <div className="relative w-full lg:w-72">
          <Search
            className="pointer-events-none absolute left-3 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-muted"
            strokeWidth={1.6}
          />
          <Input
            placeholder="Filter by name, target, tag…"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            className="pl-8 h-8 text-[13px]"
          />
        </div>
      </div>

      {error && <ErrorState message={error} onRetry={() => loadMonitors()} />}

      {loading ? (
        <TableRowsSkeleton rows={7} />
      ) : filtered.length === 0 ? (
        <EmptyState
          icon={<Activity className="h-5 w-5" strokeWidth={1.5} />}
          title={
            monitors.length === 0
              ? "No monitors yet"
              : "No monitors match your filters"
          }
          description={
            monitors.length === 0
              ? "Create your first uptime check to monitor availability, latency, and SSL expiration."
              : "Try clearing your search query or switching the status filter."
          }
          action={
            monitors.length === 0 ? (
              <Button
                variant="primary"
                size="sm"
                onClick={() => setDrawerOpen(true)}
              >
                <Plus className="h-3.5 w-3.5" strokeWidth={1.8} />
                New monitor
              </Button>
            ) : (
              <Button
                variant="outline"
                size="sm"
                onClick={() => {
                  setQuery("");
                  setStatusFilter("all");
                }}
              >
                Reset filters
              </Button>
            )
          }
        />
      ) : (
        <div className="rounded-xl border border-border bg-surface overflow-x-auto">
          <table className="w-full min-w-[760px] text-left border-collapse">
            <thead>
              <tr className="border-b border-border bg-canvas/50 text-[11px] font-medium text-muted uppercase tracking-wider">
                <th className="py-2.5 pl-4 pr-3">Monitor</th>
                <th className="py-2.5 px-3">Status</th>
                <th className="py-2.5 px-3">Regions</th>
                <th className="py-2.5 px-3 text-right">Uptime 24h</th>
                <th className="py-2.5 px-3 text-right">Latency</th>
                <th className="py-2.5 px-3 text-right">Interval</th>
                <th className="py-2.5 pl-3 pr-4 text-right">Actions</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-border text-[13px]">
              {filtered.map((m) => (
                <tr
                  key={m.id}
                  className="group hover:bg-subtle/50 transition-colors"
                >
                  <td className="py-3 pl-4 pr-3">
                    <Link
                      href={`/monitors/${m.id}`}
                      className="flex items-start gap-2.5 min-w-0"
                    >
                      <StatusDot status={m.status} size="sm" className="mt-1.5" />
                      <div className="min-w-0">
                        <div className="flex items-center gap-2">
                          <span className="font-medium text-ink truncate group-hover:underline decoration-border-strong underline-offset-2">
                            {m.name}
                          </span>
                          <span className="rounded border border-border bg-canvas px-1.5 py-0 font-mono text-[10px] uppercase text-muted">
                            {MONITOR_TYPE_LABELS[m.type]}
                          </span>
                        </div>
                        <div className="font-mono text-[11px] text-muted truncate max-w-[300px] mt-0.5">
                          {m.target}
                        </div>
                      </div>
                    </Link>
                  </td>
                  <td className="py-3 px-3">
                    <StatusPill status={m.status} />
                  </td>
                  <td className="py-3 px-3">
                    <div className="flex items-center gap-1 flex-wrap max-w-[160px]">
                      {(m.regions ?? []).slice(0, 2).map((r) => (
                        <span
                          key={r}
                          className="rounded bg-subtle px-1.5 py-0.5 font-mono text-[10px] text-secondary"
                        >
                          {r}
                        </span>
                      ))}
                      {(m.regions?.length ?? 0) > 2 && (
                        <span className="font-mono text-[10px] text-muted">
                          +{(m.regions?.length ?? 0) - 2}
                        </span>
                      )}
                    </div>
                  </td>
                  <td className="py-3 px-3 text-right font-mono text-xs tabular-nums text-ink">
                    {formatUptime(m.uptime_24h ?? m.uptime_30d, 2)}
                  </td>
                  <td className="py-3 px-3 text-right">
                    <div className="font-mono text-xs tabular-nums text-ink">
                      {formatLatency(m.last_latency_ms)}
                    </div>
                    <div className="text-[10px] text-muted font-mono">
                      {formatRelativeTime(m.last_checked_at)}
                    </div>
                  </td>
                  <td className="py-3 px-3 text-right font-mono text-xs tabular-nums text-secondary">
                    {formatInterval(m.interval_seconds)}
                  </td>
                  <td className="py-3 pl-3 pr-4">
                    <div className="flex items-center justify-end gap-2">
                      <Switch
                        size="sm"
                        checked={!m.paused}
                        onCheckedChange={(checked) => handleTogglePause(m, checked)}
                        label={m.paused ? "Resume monitor" : "Pause monitor"}
                      />
                      <Button
                        variant="ghost"
                        size="icon"
                        className="h-7 w-7"
                        loading={checkingId === m.id}
                        disabled={m.type === "heartbeat"}
                        title="Run check now"
                        aria-label="Run check now"
                        onClick={() => handleRunCheck(m)}
                      >
                        <Play className="h-3.5 w-3.5" strokeWidth={1.6} />
                      </Button>
                      <Button
                        variant="ghost"
                        size="icon"
                        className="h-7 w-7 hover:text-[var(--status-down)]"
                        loading={deletingId === m.id}
                        title="Delete monitor"
                        aria-label="Delete monitor"
                        onClick={() => handleDelete(m)}
                      >
                        <Trash2 className="h-3.5 w-3.5" strokeWidth={1.5} />
                      </Button>
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}

      <MonitorDrawer
        open={drawerOpen}
        onClose={() => setDrawerOpen(false)}
        onSaved={() => loadMonitors(true)}
      />
    </div>
  );
}

export default function MonitorsPage() {
  return (
    <Suspense fallback={<TableRowsSkeleton rows={7} />}>
      <MonitorsPageContent />
    </Suspense>
  );
}

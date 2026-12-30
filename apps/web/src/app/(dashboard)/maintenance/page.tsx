"use client";

import { Suspense, useCallback, useEffect, useMemo, useState } from "react";
import { useSearchParams } from "next/navigation";
import {
  ArrowRight,
  CalendarClock,
  Clock,
  Plus,
  Repeat,
  Trash2,
} from "lucide-react";
import { api } from "@/lib/api";
import { formatDateTime, formatDuration } from "@/lib/utils";
import { PageHeader } from "@/components/ui/page-header";
import { Surface } from "@/components/ui/surface";
import { UnderlineTabs } from "@/components/ui/tabs";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { StatusDot } from "@/components/ui/status-dot";
import { CardGridSkeleton } from "@/components/ui/skeleton";
import { EmptyState } from "@/components/ui/empty-state";
import { ErrorState } from "@/components/ui/error-state";
import { MaintenanceDrawer } from "@/components/maintenance/maintenance-drawer";
import { useToast } from "@/components/ui/toast";
import { useAuth } from "@/components/providers";
import { canMutate } from "@/lib/roles";
import type { MaintenanceWindow, Monitor } from "@/lib/types";

type MaintenanceFilter = "upcoming" | "past" | "all";

function getWindowPhase(w: MaintenanceWindow): "active" | "upcoming" | "past" {
  if (w.recurrence === "daily" || w.recurrence === "weekly") {
    return w.active ? "active" : "upcoming";
  }
  const now = Date.now();
  const start = new Date(w.starts_at).getTime();
  const end = new Date(w.ends_at).getTime();
  if (w.active || (now >= start && now <= end)) return "active";
  if (now < start) return "upcoming";
  return "past";
}

function MaintenancePageContent() {
  const searchParams = useSearchParams();
  const toast = useToast();
  const { user } = useAuth();
  const writable = canMutate(user?.role);

  const [windows, setWindows] = useState<MaintenanceWindow[]>([]);
  const [monitors, setMonitors] = useState<Monitor[]>([]);
  const [filter, setFilter] = useState<MaintenanceFilter>("upcoming");
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [confirmDelete, setConfirmDelete] = useState<MaintenanceWindow | null>(
    null,
  );
  const [deleting, setDeleting] = useState(false);

  useEffect(() => {
    if (writable && searchParams.get("new") === "1") setDrawerOpen(true);
  }, [searchParams, writable]);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const [wRes, mRes] = await Promise.all([
        api.listMaintenance(),
        api.listMonitors().catch(() => ({ monitors: [] as Monitor[] })),
      ]);
      setWindows(wRes.windows ?? []);
      setMonitors(mRes.monitors ?? []);
      setError(null);
    } catch (err) {
      setError(
        err instanceof Error
          ? err.message
          : "Failed to load maintenance windows.",
      );
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  const monitorById = useMemo(() => {
    const map = new Map<string, Monitor>();
    for (const m of monitors) map.set(m.id, m);
    return map;
  }, [monitors]);

  const counts = useMemo(() => {
    let active = 0;
    let upcoming = 0;
    let past = 0;
    for (const w of windows) {
      const phase = getWindowPhase(w);
      if (phase === "active") active++;
      else if (phase === "upcoming") upcoming++;
      else past++;
    }
    return {
      active,
      activeAndUpcoming: active + upcoming,
      past,
      all: windows.length,
    };
  }, [windows]);

  const filtered = useMemo(() => {
    return windows.filter((w) => {
      const phase = getWindowPhase(w);
      if (filter === "upcoming") return phase !== "past";
      if (filter === "past") return phase === "past";
      return true;
    });
  }, [windows, filter]);

  const handleConfirmDelete = async () => {
    if (!confirmDelete) return;
    setDeleting(true);
    try {
      await api.deleteMaintenance(confirmDelete.id);
      setWindows((prev) => prev.filter((item) => item.id !== confirmDelete.id));
      toast.success("Maintenance window removed", confirmDelete.title);
      setConfirmDelete(null);
    } catch (err) {
      toast.error(
        "Delete failed",
        err instanceof Error ? err.message : undefined,
      );
    } finally {
      setDeleting(false);
    }
  };

  return (
    <div className="space-y-5 animate-fade-in">
      <PageHeader
        title="Maintenance"
        description="Schedule planned downtime to mute alerts and keep customers informed."
        badge={
          counts.active > 0 ? (
            <Badge variant="maintenance" dot>
              {counts.active} in progress
            </Badge>
          ) : undefined
        }
        actions={
          writable ? (
            <Button
              variant="primary"
              size="sm"
              onClick={() => setDrawerOpen(true)}
            >
              <Plus className="h-3.5 w-3.5" strokeWidth={1.8} />
              Schedule maintenance
            </Button>
          ) : undefined
        }
      />

      <UnderlineTabs<MaintenanceFilter>
        ariaLabel="Maintenance window filter"
        value={filter}
        onChange={setFilter}
        items={[
          {
            id: "upcoming",
            label: "Active & Upcoming",
            count: counts.activeAndUpcoming,
            countVariant: "neutral",
          },
          {
            id: "past",
            label: "Past",
            count: counts.past,
            countVariant: "neutral",
          },
          {
            id: "all",
            label: "All",
            count: counts.all,
            countVariant: "neutral",
          },
        ]}
      />

      {error && <ErrorState message={error} onRetry={load} />}

      {loading ? (
        <CardGridSkeleton count={4} columnsClass="grid-cols-1 md:grid-cols-2" />
      ) : filtered.length === 0 ? (
        <EmptyState
          icon={<CalendarClock className="h-5 w-5" strokeWidth={1.5} />}
          title={
            filter === "upcoming"
              ? "No active or upcoming maintenance"
              : filter === "past"
                ? "No past maintenance windows"
                : "No maintenance windows scheduled"
          }
          description={
            filter === "upcoming"
              ? "Schedule a window before deploys or database upgrades to prevent false outage alerts."
              : filter === "past"
                ? "Completed maintenance windows will appear here for reference."
                : "Create a maintenance window before deploys or database upgrades to prevent false outage alerts."
          }
          action={
            filter === "upcoming" && counts.past > 0 ? (
              <Button
                variant="outline"
                size="sm"
                onClick={() => setFilter("past")}
              >
                View past windows
              </Button>
            ) : writable && filter !== "past" ? (
              <Button
                variant="primary"
                size="sm"
                onClick={() => setDrawerOpen(true)}
              >
                <Plus className="h-3.5 w-3.5" strokeWidth={1.8} />
                Schedule maintenance
              </Button>
            ) : undefined
          }
        />
      ) : (
        <div className="space-y-3.5">
          {filtered.map((w) => {
            const phase = getWindowPhase(w);
            const monitorIds = w.monitor_ids ?? [];
            const recurrenceLabel =
              w.recurrence === "daily"
                ? "Repeats daily"
                : w.recurrence === "weekly"
                  ? "Repeats weekly"
                  : null;

            return (
              <Surface
                key={w.id}
                as="article"
                padding="md"
                className="flex flex-col gap-3.5"
              >
                <div className="flex items-start justify-between gap-4">
                  <div className="space-y-1.5 min-w-0 flex-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <h3 className="text-[15px] font-semibold tracking-[-0.015em] text-ink leading-5">
                        {w.title}
                      </h3>
                      <Badge
                        variant={
                          phase === "active"
                            ? "maintenance"
                            : phase === "upcoming"
                              ? "degraded"
                              : "neutral"
                        }
                        dot={phase === "active"}
                      >
                        {phase === "active"
                          ? "In progress"
                          : phase === "upcoming"
                            ? "Upcoming"
                            : "Completed"}
                      </Badge>
                      {recurrenceLabel && (
                        <Badge variant="neutral">
                          <Repeat className="h-3 w-3 text-muted" strokeWidth={1.6} />
                          {recurrenceLabel}
                        </Badge>
                      )}
                    </div>
                    {w.message && (
                      <p className="text-[13px] text-secondary leading-5 max-w-3xl">
                        {w.message}
                      </p>
                    )}
                  </div>

                  {writable && (
                    <Button
                      variant="ghost"
                      size="icon"
                      className="h-8 w-8 shrink-0 text-muted hover:text-[var(--status-down)] hover:bg-[var(--status-down-soft)]"
                      onClick={() => setConfirmDelete(w)}
                      aria-label={`Delete maintenance window ${w.title}`}
                    >
                      <Trash2 className="h-4 w-4" strokeWidth={1.5} />
                    </Button>
                  )}
                </div>

                {/* Exact time window */}
                <div className="flex flex-wrap items-center gap-2">
                  <div className="inline-flex flex-wrap items-center gap-x-2 gap-y-1 rounded-lg border border-border bg-subtle/40 px-3 py-1.5 font-mono text-[11.5px] text-ink tabular-nums">
                    <Clock className="h-3.5 w-3.5 text-muted shrink-0" strokeWidth={1.6} />
                    <span>{formatDateTime(w.starts_at)}</span>
                    <ArrowRight className="h-3 w-3 text-muted shrink-0" strokeWidth={1.6} />
                    <span>{formatDateTime(w.ends_at)}</span>
                    <span className="ml-1 rounded bg-surface border border-border px-1.5 py-0.5 text-[10.5px] text-secondary">
                      {formatDuration(w.starts_at, w.ends_at)}
                    </span>
                  </div>
                </div>

                {/* Affected monitors */}
                <div className="flex flex-wrap items-center gap-1.5 pt-0.5">
                  <span className="text-[11.5px] font-medium text-muted mr-1">
                    Monitors:
                  </span>
                  {monitorIds.length === 0 ? (
                    <span className="text-[11.5px] text-muted">
                      None selected
                    </span>
                  ) : (
                    monitorIds.map((id) => {
                      const m = monitorById.get(id);
                      return (
                        <span
                          key={id}
                          className="inline-flex items-center gap-1.5 rounded-md border border-border bg-surface px-2 py-0.5 text-[11.5px] font-medium text-ink"
                        >
                          {m && (
                            <StatusDot
                              status={m.status}
                              size="xs"
                              pulse={false}
                            />
                          )}
                          <span>{m ? m.name : `${id.slice(0, 8)}`}</span>
                        </span>
                      );
                    })
                  )}
                </div>
              </Surface>
            );
          })}
        </div>
      )}

      <ConfirmDialog
        open={Boolean(confirmDelete)}
        onClose={() => setConfirmDelete(null)}
        onConfirm={handleConfirmDelete}
        title="Delete maintenance window"
        description={
          confirmDelete
            ? `Remove "${confirmDelete.title}"? Alerts will resume normal evaluation for its affected monitors.`
            : undefined
        }
        confirmLabel="Delete window"
        variant="danger"
        loading={deleting}
      />

      <MaintenanceDrawer
        open={drawerOpen}
        onClose={() => setDrawerOpen(false)}
        onCreated={(w) => {
          setWindows((prev) => [w, ...prev]);
          if (filter === "past") setFilter("upcoming");
        }}
      />
    </div>
  );
}

export default function MaintenancePage() {
  return (
    <Suspense
      fallback={
        <CardGridSkeleton count={4} columnsClass="grid-cols-1 md:grid-cols-2" />
      }
    >
      <MaintenancePageContent />
    </Suspense>
  );
}

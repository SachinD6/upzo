"use client";

import { Suspense, useCallback, useEffect, useState } from "react";
import { useSearchParams } from "next/navigation";
import { CalendarClock, Plus, Trash2 } from "lucide-react";
import { api } from "@/lib/api";
import { formatDateTime, formatDuration } from "@/lib/utils";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { TableRowsSkeleton } from "@/components/ui/skeleton";
import { EmptyState } from "@/components/ui/empty-state";
import { ErrorState } from "@/components/ui/error-state";
import { MaintenanceDrawer } from "@/components/maintenance/maintenance-drawer";
import { useToast } from "@/components/ui/toast";
import type { MaintenanceWindow } from "@/lib/types";

function getWindowPhase(w: MaintenanceWindow): "active" | "upcoming" | "past" {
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

  const [windows, setWindows] = useState<MaintenanceWindow[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [deletingId, setDeletingId] = useState<string | null>(null);

  useEffect(() => {
    if (searchParams.get("new") === "1") setDrawerOpen(true);
  }, [searchParams]);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = await api.listMaintenance();
      setWindows(res.windows ?? []);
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

  const handleDelete = async (w: MaintenanceWindow) => {
    if (!window.confirm(`Delete maintenance window "${w.title}"?`)) return;
    setDeletingId(w.id);
    try {
      await api.deleteMaintenance(w.id);
      setWindows((prev) => prev.filter((item) => item.id !== w.id));
      toast.success("Maintenance window removed", w.title);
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
            Maintenance
          </h1>
          <p className="mt-0.5 text-[13px] text-secondary">
            Schedule planned downtime to mute alerts and keep customers informed.
          </p>
        </div>
        <Button
          variant="primary"
          size="sm"
          onClick={() => setDrawerOpen(true)}
        >
          <Plus className="h-3.5 w-3.5" strokeWidth={1.8} />
          Schedule maintenance
        </Button>
      </div>

      {error && <ErrorState message={error} onRetry={load} />}

      {loading ? (
        <TableRowsSkeleton rows={4} />
      ) : windows.length === 0 ? (
        <EmptyState
          icon={<CalendarClock className="h-5 w-5" strokeWidth={1.5} />}
          title="No maintenance windows scheduled"
          description="Create a maintenance window before deploys or database upgrades to prevent false outage alerts."
          action={
            <Button
              variant="primary"
              size="sm"
              onClick={() => setDrawerOpen(true)}
            >
              <Plus className="h-3.5 w-3.5" strokeWidth={1.8} />
              Schedule maintenance
            </Button>
          }
        />
      ) : (
        <div className="rounded-xl border border-border bg-surface divide-y divide-border overflow-hidden">
          {windows.map((w) => {
            const phase = getWindowPhase(w);
            return (
              <div
                key={w.id}
                className="flex flex-col sm:flex-row sm:items-center justify-between gap-4 px-5 py-4"
              >
                <div className="space-y-1 min-w-0">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="text-sm font-semibold text-ink">
                      {w.title}
                    </span>
                    <Badge
                      variant={
                        phase === "active"
                          ? "maintenance"
                          : phase === "upcoming"
                            ? "degraded"
                            : "neutral"
                      }
                    >
                      {phase === "active"
                        ? "In progress"
                        : phase === "upcoming"
                          ? "Scheduled"
                          : "Completed"}
                    </Badge>
                    <span className="font-mono text-[11px] text-muted">
                      {w.monitor_ids?.length ?? 0} monitor
                      {w.monitor_ids?.length === 1 ? "" : "s"}
                    </span>
                  </div>
                  {w.message && (
                    <p className="text-[13px] text-secondary leading-5 max-w-2xl">
                      {w.message}
                    </p>
                  )}
                  <div className="flex flex-wrap items-center gap-x-3 gap-y-1 font-mono text-[11px] text-muted tabular-nums">
                    <span>{formatDateTime(w.starts_at)}</span>
                    <span>→</span>
                    <span>{formatDateTime(w.ends_at)}</span>
                    <span>({formatDuration(w.starts_at, w.ends_at)})</span>
                  </div>
                </div>
                <Button
                  variant="ghost"
                  size="icon"
                  loading={deletingId === w.id}
                  className="shrink-0 hover:text-[var(--status-down)]"
                  onClick={() => handleDelete(w)}
                  aria-label="Delete maintenance window"
                >
                  <Trash2 className="h-4 w-4" strokeWidth={1.5} />
                </Button>
              </div>
            );
          })}
        </div>
      )}

      <MaintenanceDrawer
        open={drawerOpen}
        onClose={() => setDrawerOpen(false)}
        onCreated={(w) => setWindows((prev) => [w, ...prev])}
      />
    </div>
  );
}

export default function MaintenancePage() {
  return (
    <Suspense fallback={<TableRowsSkeleton rows={4} />}>
      <MaintenancePageContent />
    </Suspense>
  );
}

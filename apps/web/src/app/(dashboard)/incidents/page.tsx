"use client";

import { Suspense, useCallback, useEffect, useMemo, useState } from "react";
import { useSearchParams } from "next/navigation";
import {
  AlertTriangle,
  Check,
  Clock,
  Plus,
  Send,
} from "lucide-react";
import { api } from "@/lib/api";
import {
  cn,
  formatDateTime,
  formatDuration,
  formatRelativeTime,
} from "@/lib/utils";
import { INCIDENT_SEVERITY_META, INCIDENT_STATUS_META } from "@/lib/status";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { Select, Textarea } from "@/components/ui/input";
import { TableRowsSkeleton } from "@/components/ui/skeleton";
import { EmptyState } from "@/components/ui/empty-state";
import { ErrorState } from "@/components/ui/error-state";
import { IncidentDrawer } from "@/components/incidents/incident-drawer";
import { useToast } from "@/components/ui/toast";
import { useStreamListener } from "@/components/events-context";
import type { Incident, IncidentStatus } from "@/lib/types";

function IncidentsPageContent() {
  const searchParams = useSearchParams();
  const toast = useToast();

  const [incidents, setIncidents] = useState<Incident[]>([]);
  const [selectedId, setSelectedId] = useState<string | null>(
    searchParams.get("id"),
  );
  const [selected, setSelected] = useState<Incident | null>(null);
  const [filter, setFilter] = useState<"active" | "resolved" | "all">("active");
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [drawerOpen, setDrawerOpen] = useState(false);

  const [updateStatus, setUpdateStatus] =
    useState<IncidentStatus>("identified");
  const [updateMessage, setUpdateMessage] = useState("");
  const [posting, setPosting] = useState(false);
  const [acking, setAcking] = useState(false);

  useEffect(() => {
    if (searchParams.get("new") === "1") {
      setDrawerOpen(true);
    }
    const qId = searchParams.get("id");
    if (qId) {
      setSelectedId(qId);
      setFilter("all");
    }
  }, [searchParams]);

  const loadList = useCallback(async (quiet = false) => {
    if (!quiet) setLoading(true);
    try {
      const res = await api.listIncidents();
      const list = res.incidents ?? [];
      setIncidents(list);
      setError(null);
      setSelectedId((prev) => prev ?? list[0]?.id ?? null);
    } catch (err) {
      setError(
        err instanceof Error ? err.message : "Failed to load incidents.",
      );
    } finally {
      setLoading(false);
    }
  }, []);

  const loadDetail = useCallback(async (id: string) => {
    try {
      const inc = await api.getIncident(id);
      setSelected(inc);
      if (inc.status === "investigating") setUpdateStatus("identified");
      else if (inc.status === "identified") setUpdateStatus("monitoring");
      else setUpdateStatus("resolved");
    } catch {
      setSelected(null);
    }
  }, []);

  useEffect(() => {
    loadList();
  }, [loadList]);

  useEffect(() => {
    if (selectedId) loadDetail(selectedId);
    else setSelected(null);
  }, [selectedId, loadDetail]);

  useStreamListener((evt) => {
    if (evt.type === "incident_updated") {
      loadList(true);
      if (selectedId) loadDetail(selectedId);
    }
  });

  const filtered = useMemo(() => {
    return incidents.filter((inc) => {
      if (filter === "active") return inc.status !== "resolved";
      if (filter === "resolved") return inc.status === "resolved";
      return true;
    });
  }, [incidents, filter]);

  const handleAck = async () => {
    if (!selected) return;
    setAcking(true);
    try {
      const updated = await api.ackIncident(selected.id);
      setSelected(updated);
      setIncidents((prev) =>
        prev.map((i) => (i.id === updated.id ? updated : i)),
      );
      toast.success("Incident acknowledged");
    } catch (err) {
      toast.error(
        "Failed to acknowledge",
        err instanceof Error ? err.message : undefined,
      );
    } finally {
      setAcking(false);
    }
  };

  const handlePostUpdate = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!selected || !updateMessage.trim()) return;
    setPosting(true);
    try {
      const updated = await api.addIncidentUpdate(selected.id, {
        status: updateStatus,
        message: updateMessage.trim(),
      });
      setSelected(updated);
      setIncidents((prev) =>
        prev.map((i) => (i.id === updated.id ? updated : i)),
      );
      setUpdateMessage("");
      toast.success("Update posted", INCIDENT_STATUS_META[updateStatus].label);
    } catch (err) {
      toast.error(
        "Failed to post update",
        err instanceof Error ? err.message : undefined,
      );
    } finally {
      setPosting(false);
    }
  };

  return (
    <div className="space-y-5 animate-fade-in">
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
        <div>
          <h1 className="text-xl font-semibold tracking-tight text-ink">
            Incidents
          </h1>
          <p className="mt-0.5 text-[13px] text-secondary">
            Investigate outages, review captured evidence, and publish timeline updates.
          </p>
        </div>
        <Button
          variant="primary"
          size="sm"
          onClick={() => setDrawerOpen(true)}
        >
          <Plus className="h-3.5 w-3.5" strokeWidth={1.8} />
          Declare incident
        </Button>
      </div>

      {/* Filter pills */}
      <div className="flex items-center gap-1.5">
        {(["active", "resolved", "all"] as const).map((tab) => {
          const count = incidents.filter((i) =>
            tab === "active"
              ? i.status !== "resolved"
              : tab === "resolved"
                ? i.status === "resolved"
                : true,
          ).length;
          return (
            <button
              key={tab}
              type="button"
              onClick={() => setFilter(tab)}
              className={cn(
                "inline-flex items-center gap-1.5 rounded-full border px-3 py-1 text-xs font-medium capitalize transition-colors cursor-pointer",
                filter === tab
                  ? "border-ink bg-ink text-canvas"
                  : "border-border bg-surface text-secondary hover:text-ink hover:border-border-strong",
              )}
            >
              {tab}
              <span
                className={cn(
                  "font-mono text-[10px] tabular-nums",
                  filter === tab ? "opacity-75" : "text-muted",
                )}
              >
                {count}
              </span>
            </button>
          );
        })}
      </div>

      {error && <ErrorState message={error} onRetry={() => loadList()} />}

      {loading ? (
        <TableRowsSkeleton rows={5} />
      ) : filtered.length === 0 ? (
        <EmptyState
          icon={<AlertTriangle className="h-5 w-5" strokeWidth={1.5} />}
          title={
            filter === "active" ? "No active incidents" : "No incidents found"
          }
          description={
            filter === "active"
              ? "All monitored services are currently healthy with no open outages."
              : "Switch tabs or declare a manual incident to communicate service impact."
          }
          action={
            filter === "active" && (
              <Button
                variant="outline"
                size="sm"
                onClick={() => setFilter("all")}
              >
                View all history
              </Button>
            )
          }
        />
      ) : (
        <div className="grid grid-cols-1 lg:grid-cols-12 gap-5 items-start">
          {/* List */}
          <div className="lg:col-span-5 rounded-xl border border-border bg-surface divide-y divide-border overflow-hidden">
            {filtered.map((inc) => {
              const active = selectedId === inc.id;
              const statusMeta = INCIDENT_STATUS_META[inc.status];
              return (
                <button
                  key={inc.id}
                  type="button"
                  onClick={() => setSelectedId(inc.id)}
                  className={cn(
                    "w-full text-left px-4 py-3.5 transition-colors cursor-pointer",
                    active ? "bg-subtle" : "hover:bg-subtle/50",
                  )}
                >
                  <div className="flex items-start justify-between gap-2">
                    <span className="text-[13px] font-medium text-ink leading-5">
                      {inc.title}
                    </span>
                    <Badge
                      variant={
                        inc.status === "resolved"
                          ? "up"
                          : inc.status === "monitoring"
                            ? "maintenance"
                            : inc.status === "identified"
                              ? "degraded"
                              : "down"
                      }
                    >
                      {statusMeta.label}
                    </Badge>
                  </div>
                  <div className="mt-1.5 flex flex-wrap items-center gap-x-2.5 gap-y-1 text-[11px] text-muted">
                    <span>{inc.monitor_name || "Manual"}</span>
                    <span>·</span>
                    <span className="font-mono tabular-nums">
                      {formatRelativeTime(inc.started_at)}
                    </span>
                    <span>·</span>
                    <span className="font-mono tabular-nums">
                      {formatDuration(inc.started_at, inc.resolved_at)}
                    </span>
                  </div>
                </button>
              );
            })}
          </div>

          {/* Detail timeline */}
          <div className="lg:col-span-7 rounded-xl border border-border bg-surface overflow-hidden">
            {!selected ? (
              <div className="px-6 py-16 text-center text-xs text-muted">
                Select an incident to inspect its timeline and evidence.
              </div>
            ) : (
              <div>
                <div className="border-b border-border px-5 py-4 space-y-3">
                  <div className="flex flex-wrap items-start justify-between gap-3">
                    <div className="space-y-1 min-w-0">
                      <div className="flex flex-wrap items-center gap-2">
                        <h2 className="text-[15px] font-semibold text-ink">
                          {selected.title}
                        </h2>
                        <Badge
                          variant={
                            selected.severity === "minor"
                              ? "degraded"
                              : "down"
                          }
                        >
                          {INCIDENT_SEVERITY_META[selected.severity].label}
                        </Badge>
                      </div>
                      {selected.summary && (
                        <p className="text-[13px] text-secondary leading-5">
                          {selected.summary}
                        </p>
                      )}
                    </div>
                    {selected.status !== "resolved" &&
                      !selected.acknowledged_at && (
                        <Button
                          variant="outline"
                          size="xs"
                          loading={acking}
                          onClick={handleAck}
                        >
                          <Check className="h-3 w-3" strokeWidth={1.7} />
                          Acknowledge
                        </Button>
                      )}
                  </div>

                  <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-[11px] text-muted">
                    <span className="inline-flex items-center gap-1">
                      <Clock className="h-3 w-3" strokeWidth={1.6} />
                      Started{" "}
                      <span className="font-mono text-ink">
                        {formatDateTime(selected.started_at)}
                      </span>
                    </span>
                    <span>
                      Duration{" "}
                      <span className="font-mono text-ink">
                        {formatDuration(
                          selected.started_at,
                          selected.resolved_at,
                        )}
                      </span>
                    </span>
                    {selected.acknowledged_at && (
                      <span>
                        Ack by{" "}
                        <span className="text-ink font-medium">
                          {selected.acknowledged_by || "operator"}
                        </span>
                      </span>
                    )}
                    <span>{selected.public ? "Public" : "Internal"}</span>
                  </div>
                </div>

                {/* Post update form */}
                <form
                  onSubmit={handlePostUpdate}
                  className="border-b border-border bg-canvas/50 px-5 py-4 space-y-3"
                >
                  <div className="flex items-center justify-between gap-2">
                    <span className="text-xs font-semibold text-ink">
                      Post timeline update
                    </span>
                    <Select
                      value={updateStatus}
                      onChange={(e) =>
                        setUpdateStatus(e.target.value as IncidentStatus)
                      }
                      className="h-7 w-36 text-xs py-0"
                    >
                      <option value="investigating">Investigating</option>
                      <option value="identified">Identified</option>
                      <option value="monitoring">Monitoring</option>
                      <option value="resolved">Resolved</option>
                    </Select>
                  </div>
                  <Textarea
                    rows={2}
                    placeholder="Share root cause findings, mitigation steps, or recovery status…"
                    value={updateMessage}
                    onChange={(e) => setUpdateMessage(e.target.value)}
                    className="min-h-[68px] text-[13px]"
                  />
                  <div className="flex justify-end">
                    <Button
                      type="submit"
                      variant="primary"
                      size="xs"
                      loading={posting}
                      disabled={!updateMessage.trim()}
                    >
                      <Send className="h-3 w-3" strokeWidth={1.6} />
                      Post update
                    </Button>
                  </div>
                </form>

                {/* Updates timeline */}
                <div className="px-5 py-4 space-y-4">
                  <div className="text-xs font-semibold text-ink">Timeline</div>
                  {(selected.updates ?? []).length === 0 ? (
                    <p className="text-xs text-muted">
                      No timeline updates posted yet.
                    </p>
                  ) : (
                    <ol className="relative space-y-4 border-l border-border pl-4 ml-1.5">
                      {(selected.updates ?? []).map((u) => {
                        const meta = INCIDENT_STATUS_META[u.status];
                        return (
                          <li key={u.id} className="relative">
                            <span
                              className={cn(
                                "absolute -left-[21px] top-1.5 h-2.5 w-2.5 rounded-full ring-4 ring-surface",
                                meta.dotColor,
                              )}
                            />
                            <div className="flex flex-wrap items-center justify-between gap-2">
                              <span
                                className={cn(
                                  "text-xs font-semibold",
                                  meta.textColor,
                                )}
                              >
                                {meta.label}
                              </span>
                              <span className="font-mono text-[11px] text-muted tabular-nums">
                                {formatDateTime(u.created_at)}
                              </span>
                            </div>
                            <p className="mt-1 text-[13px] text-ink leading-5">
                              {u.message}
                            </p>
                            {u.author && (
                              <div className="mt-0.5 text-[11px] text-muted">
                                by {u.author}
                              </div>
                            )}
                          </li>
                        );
                      })}
                    </ol>
                  )}

                  {/* Failure evidence JSON */}
                  {selected.evidence &&
                    Object.keys(selected.evidence).length > 0 && (
                      <div className="pt-3 border-t border-border space-y-2">
                        <div className="text-xs font-semibold text-ink">
                          Captured failure evidence
                        </div>
                        <pre className="overflow-x-auto rounded-lg border border-border bg-canvas p-3 font-mono text-[11px] text-secondary leading-5">
                          {JSON.stringify(selected.evidence, null, 2)}
                        </pre>
                      </div>
                    )}
                </div>
              </div>
            )}
          </div>
        </div>
      )}

      <IncidentDrawer
        open={drawerOpen}
        onClose={() => setDrawerOpen(false)}
        onCreated={(inc) => {
          setIncidents((prev) => [inc, ...prev]);
          setSelectedId(inc.id);
          setSelected(inc);
        }}
      />
    </div>
  );
}

export default function IncidentsPage() {
  return (
    <Suspense fallback={<TableRowsSkeleton rows={5} />}>
      <IncidentsPageContent />
    </Suspense>
  );
}

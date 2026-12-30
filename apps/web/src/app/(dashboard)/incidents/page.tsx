"use client";

import { Suspense, useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useSearchParams } from "next/navigation";
import {
  AlertTriangle,
  Check,
  ChevronDown,
  ChevronRight,
  Clock,
  Globe,
  Lock,
  Plus,
  Send,
  Terminal,
} from "lucide-react";
import { api } from "@/lib/api";
import {
  cn,
  formatDateTime,
  formatDuration,
  formatRelativeTime,
} from "@/lib/utils";
import { INCIDENT_SEVERITY_META, INCIDENT_STATUS_META } from "@/lib/status";
import { PageHeader } from "@/components/ui/page-header";
import { Surface, SurfaceHeader, SurfaceSection } from "@/components/ui/surface";
import { SegmentedControl, UnderlineTabs } from "@/components/ui/tabs";
import { Button } from "@/components/ui/button";
import { Badge, type BadgeVariant } from "@/components/ui/badge";
import { CopyButton } from "@/components/ui/copy-button";
import { Textarea } from "@/components/ui/input";
import { Skeleton, TableRowsSkeleton } from "@/components/ui/skeleton";
import { EmptyState } from "@/components/ui/empty-state";
import { ErrorState } from "@/components/ui/error-state";
import { IncidentDrawer } from "@/components/incidents/incident-drawer";
import { useToast } from "@/components/ui/toast";
import { useStreamListener } from "@/components/events-context";
import { useAuth } from "@/components/providers";
import { canMutate } from "@/lib/roles";
import type { Incident, IncidentSeverity, IncidentStatus } from "@/lib/types";

type IncidentFilter = "active" | "resolved" | "all";

function statusBadgeVariant(status: IncidentStatus): BadgeVariant {
  if (status === "resolved") return "up";
  if (status === "monitoring") return "maintenance";
  if (status === "identified") return "degraded";
  return "down";
}

function severityBadgeVariant(severity: IncidentSeverity): BadgeVariant {
  if (severity === "minor") return "degraded";
  return "down";
}

const UPDATE_STATUS_OPTIONS: Array<{ id: IncidentStatus; label: string }> = [
  { id: "investigating", label: "Investigating" },
  { id: "identified", label: "Identified" },
  { id: "monitoring", label: "Monitoring" },
  { id: "resolved", label: "Resolved" },
];

function IncidentsSplitSkeleton() {
  return (
    <div className="grid grid-cols-1 lg:grid-cols-12 gap-5 items-start">
      <div className="lg:col-span-5">
        <TableRowsSkeleton rows={5} />
      </div>
      <div className="lg:col-span-7 rounded-2xl border border-border bg-surface p-5 shadow-[var(--shadow-xs)] space-y-5">
        <div className="space-y-2.5">
          <div className="flex items-center justify-between gap-3">
            <Skeleton className="h-5 w-56" />
            <Skeleton className="h-5 w-20 rounded-full" />
          </div>
          <Skeleton className="h-3.5 w-3/4" />
          <div className="flex gap-3 pt-1">
            <Skeleton className="h-3 w-32" />
            <Skeleton className="h-3 w-20" />
            <Skeleton className="h-3 w-16" />
          </div>
        </div>
        <div className="border-t border-border pt-5 space-y-4">
          <Skeleton className="h-4 w-24" />
          <Skeleton className="h-14 w-full rounded-xl" />
          <Skeleton className="h-14 w-full rounded-xl" />
        </div>
      </div>
    </div>
  );
}

function IncidentsPageContent() {
  const searchParams = useSearchParams();
  const toast = useToast();
  const { user } = useAuth();
  const writable = canMutate(user?.role);

  const [incidents, setIncidents] = useState<Incident[]>([]);
  const [selectedId, setSelectedId] = useState<string | null>(
    searchParams.get("id"),
  );
  const [selected, setSelected] = useState<Incident | null>(null);
  const [filter, setFilter] = useState<IncidentFilter>("active");
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [drawerOpen, setDrawerOpen] = useState(false);

  const [updateStatus, setUpdateStatus] =
    useState<IncidentStatus>("identified");
  const [updateMessage, setUpdateMessage] = useState("");
  const [posting, setPosting] = useState(false);
  const [acking, setAcking] = useState(false);
  const [evidenceOpen, setEvidenceOpen] = useState(true);

  useEffect(() => {
    if (writable && searchParams.get("new") === "1") {
      setDrawerOpen(true);
    }
    const qId = searchParams.get("id");
    if (qId) {
      setSelectedId(qId);
      setFilter("all");
    }
  }, [searchParams, writable]);

  const detailSeqRef = useRef(0);
  const filterRef = useRef<IncidentFilter>(filter);

  useEffect(() => {
    filterRef.current = filter;
  }, [filter]);

  const loadList = useCallback(async (quiet = false) => {
    if (!quiet) setLoading(true);
    try {
      const res = await api.listIncidents();
      const list = res.incidents ?? [];
      setIncidents(list);
      setError(null);
      setSelectedId((prev) => {
        if (prev) return prev;
        if (filterRef.current === "active") {
          return (
            list.find((inc) => inc.status !== "resolved")?.id ??
            list[0]?.id ??
            null
          );
        }
        return list[0]?.id ?? null;
      });
    } catch (err) {
      setError(
        err instanceof Error ? err.message : "Failed to load incidents.",
      );
    } finally {
      setLoading(false);
    }
  }, []);

  const loadDetail = useCallback(async (id: string, syncComposer = false) => {
    const seq = ++detailSeqRef.current;
    try {
      const inc = await api.getIncident(id);
      if (seq !== detailSeqRef.current) return;
      setSelected(inc);
      if (syncComposer) {
        if (inc.status === "investigating") setUpdateStatus("identified");
        else if (inc.status === "identified") setUpdateStatus("monitoring");
        else setUpdateStatus("resolved");
      }
    } catch {
      if (seq !== detailSeqRef.current) return;
      setSelected(null);
    }
  }, []);

  useEffect(() => {
    loadList();
  }, [loadList]);

  useEffect(() => {
    if (selectedId) {
      setUpdateMessage("");
      void loadDetail(selectedId, true);
    } else {
      detailSeqRef.current++;
      setSelected(null);
      setUpdateMessage("");
    }
  }, [selectedId, loadDetail]);

  useStreamListener((evt) => {
    if (evt.type === "incident_updated") {
      loadList(true);
      if (selectedId) void loadDetail(selectedId, false);
    }
  });

  const activeCount = useMemo(
    () => incidents.filter((i) => i.status !== "resolved").length,
    [incidents],
  );
  const resolvedCount = useMemo(
    () => incidents.filter((i) => i.status === "resolved").length,
    [incidents],
  );

  const filtered = useMemo(() => {
    return incidents.filter((inc) => {
      if (filter === "active") return inc.status !== "resolved";
      if (filter === "resolved") return inc.status === "resolved";
      return true;
    });
  }, [incidents, filter]);

  const handleFilterChange = (next: IncidentFilter) => {
    setFilter(next);
    const nextList = incidents.filter((inc) => {
      if (next === "active") return inc.status !== "resolved";
      if (next === "resolved") return inc.status === "resolved";
      return true;
    });
    if (!nextList.some((i) => i.id === selectedId)) {
      setSelectedId(nextList[0]?.id ?? null);
    }
  };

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

  const postUpdate = async () => {
    if (!selected || !updateMessage.trim() || posting) return;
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

  const handlePostUpdate = async (e: React.FormEvent) => {
    e.preventDefault();
    await postUpdate();
  };

  const evidence = selected?.evidence;

  const evidenceJson = useMemo(() => {
    if (!evidence) return null;
    if (Array.isArray(evidence) && evidence.length === 0) {
      return null;
    }
    if (!Array.isArray(evidence) && Object.keys(evidence).length === 0) {
      return null;
    }
    return JSON.stringify(evidence, null, 2);
  }, [evidence]);

  const evidenceFieldCount = useMemo(() => {
    if (!evidence) return 0;
    return Array.isArray(evidence)
      ? evidence.length
      : Object.keys(evidence).length;
  }, [evidence]);

  return (
    <div className="space-y-5 animate-fade-in">
      <PageHeader
        title="Incidents"
        description="Investigate outages, inspect captured failure evidence, and publish timeline updates."
        badge={
          activeCount > 0 ? (
            <Badge variant="down" dot>
              {activeCount} active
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
              Declare incident
            </Button>
          ) : undefined
        }
      />

      <UnderlineTabs<IncidentFilter>
        ariaLabel="Incident status filter"
        value={filter}
        onChange={handleFilterChange}
        items={[
          {
            id: "active",
            label: "Active",
            count: activeCount,
            countVariant: activeCount > 0 ? "down" : "neutral",
          },
          {
            id: "resolved",
            label: "Resolved",
            count: resolvedCount,
            countVariant: "neutral",
          },
          {
            id: "all",
            label: "All",
            count: incidents.length,
            countVariant: "neutral",
          },
        ]}
      />

      {error && <ErrorState message={error} onRetry={() => loadList()} />}

      {loading ? (
        <IncidentsSplitSkeleton />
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
            filter === "active" && incidents.length > 0 ? (
              <Button
                variant="outline"
                size="sm"
                onClick={() => handleFilterChange("all")}
              >
                View all history
              </Button>
            ) : writable ? (
              <Button
                variant="primary"
                size="sm"
                onClick={() => setDrawerOpen(true)}
              >
                <Plus className="h-3.5 w-3.5" strokeWidth={1.8} />
                Declare incident
              </Button>
            ) : undefined
          }
        />
      ) : (
        <div className="grid grid-cols-1 lg:grid-cols-12 gap-5 items-start">
          {/* Incident list */}
          <Surface className="lg:col-span-5 overflow-hidden">
            <SurfaceHeader
              title={
                filter === "active"
                  ? "Active queue"
                  : filter === "resolved"
                    ? "Resolved history"
                    : "All incidents"
              }
              badge={
                <span className="rounded-full bg-subtle px-2 py-0.5 font-mono text-[10.5px] font-medium text-muted tabular-nums">
                  {filtered.length}
                </span>
              }
            />
            <div className="divide-y divide-border max-h-[720px] overflow-y-auto">
              {filtered.map((inc) => {
                const isSelected = selectedId === inc.id;
                const statusMeta = INCIDENT_STATUS_META[inc.status];
                const severityMeta = INCIDENT_SEVERITY_META[inc.severity];
                return (
                  <button
                    key={inc.id}
                    type="button"
                    onClick={() => {
                      setSelectedId(inc.id);
                      setEvidenceOpen(true);
                    }}
                    className={cn(
                      "w-full text-left border-l-2 px-4 py-3.5 transition-colors duration-150 cursor-pointer focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-[var(--ring)]",
                      isSelected
                        ? "border-l-ink bg-subtle/80"
                        : "border-l-transparent hover:bg-subtle/40",
                    )}
                  >
                    <div className="flex items-start justify-between gap-2.5">
                      <span className="text-[13px] font-medium text-ink leading-5 min-w-0">
                        {inc.title}
                      </span>
                      <Badge
                        variant={statusBadgeVariant(inc.status)}
                        dot={inc.status !== "resolved"}
                        className="shrink-0"
                      >
                        {statusMeta.label}
                      </Badge>
                    </div>

                    <div className="mt-2 flex flex-wrap items-center gap-x-2 gap-y-1.5 text-[11px] text-muted">
                      <Badge
                        variant={severityBadgeVariant(inc.severity)}
                        className="px-2 py-0 text-[10px] leading-4"
                      >
                        {severityMeta.label}
                      </Badge>
                      <span className="truncate max-w-[160px] text-secondary font-medium">
                        {inc.monitor_name || "Manual"}
                      </span>
                      <span aria-hidden="true">·</span>
                      <span className="font-mono tabular-nums">
                        {formatRelativeTime(inc.started_at)}
                      </span>
                      <span aria-hidden="true">·</span>
                      <span className="font-mono tabular-nums">
                        {formatDuration(inc.started_at, inc.resolved_at)}
                      </span>
                    </div>
                  </button>
                );
              })}
            </div>
          </Surface>

          {/* Incident detail panel */}
          <Surface className="lg:col-span-7 overflow-hidden">
            {!selected ? (
              <div className="px-6 py-20 text-center">
                <p className="text-[13px] text-secondary">
                  Select an incident from the list to inspect its timeline and evidence.
                </p>
              </div>
            ) : (
              <div>
                {/* Header */}
                <SurfaceSection padding="lg" className="space-y-3.5">
                  <div className="flex flex-wrap items-start justify-between gap-3">
                    <div className="space-y-1.5 min-w-0 flex-1">
                      <div className="flex flex-wrap items-center gap-2">
                        <Badge
                          variant={statusBadgeVariant(selected.status)}
                          dot={selected.status !== "resolved"}
                        >
                          {INCIDENT_STATUS_META[selected.status].label}
                        </Badge>
                        <Badge variant={severityBadgeVariant(selected.severity)}>
                          {INCIDENT_SEVERITY_META[selected.severity].label}
                        </Badge>
                        <span className="inline-flex items-center gap-1 rounded-full border border-border bg-subtle/60 px-2 py-0.5 text-[11px] font-medium text-secondary">
                          {selected.public ? (
                            <>
                              <Globe className="h-3 w-3 text-muted" strokeWidth={1.6} />
                              Public
                            </>
                          ) : (
                            <>
                              <Lock className="h-3 w-3 text-muted" strokeWidth={1.6} />
                              Internal
                            </>
                          )}
                        </span>
                      </div>
                      <h2 className="text-[17px] font-semibold tracking-[-0.02em] text-ink leading-6">
                        {selected.title}
                      </h2>
                      {selected.summary && (
                        <p className="text-[13px] text-secondary leading-5">
                          {selected.summary}
                        </p>
                      )}
                    </div>

                    {writable &&
                      selected.status !== "resolved" &&
                      !selected.acknowledged_at && (
                        <Button
                          variant="outline"
                          size="xs"
                          loading={acking}
                          onClick={handleAck}
                        >
                          <Check className="h-3.5 w-3.5" strokeWidth={1.8} />
                          Acknowledge
                        </Button>
                      )}
                  </div>

                  <div className="flex flex-wrap items-center gap-x-4 gap-y-1.5 pt-1 text-[11.5px] text-muted">
                    <span className="inline-flex items-center gap-1.5">
                      <Clock className="h-3.5 w-3.5" strokeWidth={1.6} />
                      Started
                      <span className="font-mono text-ink tabular-nums">
                        {formatDateTime(selected.started_at)}
                      </span>
                    </span>
                    <span className="inline-flex items-center gap-1.5">
                      {selected.resolved_at ? "Duration" : "Elapsed"}
                      <span className="font-mono text-ink tabular-nums">
                        {formatDuration(
                          selected.started_at,
                          selected.resolved_at,
                        )}
                      </span>
                    </span>
                    {selected.monitor_name && (
                      <span className="inline-flex items-center gap-1.5">
                        Monitor
                        <span className="font-medium text-ink">
                          {selected.monitor_name}
                        </span>
                      </span>
                    )}
                    {selected.acknowledged_at && (
                      <span className="inline-flex items-center gap-1 text-[var(--status-up)]">
                        <Check className="h-3 w-3" strokeWidth={2} />
                        Ack by{" "}
                        <span className="font-medium">
                          {selected.acknowledged_by || "operator"}
                        </span>
                      </span>
                    )}
                  </div>
                </SurfaceSection>

                {/* Collapsible Failure evidence viewer */}
                {evidenceJson && (
                  <SurfaceSection divided padding="md" className="space-y-2.5">
                    <div className="flex items-center justify-between gap-2">
                      <button
                        type="button"
                        onClick={() => setEvidenceOpen((prev) => !prev)}
                        aria-expanded={evidenceOpen}
                        className="inline-flex items-center gap-2 text-left text-[12.5px] font-semibold text-ink hover:text-ink/80 transition-colors cursor-pointer"
                      >
                        {evidenceOpen ? (
                          <ChevronDown className="h-3.5 w-3.5 text-muted" strokeWidth={1.8} />
                        ) : (
                          <ChevronRight className="h-3.5 w-3.5 text-muted" strokeWidth={1.8} />
                        )}
                        <Terminal className="h-3.5 w-3.5 text-muted" strokeWidth={1.6} />
                        <span>Failure evidence</span>
                        <span className="rounded-full bg-subtle px-2 py-0.5 font-mono text-[10px] font-medium text-muted tabular-nums">
                          {evidenceFieldCount} field{evidenceFieldCount === 1 ? "" : "s"}
                        </span>
                      </button>
                      <CopyButton
                        value={evidenceJson}
                        label="Copy JSON"
                        size="xs"
                        variant="ghost"
                      />
                    </div>

                    {evidenceOpen && (
                      <pre className="max-h-72 overflow-auto rounded-xl border border-border bg-subtle/40 p-3.5 font-mono text-[11.5px] text-ink leading-5">
                        {evidenceJson}
                      </pre>
                    )}
                  </SurfaceSection>
                )}

                {/* Vertical Timeline */}
                <SurfaceSection divided padding="lg" className="space-y-4">
                  <div className="flex items-center justify-between gap-2">
                    <h3 className="text-[12.5px] font-semibold text-ink">
                      Timeline
                    </h3>
                    <span className="font-mono text-[11px] text-muted tabular-nums">
                      {(selected.updates ?? []).length} update
                      {(selected.updates ?? []).length === 1 ? "" : "s"}
                    </span>
                  </div>

                  {(selected.updates ?? []).length === 0 ? (
                    <p className="rounded-xl border border-dashed border-border bg-subtle/30 px-4 py-5 text-center text-[12.5px] text-muted">
                      No timeline updates posted yet.
                    </p>
                  ) : (
                    <ol className="relative space-y-5 border-l border-border pl-5 ml-2">
                      {(selected.updates ?? []).map((u) => {
                        const meta = INCIDENT_STATUS_META[u.status];
                        return (
                          <li key={u.id} className="relative">
                            <span
                              aria-hidden="true"
                              className={cn(
                                "absolute -left-[25px] top-1.5 h-2.5 w-2.5 rounded-full ring-4 ring-surface",
                                meta.dotColor,
                              )}
                            />
                            <div className="flex flex-wrap items-center justify-between gap-2">
                              <span
                                className={cn(
                                  "text-[12px] font-semibold",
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
                              <div className="mt-1 text-[11px] text-muted">
                                by {u.author}
                              </div>
                            )}
                          </li>
                        );
                      })}
                    </ol>
                  )}
                </SurfaceSection>

                {/* Post update composer */}
                {writable && (
                  <SurfaceSection
                    divided
                    subtle
                    padding="lg"
                  >
                    <form onSubmit={handlePostUpdate} className="space-y-3">
                      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-2.5">
                        <span className="text-[12.5px] font-semibold text-ink">
                          Post update
                        </span>
                        <div className="overflow-x-auto max-w-full">
                          <SegmentedControl<IncidentStatus>
                            ariaLabel="Incident update status"
                            size="xs"
                            value={updateStatus}
                            onChange={setUpdateStatus}
                            options={UPDATE_STATUS_OPTIONS}
                          />
                        </div>
                      </div>
                      <Textarea
                        rows={3}
                        placeholder="Share root cause findings, mitigation steps, or recovery status..."
                        value={updateMessage}
                        onChange={(e) => setUpdateMessage(e.target.value)}
                        onKeyDown={(e) => {
                          if ((e.metaKey || e.ctrlKey) && e.key === "Enter") {
                            e.preventDefault();
                            void postUpdate();
                          }
                        }}
                        className="min-h-[78px] text-[13px]"
                      />
                      <div className="flex items-center justify-between gap-2">
                        <span className="text-[11px] text-muted">
                          Press Ctrl/Cmd + Enter to post
                        </span>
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
                  </SurfaceSection>
                )}
              </div>
            )}
          </Surface>
        </div>
      )}

      <IncidentDrawer
        open={drawerOpen}
        onClose={() => setDrawerOpen(false)}
        onCreated={(inc) => {
          setIncidents((prev) => [inc, ...prev]);
          setSelectedId(inc.id);
          setSelected(inc);
          setEvidenceOpen(true);
        }}
      />
    </div>
  );
}

export default function IncidentsPage() {
  return (
    <Suspense fallback={<IncidentsSplitSkeleton />}>
      <IncidentsPageContent />
    </Suspense>
  );
}

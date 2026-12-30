"use client";

import {
  Suspense,
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import {
  Activity,
  ArrowUpRight,
  CalendarClock,
  FileUp,
  Globe,
  HeartPulse,
  LayoutGrid,
  Play,
  Plug,
  Plus,
  Radio,
  Search,
  Server,
  ShieldCheck,
  Table2,
  Trash2,
  Upload,
  X,
} from "lucide-react";
import { api } from "@/lib/api";
import {
  cn,
  formatInterval,
  formatLatency,
  formatRelativeTime,
  formatUptime,
} from "@/lib/utils";
import { PageHeader } from "@/components/ui/page-header";
import { Surface } from "@/components/ui/surface";
import { SegmentedControl } from "@/components/ui/tabs";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Input, Textarea } from "@/components/ui/input";
import { Modal } from "@/components/ui/modal";
import { StatusDot, StatusPill } from "@/components/ui/status-dot";
import { Switch } from "@/components/ui/switch";
import { CardGridSkeleton, TableRowsSkeleton } from "@/components/ui/skeleton";
import { EmptyState } from "@/components/ui/empty-state";
import { ErrorState } from "@/components/ui/error-state";
import { MonitorDrawer } from "@/components/monitors/monitor-drawer";
import { useToast } from "@/components/ui/toast";
import { useStreamListener } from "@/components/events-context";
import { useAuth } from "@/components/providers";
import { canMutate } from "@/lib/roles";
import type { Monitor, MonitorStatus, MonitorType } from "@/lib/types";

type ViewMode = "table" | "cards";

const STATUS_FILTERS: Array<{
  value: "all" | MonitorStatus;
  label: string;
  dotStatus?: MonitorStatus;
}> = [
  { value: "all", label: "All" },
  { value: "up", label: "Up", dotStatus: "up" },
  { value: "degraded", label: "Degraded", dotStatus: "degraded" },
  { value: "down", label: "Down", dotStatus: "down" },
  { value: "maintenance", label: "Maintenance", dotStatus: "maintenance" },
  { value: "paused", label: "Paused", dotStatus: "paused" },
];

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

const SAMPLE_IMPORT_JSON = JSON.stringify(
  {
    monitors: [
      {
        name: "Production API",
        type: "http",
        target: "https://api.example.com/health",
        interval_seconds: 60,
        regions: ["default"],
      },
      {
        name: "Primary Postgres",
        type: "tcp",
        target: "db.internal:5432",
        interval_seconds: 60,
        regions: ["default"],
      },
    ],
  },
  null,
  2,
);

function CheckTypeBadge({ type }: { type: MonitorType }) {
  const meta = CHECK_TYPE_META[type] ?? CHECK_TYPE_META.http;
  const Icon = meta.icon;
  return (
    <span className="inline-flex items-center gap-1 rounded-md border border-border bg-subtle/80 px-1.5 py-0.5 font-mono text-[10px] font-medium uppercase tracking-[0.03em] text-secondary shrink-0">
      <Icon className="h-2.5 w-2.5 text-muted" strokeWidth={1.7} />
      {meta.code}
    </span>
  );
}

function MonitorsPageContent() {
  const searchParams = useSearchParams();
  const toast = useToast();
  const { user } = useAuth();
  const writable = canMutate(user?.role);

  const [monitors, setMonitors] = useState<Monitor[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [statusFilter, setStatusFilter] = useState<"all" | MonitorStatus>("all");
  const [query, setQuery] = useState("");
  const [viewMode, setViewMode] = useState<ViewMode>("table");
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [checkingId, setCheckingId] = useState<string | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<Monitor | null>(null);
  const [deleting, setDeleting] = useState(false);

  const [importOpen, setImportOpen] = useState(false);
  const [importText, setImportText] = useState("");
  const [importFileName, setImportFileName] = useState<string | null>(null);
  const [importDragging, setImportDragging] = useState(false);
  const [importError, setImportError] = useState<string | null>(null);
  const [importing, setImporting] = useState(false);
  const fileInputRef = useRef<HTMLInputElement | null>(null);

  useEffect(() => {
    if (writable && searchParams.get("new") === "1") {
      setDrawerOpen(true);
    }
  }, [searchParams, writable]);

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
        m.type.toLowerCase().includes(q) ||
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
    setMonitors((prev) =>
      prev.map((item) =>
        item.id === m.id
          ? {
              ...item,
              paused: nextPaused,
              status: nextPaused ? "paused" : "unknown",
            }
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

  const handleConfirmDelete = async () => {
    if (!deleteTarget) return;
    setDeleting(true);
    try {
      await api.deleteMonitor(deleteTarget.id);
      setMonitors((prev) => prev.filter((item) => item.id !== deleteTarget.id));
      toast.success("Monitor deleted", deleteTarget.name);
      setDeleteTarget(null);
    } catch (err) {
      toast.error(
        "Delete failed",
        err instanceof Error ? err.message : undefined,
      );
    } finally {
      setDeleting(false);
    }
  };

  const handleReadImportFile = async (file: File) => {
    try {
      const text = await file.text();
      setImportText(text);
      setImportFileName(file.name);
      setImportError(null);
    } catch {
      setImportError("Could not read the selected file.");
    }
  };

  const handleImport = async () => {
    const raw = importText.trim();
    if (!raw) {
      setImportError("Paste JSON or YAML content, or drop a file above.");
      return;
    }
    setImportError(null);
    setImporting(true);
    try {
      let payload: { monitors?: unknown; format?: "yaml"; yaml?: string };
      let parsedAsJson = false;
      let parsedJson: unknown;
      try {
        parsedJson = JSON.parse(raw) as unknown;
        parsedAsJson = true;
      } catch {
        payload = { format: "yaml", yaml: raw };
      }

      if (parsedAsJson) {
        if (Array.isArray(parsedJson)) {
          payload = { monitors: parsedJson };
        } else if (
          parsedJson &&
          typeof parsedJson === "object" &&
          "monitors" in parsedJson &&
          Array.isArray((parsedJson as { monitors: unknown }).monitors)
        ) {
          payload = { monitors: (parsedJson as { monitors: unknown[] }).monitors };
        } else {
          setImportError(
            'Invalid JSON import format. Provide a JSON array of monitors or an object with a "monitors" array.',
          );
          setImporting(false);
          return;
        }
      }

      const res = await api.importMonitors(payload!);
      const created = res.created?.length ?? 0;
      const failed = res.errors?.length ?? 0;
      const errorSummary = (res.errors ?? [])
        .map((e) => {
          const label = e.slug ? e.slug : `#${e.index + 1}`;
          return `${label}: ${e.error}`;
        })
        .join("\n");

      if (created > 0 && failed === 0) {
        toast.success(`Imported ${created} monitor${created === 1 ? "" : "s"}`);
        setImportOpen(false);
        setImportText("");
        setImportFileName(null);
        setImportError(null);
        await loadMonitors(true);
      } else if (created > 0 && failed > 0) {
        setImportError(
          `Imported ${created} monitor${created === 1 ? "" : "s"}, ${failed} failed:\n${errorSummary}`,
        );
        toast.success(
          `Imported ${created} monitor${created === 1 ? "" : "s"}`,
          `${failed} failed — see details in modal`,
        );
        await loadMonitors(true);
      } else {
        const msg =
          errorSummary || "Check the payload format and try again.";
        setImportError(msg);
        toast.error(
          "No monitors imported",
          res.errors?.[0]?.error ?? "Check the payload format and try again.",
        );
      }
    } catch (err) {
      const msg =
        err instanceof Error ? err.message : "Failed to import monitors.";
      setImportError(msg);
      toast.error("Import failed", msg);
    } finally {
      setImporting(false);
    }
  };

  return (
    <div className="space-y-6 animate-fade-in">
      <PageHeader
        title="Monitors"
        badge={
          !loading && monitors.length > 0 ? (
            <Badge variant="neutral" className="font-mono tabular-nums">
              {monitors.length}
            </Badge>
          ) : undefined
        }
        description="Manage HTTP, TCP, DNS, TLS, ping, domain, and heartbeat checks across regions."
        actions={
          writable ? (
            <>
              <Button
                variant="outline"
                size="sm"
                onClick={() => {
                  setImportError(null);
                  setImportOpen(true);
                }}
              >
                <Upload className="h-3.5 w-3.5" strokeWidth={1.7} />
                Import JSON
              </Button>
              <Button
                variant="primary"
                size="sm"
                onClick={() => setDrawerOpen(true)}
              >
                <Plus className="h-3.5 w-3.5" strokeWidth={1.8} />
                New monitor
              </Button>
            </>
          ) : undefined
        }
      />

      {/* Status filter pills + Search + View switcher */}
      <div className="flex flex-col xl:flex-row xl:items-center justify-between gap-3">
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
                  "inline-flex items-center gap-1.5 rounded-full border px-3 py-1 text-[12px] font-medium transition-all duration-150 cursor-pointer select-none",
                  "focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--ring)]",
                  active
                    ? "border-ink bg-ink text-canvas shadow-[var(--shadow-xs)]"
                    : "border-border bg-surface text-secondary hover:text-ink hover:border-border-strong",
                )}
              >
                {f.dotStatus && !active && (
                  <StatusDot status={f.dotStatus} size="xs" pulse={false} />
                )}
                <span>{f.label}</span>
                <span
                  className={cn(
                    "font-mono text-[10.5px] tabular-nums",
                    active ? "opacity-75" : "text-muted",
                  )}
                >
                  {count}
                </span>
              </button>
            );
          })}
        </div>

        <div className="flex flex-wrap sm:flex-nowrap items-center gap-2.5">
          <div className="relative flex-1 sm:w-64 xl:w-72">
            <Search
              className="pointer-events-none absolute left-3 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-muted"
              strokeWidth={1.6}
            />
            <Input
              placeholder="Search name, target, type, tag..."
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              className="h-8 pl-8 pr-8 text-[13px]"
            />
            {query && (
              <button
                type="button"
                aria-label="Clear search"
                onClick={() => setQuery("")}
                className="absolute right-2 top-1/2 -translate-y-1/2 flex h-5 w-5 items-center justify-center rounded-md text-muted hover:bg-subtle hover:text-ink cursor-pointer"
              >
                <X className="h-3 w-3" strokeWidth={1.7} />
              </button>
            )}
          </div>

          <SegmentedControl
            value={viewMode}
            onChange={setViewMode}
            ariaLabel="Monitor layout"
            options={[
              {
                id: "table",
                label: "Table",
                icon: <Table2 className="h-3.5 w-3.5" strokeWidth={1.6} />,
              },
              {
                id: "cards",
                label: "Cards",
                icon: <LayoutGrid className="h-3.5 w-3.5" strokeWidth={1.6} />,
              },
            ]}
          />
        </div>
      </div>

      {error && <ErrorState message={error} onRetry={() => loadMonitors()} />}

      {loading ? (
        viewMode === "cards" ? (
          <CardGridSkeleton count={6} />
        ) : (
          <TableRowsSkeleton rows={7} />
        )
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
              ? "Create your first check to track availability, latency, DNS records, and certificate or domain expiry."
              : "Try clearing your search query or switching the status filter."
          }
          action={
            monitors.length === 0 && writable ? (
              <div className="flex flex-wrap items-center justify-center gap-2">
                <Button
                  variant="primary"
                  size="sm"
                  onClick={() => setDrawerOpen(true)}
                >
                  <Plus className="h-3.5 w-3.5" strokeWidth={1.8} />
                  New monitor
                </Button>
                <Button
                  variant="outline"
                  size="sm"
                  onClick={() => setImportOpen(true)}
                >
                  <Upload className="h-3.5 w-3.5" strokeWidth={1.7} />
                  Import JSON
                </Button>
              </div>
            ) : monitors.length === 0 ? undefined : (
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
      ) : viewMode === "cards" ? (
        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-4 animate-panel-in">
          {filtered.map((m) => (
            <Surface
              key={m.id}
              as="article"
              interactive
              padding="md"
              className="flex flex-col justify-between gap-4"
            >
              <div>
                <div className="flex items-center justify-between gap-2">
                  <CheckTypeBadge type={m.type} />
                  <StatusPill status={m.status} />
                </div>

                <Link
                  href={`/monitors/${m.id}`}
                  className="group mt-3 block focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--ring)] rounded-md"
                >
                  <div className="flex items-center justify-between gap-2">
                    <h2 className="text-[15px] font-semibold tracking-[-0.015em] text-ink truncate group-hover:underline decoration-border-strong underline-offset-2">
                      {m.name}
                    </h2>
                    <ArrowUpRight className="h-3.5 w-3.5 shrink-0 text-muted group-hover:text-ink transition-transform group-hover:translate-x-0.5 group-hover:-translate-y-0.5" />
                  </div>
                  <p className="mt-0.5 font-mono text-[11.5px] text-muted truncate">
                    {m.target}
                  </p>
                </Link>

                <div className="mt-4 grid grid-cols-3 gap-2 rounded-xl border border-border/80 bg-subtle/40 px-3 py-2.5">
                  <div>
                    <div className="text-[10.5px] text-muted">Uptime 24h</div>
                    <div className="mt-0.5 font-mono text-[12.5px] font-semibold text-ink tabular-nums">
                      {formatUptime(m.uptime_24h ?? m.uptime_30d, 2)}
                    </div>
                  </div>
                  <div>
                    <div className="text-[10.5px] text-muted">Latency</div>
                    <div className="mt-0.5 font-mono text-[12.5px] font-semibold text-ink tabular-nums">
                      {formatLatency(m.last_latency_ms)}
                    </div>
                  </div>
                  <div>
                    <div className="text-[10.5px] text-muted">Interval</div>
                    <div className="mt-0.5 font-mono text-[12.5px] font-semibold text-secondary tabular-nums">
                      {formatInterval(m.interval_seconds)}
                    </div>
                  </div>
                </div>

                {(m.regions?.length ?? 0) > 0 && (
                  <div className="mt-3 flex flex-wrap items-center gap-1">
                    {(m.regions ?? []).slice(0, 3).map((r) => (
                      <span
                        key={r}
                        className="rounded-md bg-subtle px-1.5 py-0.5 font-mono text-[10px] text-secondary"
                      >
                        {r}
                      </span>
                    ))}
                    {(m.regions?.length ?? 0) > 3 && (
                      <span className="font-mono text-[10px] text-muted">
                        +{(m.regions?.length ?? 0) - 3}
                      </span>
                    )}
                  </div>
                )}
              </div>

              <div className="flex items-center justify-between gap-2 border-t border-border/80 pt-3">
                <span className="font-mono text-[11px] text-muted tabular-nums">
                  {formatRelativeTime(m.last_checked_at)}
                </span>
                {writable ? (
                  <div className="flex items-center gap-1.5">
                    <Switch
                      size="sm"
                      checked={!m.paused}
                      onCheckedChange={(checked) =>
                        handleTogglePause(m, checked)
                      }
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
                      title="Delete monitor"
                      aria-label="Delete monitor"
                      onClick={() => setDeleteTarget(m)}
                    >
                      <Trash2 className="h-3.5 w-3.5" strokeWidth={1.5} />
                    </Button>
                  </div>
                ) : (
                  <Link
                    href={`/monitors/${m.id}`}
                    className="inline-flex items-center gap-1 text-[11.5px] font-medium text-secondary hover:text-ink"
                  >
                    Inspect
                    <ArrowUpRight className="h-3 w-3" strokeWidth={1.6} />
                  </Link>
                )}
              </div>
            </Surface>
          ))}
        </div>
      ) : (
        <Surface className="animate-panel-in overflow-x-auto">
          <table className="w-full min-w-[780px] text-left border-collapse">
            <thead>
              <tr className="border-b border-border bg-subtle/40 text-[11px] font-medium text-muted uppercase tracking-wider">
                <th className="py-2.5 pl-4 pr-3">Monitor</th>
                <th className="py-2.5 px-3">Status</th>
                <th className="py-2.5 px-3">Regions</th>
                <th className="py-2.5 px-3 text-right">Uptime 24h</th>
                <th className="py-2.5 px-3 text-right">Latency</th>
                <th className="py-2.5 px-3 text-right">Interval</th>
                {writable && (
                  <th className="py-2.5 pl-3 pr-4 text-right">Actions</th>
                )}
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
                      <StatusDot
                        status={m.status}
                        size="sm"
                        className="mt-1.5"
                      />
                      <div className="min-w-0">
                        <div className="flex items-center gap-2">
                          <span className="font-medium text-ink truncate group-hover:underline decoration-border-strong underline-offset-2">
                            {m.name}
                          </span>
                          <CheckTypeBadge type={m.type} />
                        </div>
                        <div className="font-mono text-[11px] text-muted truncate max-w-[320px] mt-0.5">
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
                          className="rounded-md bg-subtle px-1.5 py-0.5 font-mono text-[10px] text-secondary"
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
                  {writable && (
                    <td className="py-3 pl-3 pr-4">
                      <div className="flex items-center justify-end gap-1.5">
                        <Switch
                          size="sm"
                          checked={!m.paused}
                          onCheckedChange={(checked) =>
                            handleTogglePause(m, checked)
                          }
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
                          title="Delete monitor"
                          aria-label="Delete monitor"
                          onClick={() => setDeleteTarget(m)}
                        >
                          <Trash2 className="h-3.5 w-3.5" strokeWidth={1.5} />
                        </Button>
                      </div>
                    </td>
                  )}
                </tr>
              ))}
            </tbody>
          </table>
        </Surface>
      )}

      <MonitorDrawer
        open={drawerOpen}
        onClose={() => setDrawerOpen(false)}
        onSaved={() => loadMonitors(true)}
      />

      <ConfirmDialog
        open={Boolean(deleteTarget)}
        onClose={() => setDeleteTarget(null)}
        onConfirm={handleConfirmDelete}
        title="Delete monitor"
        description={
          deleteTarget
            ? `Delete "${deleteTarget.name}" and its check configuration? This action cannot be undone.`
            : undefined
        }
        confirmLabel="Delete monitor"
        variant="danger"
        loading={deleting}
      />

      <Modal
        open={importOpen}
        onClose={() => {
          if (importing) return;
          setImportOpen(false);
        }}
        title="Import monitors"
        description="Upload or paste a JSON monitor list or an upzo.yaml document. Existing slugs are skipped automatically."
        size="lg"
        footer={
          <>
            <Button
              variant="outline"
              size="sm"
              disabled={importing}
              onClick={() => setImportOpen(false)}
            >
              Cancel
            </Button>
            <Button
              variant="primary"
              size="sm"
              loading={importing}
              onClick={() => void handleImport()}
            >
              <Upload className="h-3.5 w-3.5" strokeWidth={1.7} />
              Import monitors
            </Button>
          </>
        }
      >
        <div className="space-y-4">
          {/* File dropzone */}
          <div
            role="button"
            tabIndex={0}
            onClick={() => fileInputRef.current?.click()}
            onKeyDown={(e) => {
              if (e.key === "Enter" || e.key === " ") {
                e.preventDefault();
                fileInputRef.current?.click();
              }
            }}
            onDragOver={(e) => {
              e.preventDefault();
              setImportDragging(true);
            }}
            onDragLeave={() => setImportDragging(false)}
            onDrop={(e) => {
              e.preventDefault();
              setImportDragging(false);
              const file = e.dataTransfer.files?.[0];
              if (file) void handleReadImportFile(file);
            }}
            className={cn(
              "flex flex-col items-center justify-center rounded-xl border border-dashed px-4 py-5 text-center transition-colors cursor-pointer",
              importDragging
                ? "border-ink bg-subtle"
                : "border-border-strong/75 bg-subtle/35 hover:border-border-strong hover:bg-subtle/60",
            )}
          >
            <input
              ref={fileInputRef}
              type="file"
              accept=".json,.yaml,.yml,application/json,text/yaml"
              className="hidden"
              onChange={(e) => {
                const file = e.target.files?.[0];
                if (file) void handleReadImportFile(file);
                e.target.value = "";
              }}
            />
            <span className="flex h-9 w-9 items-center justify-center rounded-xl border border-border bg-surface text-secondary shadow-[var(--shadow-xs)]">
              <FileUp className="h-4 w-4" strokeWidth={1.6} />
            </span>
            <p className="mt-2.5 text-[13px] font-medium text-ink">
              {importFileName
                ? `Loaded ${importFileName}`
                : "Drop a .json or .yaml file here, or click to browse"}
            </p>
            <p className="mt-0.5 text-[11.5px] text-muted">
              Supports Upzo JSON exports and upzo.yaml config documents
            </p>
          </div>

          <div className="space-y-1.5">
            <div className="flex items-center justify-between gap-2">
              <span className="text-[12px] font-medium text-ink">
                Payload (JSON or YAML)
              </span>
              <button
                type="button"
                onClick={() => {
                  setImportText(SAMPLE_IMPORT_JSON);
                  setImportFileName(null);
                  setImportError(null);
                }}
                className="text-[11.5px] font-medium text-secondary hover:text-ink transition-colors cursor-pointer"
              >
                Insert sample JSON
              </button>
            </div>
            <Textarea
              rows={9}
              className="font-mono text-[12px]"
              placeholder='{"monitors":[{"name":"API","type":"http","target":"https://api.example.com"}]}'
              value={importText}
              error={Boolean(importError)}
              onChange={(e) => {
                setImportText(e.target.value);
                if (importError) setImportError(null);
              }}
            />
          </div>

          {importError && (
            <div
              role="alert"
              className="rounded-xl border border-[var(--status-down-border)] bg-[var(--status-down-soft)] px-3.5 py-2.5 text-[12px] text-[var(--status-down)] whitespace-pre-line"
            >
              {importError}
            </div>
          )}
        </div>
      </Modal>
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

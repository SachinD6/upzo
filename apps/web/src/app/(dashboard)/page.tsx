"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import Link from "next/link";
import {
  Activity,
  AlertTriangle,
  ArrowRight,
  ArrowUpRight,
  Bell,
  Check,
  CheckCircle2,
  Clock,
  Globe,
  LayoutGrid,
  List,
  Plus,
  Radio,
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
  slugify,
} from "@/lib/utils";
import { INCIDENT_STATUS_META, MONITOR_TYPE_LABELS } from "@/lib/status";
import { PageHeader } from "@/components/ui/page-header";
import { Surface, SurfaceHeader, SurfaceSection } from "@/components/ui/surface";
import { UnderlineTabs, type UnderlineTabItem } from "@/components/ui/tabs";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Badge } from "@/components/ui/badge";
import { StatusDot, StatusPill } from "@/components/ui/status-dot";
import {
  CardGridSkeleton,
  Skeleton,
  TableRowsSkeleton,
} from "@/components/ui/skeleton";
import { ErrorState } from "@/components/ui/error-state";
import { EmptyState } from "@/components/ui/empty-state";
import { LiveStreamBadge } from "@/components/app-shell";
import { MonitorDrawer } from "@/components/monitors/monitor-drawer";
import { useToast } from "@/components/ui/toast";
import { useAuth } from "@/components/providers";
import { canMutate } from "@/lib/roles";
import type { Incident, Monitor, OverviewResponse } from "@/lib/types";

type SectionTab = "board" | "list" | "slowest" | "incidents";

function normalizeQuickUrl(raw: string): { url: string; name: string } | null {
  const trimmed = raw.trim();
  if (!trimmed) return null;
  const candidate = /^https?:\/\//i.test(trimmed)
    ? trimmed
    : `https://${trimmed}`;
  try {
    const parsed = new URL(candidate);
    if (!parsed.hostname || !parsed.hostname.includes(".")) {
      if (parsed.hostname !== "localhost") return null;
    }
    const cleanHost = parsed.hostname.replace(/^www\./i, "");
    const pathPart =
      parsed.pathname && parsed.pathname !== "/"
        ? parsed.pathname.replace(/\/$/, "")
        : "";
    const derivedName = pathPart
      ? `${cleanHost}${pathPart.length > 24 ? "" : pathPart}`
      : cleanHost;
    return {
      url: parsed.toString(),
      name: derivedName,
    };
  } catch {
    return null;
  }
}

export default function OverviewPage() {
  const toast = useToast();
  const { user } = useAuth();
  const writable = canMutate(user?.role);
  const [overview, setOverview] = useState<OverviewResponse | null>(null);
  const [monitors, setMonitors] = useState<Monitor[]>([]);
  const [channelCount, setChannelCount] = useState<number>(0);
  const [statusPageCount, setStatusPageCount] = useState<number>(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [ackingId, setAckingId] = useState<string | null>(null);
  const [tab, setTab] = useState<SectionTab>("board");

  const [quickUrl, setQuickUrl] = useState("");
  const [quickSubmitting, setQuickSubmitting] = useState(false);
  const [quickError, setQuickError] = useState<string | null>(null);

  const loadData = useCallback(async (quiet = false) => {
    if (!quiet) setLoading(true);
    try {
      const [ov, mon, chRes, spRes] = await Promise.all([
        api.overview(),
        api.listMonitors(),
        api.listChannels().catch(() => ({ channels: [] })),
        api.listStatusPages().catch(() => ({ pages: [] })),
      ]);
      setOverview(ov);
      setMonitors(mon.monitors ?? []);
      setChannelCount(chRes.channels?.length ?? 0);
      setStatusPageCount(spRes.pages?.length ?? 0);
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
    if (evt.type === "monitor_status" || evt.type === "incident_updated") {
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

  const handleQuickAdd = async (e: React.FormEvent) => {
    e.preventDefault();
    setQuickError(null);
    const parsed = normalizeQuickUrl(quickUrl);
    if (!parsed) {
      setQuickError("Enter a valid URL such as https://api.example.com/health.");
      return;
    }

    setQuickSubmitting(true);
    try {
      const created = await api.createMonitor({
        name: parsed.name,
        slug: slugify(parsed.name) || undefined,
        type: "http",
        target: parsed.url,
        method: "GET",
        interval_seconds: 60,
        timeout_ms: 10000,
        assertions: { status_codes: [200, 201, 204] },
        regions: ["default"],
        quorum_threshold: 1,
        failure_threshold: 2,
        recovery_threshold: 2,
        follow_redirects: true,
        verify_tls: true,
        tls_warn_days: 14,
      });
      setQuickUrl("");
      toast.success("Monitoring started", `${created.name} (every 60s)`);
      await loadData(true);
    } catch (err) {
      const msg =
        err instanceof Error ? err.message : "Could not create monitor.";
      setQuickError(msg);
      toast.error("Quick-add failed", msg);
    } finally {
      setQuickSubmitting(false);
    }
  };

  const activeIncidents = (overview?.recent_incidents ?? []).filter(
    (inc) => inc.status !== "resolved",
  );

  // Build calm 28-segment health matrix inside the hero card.
  const matrixSegments = useMemo(() => {
    const total = 28;
    const mCount = overview?.total_monitors ?? 0;
    const up = overview?.up_count ?? 0;
    const down = overview?.down_count ?? 0;
    const degraded = overview?.degraded_count ?? 0;
    const maintenance = overview?.maintenance_count ?? 0;
    const paused = overview?.paused_count ?? 0;

    if (mCount === 0) {
      return Array.from({ length: total }, () => "empty" as const);
    }

    const allocate = (count: number, minOne: boolean, remaining: number) => {
      if (count <= 0 || remaining <= 0) return 0;
      const raw = Math.round((count / mCount) * total);
      return Math.min(remaining, Math.max(minOne ? 1 : 0, raw));
    };

    let remaining = total;
    const downSlots = allocate(down, true, remaining);
    remaining -= downSlots;
    const degSlots = allocate(degraded, true, remaining);
    remaining -= degSlots;
    const maintSlots = allocate(maintenance, false, remaining);
    remaining -= maintSlots;
    const pausedSlots = allocate(paused, false, remaining);
    remaining -= pausedSlots;
    const upSlots = Math.min(
      remaining,
      Math.round((up / mCount) * total),
    );
    remaining -= upSlots;
    const unknownSlots = Math.max(0, remaining);

    return [
      ...Array.from({ length: upSlots }, () => "up" as const),
      ...Array.from({ length: degSlots }, () => "degraded" as const),
      ...Array.from({ length: downSlots }, () => "down" as const),
      ...Array.from({ length: maintSlots }, () => "maintenance" as const),
      ...Array.from(
        { length: pausedSlots + unknownSlots },
        () => "empty" as const,
      ),
    ].slice(0, total);
  }, [overview]);

  const statusTone =
    (overview?.down_count ?? 0) > 0
      ? "down"
      : (overview?.degraded_count ?? 0) > 0
        ? "degraded"
        : (overview?.total_monitors ?? 0) > 0
          ? "up"
          : "neutral";

  const tabs: UnderlineTabItem<SectionTab>[] = [
    {
      id: "board",
      label: "Board",
      count: monitors.length || undefined,
      icon: <LayoutGrid className="h-3.5 w-3.5" strokeWidth={1.6} />,
    },
    {
      id: "list",
      label: "List",
      icon: <List className="h-3.5 w-3.5" strokeWidth={1.6} />,
    },
    {
      id: "slowest",
      label: "Slowest",
    },
    {
      id: "incidents",
      label: "Incidents",
      count: overview?.active_incidents || undefined,
      countVariant: "down",
    },
  ];

  const showOnboarding = !loading && monitors.length === 0 && writable;

  const onboardingSteps = [
    {
      step: 1,
      title: "Add your first monitor",
      description: "Paste any URL above for instant 60s HTTP checks and TLS tracking.",
      done: monitors.length > 0,
      href: null as string | null,
      cta: "Advanced options",
      onClick: () => setDrawerOpen(true),
    },
    {
      step: 2,
      title: "Connect an alert channel",
      description: "Route downtime and recovery alerts to Slack, Discord, Telegram, email, or webhooks.",
      done: channelCount > 0,
      href: "/channels?new=1",
      cta: "Add channel",
      onClick: undefined,
    },
    {
      step: 3,
      title: "Publish a status page",
      description: "Share live component uptime, 90-day bars, and incident timelines publicly.",
      done: statusPageCount > 0,
      href: "/status-pages?new=1",
      cta: "Create status page",
      onClick: undefined,
    },
  ];

  return (
    <div className="space-y-7 animate-fade-in">
      <PageHeader
        title="Overview"
        badge={<LiveStreamBadge state={streamState} />}
        description="Health, uptime, and latency across all monitored services."
        actions={
          <>
            <Button
              variant="outline"
              size="sm"
              onClick={() => loadData(true)}
              aria-label="Refresh overview"
            >
              <RefreshCw className="h-3.5 w-3.5" strokeWidth={1.6} />
              Refresh
            </Button>
            {writable && (
              <Button
                variant="primary"
                size="sm"
                onClick={() => setDrawerOpen(true)}
              >
                <Plus className="h-3.5 w-3.5" strokeWidth={1.8} />
                New monitor
              </Button>
            )}
          </>
        }
      />

      {error && <ErrorState message={error} onRetry={() => loadData()} />}

      {/* Signature calm Uptime overview hero card */}
      {loading ? (
        <Skeleton className="h-[228px] w-full rounded-2xl" />
      ) : (
        <Surface padding="lg">
          <div className="flex items-start justify-between gap-4">
            <div className="flex items-center gap-2.5">
              <span className="flex h-8 w-8 items-center justify-center rounded-lg border border-border bg-subtle text-ink">
                <Activity className="h-4 w-4" strokeWidth={1.6} />
              </span>
              <div>
                <div className="text-[13px] font-medium text-ink leading-tight">
                  Uptime overview
                </div>
                <div className="text-[11.5px] text-muted">
                  Global rolling 24h window
                </div>
              </div>
            </div>

            <span
              className={cn(
                "inline-flex items-center gap-1.5 rounded-full border px-2.5 py-1 font-mono text-[11.5px] font-medium tabular-nums",
                statusTone === "up" &&
                  "border-[var(--status-up-border)] bg-[var(--status-up-soft)] text-[var(--status-up)]",
                statusTone === "degraded" &&
                  "border-[var(--status-degraded-border)] bg-[var(--status-degraded-soft)] text-[var(--status-degraded)]",
                statusTone === "down" &&
                  "border-[var(--status-down-border)] bg-[var(--status-down-soft)] text-[var(--status-down)]",
                statusTone === "neutral" &&
                  "border-border bg-subtle text-secondary",
              )}
            >
              <StatusDot
                status={statusTone === "neutral" ? "unknown" : statusTone}
                size="xs"
                pulse={statusTone === "down"}
              />
              {statusTone === "down"
                ? `${overview?.down_count ?? 0} down`
                : statusTone === "degraded"
                  ? `${overview?.degraded_count ?? 0} degraded`
                  : statusTone === "up"
                    ? "All operational"
                    : "No monitors"}
            </span>
          </div>

          <div className="mt-6 flex flex-wrap items-baseline justify-between gap-4">
            <div>
              <div className="font-mono text-[38px] sm:text-[44px] font-semibold tracking-[-0.04em] text-ink tabular-nums leading-none">
                {overview?.total_monitors
                  ? formatUptime(overview.global_uptime_24h, 2)
                  : "0.00%"}
              </div>
              <div className="mt-2 text-[12.5px] text-secondary">
                {overview?.up_count ?? 0} of {overview?.total_monitors ?? 0}{" "}
                services healthy across {overview?.online_probes ?? 0} online{" "}
                {(overview?.online_probes ?? 0) === 1 ? "probe" : "probes"}
              </div>
            </div>
          </div>

          {/* 28-segment micro-bar health matrix */}
          <div
            className="mt-6 flex items-center gap-[5px] sm:gap-[6px]"
            aria-label="Service health distribution"
          >
            {matrixSegments.map((seg, idx) => (
              <span
                key={idx}
                className={cn(
                  "h-3.5 flex-1 rounded-[4px] transition-colors duration-300",
                  seg === "up" && "bg-[var(--status-up)] opacity-85",
                  seg === "degraded" && "bg-[var(--status-degraded)] opacity-90",
                  seg === "down" && "bg-[var(--status-down)] opacity-90",
                  seg === "maintenance" &&
                    "bg-[var(--status-maintenance)] opacity-85",
                  seg === "empty" && "bg-subtle border border-border/80",
                )}
              />
            ))}
          </div>

          {/* Secondary metrics strip */}
          <div className="mt-5 grid grid-cols-2 sm:grid-cols-4 gap-4 border-t border-border/80 pt-4">
            <div>
              <div className="text-[11px] text-muted">Active incidents</div>
              <div
                className={cn(
                  "mt-0.5 font-mono text-[15px] font-semibold tabular-nums",
                  (overview?.active_incidents ?? 0) > 0
                    ? "text-[var(--status-down)]"
                    : "text-ink",
                )}
              >
                {overview?.active_incidents ?? 0}
              </div>
            </div>
            <div>
              <div className="text-[11px] text-muted">Avg latency</div>
              <div className="mt-0.5 font-mono text-[15px] font-semibold text-ink tabular-nums">
                {formatLatency(overview?.avg_latency_ms)}
              </div>
            </div>
            <div>
              <div className="text-[11px] text-muted">Online probes</div>
              <div className="mt-0.5 font-mono text-[15px] font-semibold text-ink tabular-nums">
                {overview?.online_probes ?? 0}
              </div>
            </div>
            <div>
              <div className="text-[11px] text-muted">24h checks</div>
              <div className="mt-0.5 font-mono text-[15px] font-semibold text-ink tabular-nums">
                {formatCompactNumber(overview?.checks_last_24h)}
              </div>
            </div>
          </div>
        </Surface>
      )}

      {/* Effortless Quick-Start Onboarding Surface when workspace has zero monitors */}
      {showOnboarding && (
        <Surface className="overflow-hidden">
          <SurfaceHeader
            icon={<Radio className="h-4 w-4" strokeWidth={1.6} />}
            title="Start monitoring in seconds"
            description="Paste any URL to create an HTTP check with smart defaults (60s interval, TLS tracking, default probe region)."
            badge={<Badge variant="neutral">Quick start</Badge>}
            actions={
              <Button
                variant="outline"
                size="xs"
                onClick={() => setDrawerOpen(true)}
              >
                TCP, DNS, TLS, Ping, Heartbeat
                <ArrowRight className="h-3 w-3" strokeWidth={1.6} />
              </Button>
            }
          />

          <SurfaceSection padding="lg" className="space-y-6">
            {/* Instant Quick-Add URL bar */}
            <form onSubmit={handleQuickAdd} className="space-y-2">
              <div className="flex flex-col sm:flex-row gap-2.5">
                <div className="relative flex-1">
                  <Globe
                    className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-muted"
                    strokeWidth={1.6}
                  />
                  <Input
                    type="text"
                    inputMode="url"
                    placeholder="https://api.example.com/health"
                    aria-label="Website or endpoint URL"
                    value={quickUrl}
                    error={Boolean(quickError)}
                    onChange={(e) => {
                      setQuickUrl(e.target.value);
                      if (quickError) setQuickError(null);
                    }}
                    className="h-10 pl-9 font-mono text-[13px]"
                  />
                </div>
                <Button
                  type="submit"
                  variant="primary"
                  size="lg"
                  loading={quickSubmitting}
                  className="shrink-0"
                >
                  Start monitoring
                  <ArrowRight className="h-3.5 w-3.5" strokeWidth={1.7} />
                </Button>
              </div>
              {quickError ? (
                <p
                  role="alert"
                  className="text-[12px] font-medium text-[var(--status-down)]"
                >
                  {quickError}
                </p>
              ) : (
                <p className="text-[12px] text-muted">
                  Name and slug are derived automatically from the hostname. You can adjust assertions, regions, and channels anytime.
                </p>
              )}
            </form>

            {/* Clean 3-step setup checklist */}
            <div className="border-t border-border pt-5">
              <div className="mb-3 flex items-center justify-between gap-2">
                <span className="text-[12px] font-semibold text-ink">
                  Setup checklist
                </span>
                <span className="font-mono text-[11px] text-muted tabular-nums">
                  {onboardingSteps.filter((s) => s.done).length} of 3 completed
                </span>
              </div>
              <div className="grid grid-cols-1 md:grid-cols-3 gap-3">
                {onboardingSteps.map((item) => (
                  <div
                    key={item.step}
                    className={cn(
                      "flex flex-col justify-between rounded-xl border p-4 transition-colors",
                      item.done
                        ? "border-[var(--status-up-border)] bg-[var(--status-up-soft)]/50"
                        : "border-border bg-subtle/35",
                    )}
                  >
                    <div>
                      <div className="flex items-center gap-2">
                        {item.done ? (
                          <CheckCircle2
                            className="h-4 w-4 shrink-0 text-[var(--status-up)]"
                            strokeWidth={1.8}
                          />
                        ) : (
                          <span className="flex h-5 w-5 shrink-0 items-center justify-center rounded-full border border-border-strong bg-surface font-mono text-[11px] font-semibold text-ink">
                            {item.step}
                          </span>
                        )}
                        <span className="text-[13px] font-semibold text-ink">
                          {item.title}
                        </span>
                      </div>
                      <p className="mt-2 text-[12px] text-secondary leading-5">
                        {item.description}
                      </p>
                    </div>
                    <div className="mt-3.5 pt-1">
                      {item.href ? (
                        <Link
                          href={item.href}
                          className="inline-flex items-center gap-1 text-[12px] font-medium text-ink hover:underline underline-offset-2"
                        >
                          {item.step === 2 && (
                            <Bell className="h-3 w-3 text-secondary" strokeWidth={1.6} />
                          )}
                          {item.cta}
                          <ArrowUpRight className="h-3 w-3" strokeWidth={1.7} />
                        </Link>
                      ) : (
                        <button
                          type="button"
                          onClick={item.onClick}
                          className="inline-flex items-center gap-1 text-[12px] font-medium text-ink hover:underline underline-offset-2 cursor-pointer"
                        >
                          {item.cta}
                          <ArrowRight className="h-3 w-3" strokeWidth={1.7} />
                        </button>
                      )}
                    </div>
                  </div>
                ))}
              </div>
            </div>
          </SurfaceSection>
        </Surface>
      )}

      {/* Active incident callout */}
      {activeIncidents.length > 0 && (
        <div className="space-y-2.5">
          {activeIncidents.slice(0, 3).map((inc) => {
            const meta = INCIDENT_STATUS_META[inc.status];
            return (
              <div
                key={inc.id}
                className="flex flex-col sm:flex-row sm:items-center justify-between gap-3 rounded-2xl border border-[var(--status-down-border)] bg-[var(--status-down-soft)] px-4 py-3.5"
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
                      <Badge
                        variant={
                          inc.status === "investigating" ? "down" : "degraded"
                        }
                      >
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
                  {writable && !inc.acknowledged_at && (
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

      {/* Subtle inline Quick-Add strip when populated */}
      {!loading && monitors.length > 0 && writable && (
        <Surface padding="sm" className="bg-surface/90">
          <form
            onSubmit={handleQuickAdd}
            className="flex flex-col sm:flex-row sm:items-center gap-2.5"
          >
            <div className="flex items-center gap-2 text-[12px] font-medium text-secondary shrink-0 px-1">
              <Globe className="h-3.5 w-3.5 text-muted" strokeWidth={1.6} />
              <span>Quick-add URL</span>
            </div>
            <div className="flex-1 min-w-0">
              <Input
                type="text"
                inputMode="url"
                placeholder="https://status.example.com"
                aria-label="Quick-add monitor URL"
                value={quickUrl}
                error={Boolean(quickError)}
                onChange={(e) => {
                  setQuickUrl(e.target.value);
                  if (quickError) setQuickError(null);
                }}
                className="h-8 font-mono text-[12.5px]"
              />
            </div>
            <Button
              type="submit"
              variant="secondary"
              size="sm"
              loading={quickSubmitting}
              className="shrink-0"
            >
              <Plus className="h-3.5 w-3.5" strokeWidth={1.7} />
              Add HTTP check
            </Button>
          </form>
          {quickError && (
            <p
              role="alert"
              className="mt-1.5 px-1 text-[11.5px] font-medium text-[var(--status-down)]"
            >
              {quickError}
            </p>
          )}
        </Surface>
      )}

      {/* Services section with UnderlineTabs */}
      {!showOnboarding && (
        <section className="space-y-4">
          <UnderlineTabs
            title="My Services"
            items={tabs}
            value={tab}
            onChange={setTab}
            ariaLabel="Overview views"
            right={
              <Link
                href="/monitors"
                className="inline-flex items-center gap-1 text-xs font-medium text-secondary hover:text-ink transition-colors"
              >
                Manage all
                <ArrowUpRight className="h-3.5 w-3.5" strokeWidth={1.6} />
              </Link>
            }
          />

          {loading ? (
            tab === "board" ? (
              <CardGridSkeleton count={6} />
            ) : (
              <TableRowsSkeleton rows={5} />
            )
          ) : tab === "board" ? (
            monitors.length === 0 ? (
              <EmptyState
                icon={<Activity className="h-5 w-5" strokeWidth={1.5} />}
                title="No monitors configured yet"
                description="Once monitors are added to this workspace, their live health and response times appear here."
              />
            ) : (
              <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-4 animate-panel-in">
                {monitors.slice(0, 12).map((m) => (
                  <Link
                    key={m.id}
                    href={`/monitors/${m.id}`}
                    className="group block rounded-2xl focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--ring)]"
                  >
                    <Surface
                      as="article"
                      interactive
                      padding="sm"
                      className="flex h-full flex-col justify-between"
                    >
                      <div>
                        <div className="flex items-center justify-between gap-2">
                          <span className="font-mono text-[10.5px] uppercase tracking-wider text-muted">
                            {MONITOR_TYPE_LABELS[m.type]}
                          </span>
                          <StatusPill status={m.status} />
                        </div>
                        <div className="mt-3 text-[15px] font-semibold tracking-tight text-ink truncate">
                          {m.name}
                        </div>
                        <div className="mt-0.5 font-mono text-[11.5px] text-muted truncate">
                          {m.target}
                        </div>
                        <div className="mt-4 flex items-baseline justify-between gap-2">
                          <span className="font-mono text-[22px] font-semibold tracking-tight text-ink tabular-nums leading-none">
                            {formatLatency(m.last_latency_ms)}
                          </span>
                          <span className="font-mono text-xs font-medium text-secondary tabular-nums">
                            {formatUptime(m.uptime_24h ?? m.uptime_30d, 2)}
                          </span>
                        </div>
                      </div>

                      <div className="mt-4 flex items-center justify-between border-t border-border/80 pt-3 text-[11px] text-muted">
                        <span className="font-mono tabular-nums">
                          {formatRelativeTime(m.last_checked_at)}
                        </span>
                        <span className="inline-flex items-center gap-1 text-secondary group-hover:text-ink transition-colors">
                          Inspect
                          <ArrowUpRight className="h-3 w-3 transition-transform group-hover:translate-x-0.5 group-hover:-translate-y-0.5" />
                        </span>
                      </div>
                    </Surface>
                  </Link>
                ))}
              </div>
            )
          ) : tab === "list" ? (
            monitors.length === 0 ? (
              <EmptyState
                icon={<Activity className="h-5 w-5" strokeWidth={1.5} />}
                title="No monitors configured yet"
                description="Services will appear here as soon as monitoring is configured."
              />
            ) : (
              <Surface className="animate-panel-in divide-y divide-border overflow-hidden">
                {monitors.slice(0, 12).map((m) => (
                  <Link
                    key={m.id}
                    href={`/monitors/${m.id}`}
                    className="flex items-center gap-3 px-4 py-3.5 hover:bg-subtle/60 transition-colors group"
                  >
                    <StatusDot status={m.status} size="sm" />
                    <div className="min-w-0 flex-1">
                      <div className="flex items-center gap-2">
                        <span className="truncate text-[13.5px] font-medium text-ink">
                          {m.name}
                        </span>
                        <span className="hidden sm:inline-flex rounded-md border border-border bg-subtle px-1.5 py-0 font-mono text-[10px] uppercase text-muted">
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
              </Surface>
            )
          ) : tab === "slowest" ? (
            <Surface className="animate-panel-in divide-y divide-border overflow-hidden">
              {(overview?.slowest_monitors ?? []).length === 0 ? (
                <div className="px-4 py-10 text-center text-xs text-muted">
                  No latency samples recorded yet.
                </div>
              ) : (
                (overview?.slowest_monitors ?? []).slice(0, 8).map((m) => (
                  <Link
                    key={m.id}
                    href={`/monitors/${m.id}`}
                    className="flex items-center justify-between gap-3 px-4 py-3.5 hover:bg-subtle/60 transition-colors"
                  >
                    <div className="flex items-center gap-2.5 min-w-0">
                      <StatusDot status={m.status} size="sm" pulse={false} />
                      <div className="min-w-0">
                        <div className="truncate text-[13.5px] font-medium text-ink">
                          {m.name}
                        </div>
                        <div className="truncate font-mono text-[11px] text-muted">
                          {m.target}
                        </div>
                      </div>
                    </div>
                    <span className="font-mono text-sm font-medium tabular-nums text-ink shrink-0">
                      {formatLatency(m.last_latency_ms)}
                    </span>
                  </Link>
                ))
              )}
            </Surface>
          ) : (
            <Surface className="animate-panel-in divide-y divide-border overflow-hidden">
              {(overview?.recent_incidents ?? []).length === 0 ? (
                <div className="flex flex-col items-center gap-1.5 px-4 py-12 text-center">
                  <Clock className="h-5 w-5 text-muted" strokeWidth={1.5} />
                  <p className="text-[13px] text-muted">
                    No recent incidents recorded.
                  </p>
                </div>
              ) : (
                (overview?.recent_incidents ?? []).slice(0, 8).map((inc) => (
                  <Link
                    key={inc.id}
                    href={`/incidents?id=${inc.id}`}
                    className="flex items-center justify-between gap-4 px-4 py-3.5 hover:bg-subtle/60 transition-colors"
                  >
                    <div className="min-w-0">
                      <div className="truncate text-[13.5px] font-medium text-ink">
                        {inc.title}
                      </div>
                      <div className="mt-0.5 text-[11.5px] text-muted">
                        {inc.monitor_name || "Manual"}
                      </div>
                    </div>
                    <div className="flex items-center gap-3 shrink-0">
                      <span className="font-mono text-[11px] text-muted tabular-nums">
                        {formatRelativeTime(inc.started_at)}
                      </span>
                      <StatusPill
                        status={
                          inc.status === "resolved"
                            ? "up"
                            : inc.status === "monitoring"
                              ? "maintenance"
                              : "down"
                        }
                        label={INCIDENT_STATUS_META[inc.status].label}
                        pulse={false}
                      />
                    </div>
                  </Link>
                ))
              )}
            </Surface>
          )}
        </section>
      )}

      <MonitorDrawer
        open={drawerOpen}
        onClose={() => setDrawerOpen(false)}
        onSaved={() => loadData(true)}
      />
    </div>
  );
}

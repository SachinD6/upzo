"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { useTheme } from "next-themes";
import {
  AlertTriangle,
  ArrowRight,
  ArrowUpRight,
  Bell,
  CalendarClock,
  CheckCircle2,
  ChevronDown,
  ChevronRight,
  Clock,
  Lock,
  Mail,
  Moon,
  Rss,
  Sun,
  Webhook,
} from "lucide-react";
import { api, ApiError } from "@/lib/api";
import {
  buildApiUrl,
  cn,
  formatDateTime,
  formatLatency,
  formatRelativeTime,
  formatUptime,
} from "@/lib/utils";
import {
  INCIDENT_SEVERITY_META,
  INCIDENT_STATUS_META,
  OVERALL_STATUS_META,
} from "@/lib/status";
import { BrandMark } from "@/components/brand-mark";
import { Surface } from "@/components/ui/surface";
import { SegmentedControl } from "@/components/ui/tabs";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { StatusDot, StatusPill } from "@/components/ui/status-dot";
import { UptimeBars } from "@/components/ui/uptime-bars";
import { Modal } from "@/components/ui/modal";
import { Field, Input } from "@/components/ui/input";
import { CopyButton } from "@/components/ui/copy-button";
import { Skeleton } from "@/components/ui/skeleton";
import { ErrorState } from "@/components/ui/error-state";
import { useToast } from "@/components/ui/toast";
import type { PublicStatusPayload } from "@/lib/types";

type SubscribeMode = "email" | "webhook";
type ScopedTheme = "light" | "dark";

export function PublicStatusView({ slug }: { slug: string }) {
  const toast = useToast();
  const { resolvedTheme } = useTheme();
  const etagRef = useRef<string | null>(null);
  const storageKey = `upzo-status-theme:${slug}`;

  const [data, setData] = useState<PublicStatusPayload | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [historyOpen, setHistoryOpen] = useState(false);
  const [locked, setLocked] = useState(false);
  const [unlockPassword, setUnlockPassword] = useState("");
  const [unlockError, setUnlockError] = useState<string | null>(null);
  const [unlocking, setUnlocking] = useState(false);
  const [visitorTheme, setVisitorTheme] = useState<ScopedTheme | null>(null);
  const [mounted, setMounted] = useState(false);

  // Subscribe modal
  const [subOpen, setSubOpen] = useState(false);
  const [subType, setSubType] = useState<SubscribeMode>("email");
  const [subTarget, setSubTarget] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [subError, setSubError] = useState<string | null>(null);

  useEffect(() => {
    setMounted(true);
    try {
      const saved = window.localStorage.getItem(storageKey);
      if (saved === "light" || saved === "dark") {
        setVisitorTheme(saved);
      } else {
        setVisitorTheme(null);
      }
    } catch {
      setVisitorTheme(null);
    }
  }, [storageKey]);

  const pageTheme = data?.page?.theme;
  const effectiveTheme: ScopedTheme =
    visitorTheme ??
    (pageTheme === "light" || pageTheme === "dark"
      ? pageTheme
      : resolvedTheme === "dark"
        ? "dark"
        : "light");

  const toggleScopedTheme = () => {
    const next: ScopedTheme = effectiveTheme === "dark" ? "light" : "dark";
    setVisitorTheme(next);
    try {
      window.localStorage.setItem(storageKey, next);
    } catch {
      // Ignore storage quota/access errors
    }
  };

  const renderScopedThemeToggle = () => (
    <button
      type="button"
      onClick={toggleScopedTheme}
      aria-label={
        mounted && effectiveTheme === "dark"
          ? "Switch to light theme"
          : "Switch to dark theme"
      }
      title={mounted && effectiveTheme === "dark" ? "Light mode" : "Dark mode"}
      className="inline-flex h-8 w-8 items-center justify-center rounded-lg border border-border bg-surface text-secondary hover:text-ink hover:bg-subtle transition-colors cursor-pointer"
    >
      {mounted ? (
        effectiveTheme === "dark" ? (
          <Sun className="h-3.5 w-3.5" strokeWidth={1.6} />
        ) : (
          <Moon className="h-3.5 w-3.5" strokeWidth={1.6} />
        )
      ) : (
        <span className="h-3.5 w-3.5" />
      )}
    </button>
  );

  const scopeThemeClass = mounted ? effectiveTheme : undefined;
  const scopeThemeStyle = mounted
    ? ({ colorScheme: effectiveTheme } as React.CSSProperties)
    : undefined;

  const fetchStatus = useCallback(
    async (initial = false) => {
      if (initial) setLoading(true);
      try {
        const res = await api.getPublicStatus(slug, etagRef.current);
        if (res.etag) etagRef.current = res.etag;
        if (
          res.data &&
          "requires_password" in res.data &&
          Boolean(
            (res.data as { requires_password?: boolean }).requires_password,
          )
        ) {
          setLocked(true);
          setError(null);
          return;
        }
        if (!res.notModified && res.data) {
          setData(res.data);
        }
        setError(null);
        setLocked(false);
      } catch (err) {
        if (err instanceof ApiError && err.status === 401) {
          setLocked(true);
          setError(null);
        } else if (initial) {
          setError(
            err instanceof Error
              ? err.message
              : "Status page could not be loaded.",
          );
        }
      } finally {
        if (initial) setLoading(false);
      }
    },
    [slug],
  );

  useEffect(() => {
    etagRef.current = null;
    fetchStatus(true);
  }, [fetchStatus]);

  useEffect(() => {
    if (locked) return;
    const interval = setInterval(() => fetchStatus(false), 30000);
    return () => clearInterval(interval);
  }, [fetchStatus, locked]);

  const handleSubscribe = async (e: React.FormEvent) => {
    e.preventDefault();
    setSubError(null);
    if (!subTarget.trim()) {
      setSubError(
        subType === "email"
          ? "Enter a valid email address."
          : "Enter a webhook endpoint URL.",
      );
      return;
    }
    setSubmitting(true);
    try {
      const res = await api.subscribeStatusPage(slug, {
        type: subType,
        target: subTarget.trim(),
      });
      if (res.verification === "email_sent") {
        toast.success(
          "Check your email",
          `Confirmation link sent to ${subTarget.trim()}`,
        );
      } else if (res.verification === "webhook_verified") {
        toast.success(
          "Webhook verified",
          "Endpoint confirmed and subscribed to incident updates",
        );
      } else {
        toast.success("Already subscribed", subTarget.trim());
      }
      setSubTarget("");
      setSubOpen(false);
    } catch (err) {
      setSubError(
        err instanceof Error ? err.message : "Subscription failed.",
      );
    } finally {
      setSubmitting(false);
    }
  };

  const handleUnlock = async (e: React.FormEvent) => {
    e.preventDefault();
    setUnlockError(null);
    if (!unlockPassword) {
      setUnlockError("Enter the status page password.");
      return;
    }
    setUnlocking(true);
    try {
      await api.unlockStatusPage(slug, unlockPassword);
      setUnlockPassword("");
      setLocked(false);
      etagRef.current = null;
      await fetchStatus(true);
    } catch (err) {
      setUnlockError(
        err instanceof Error ? err.message : "Unable to unlock status page.",
      );
    } finally {
      setUnlocking(false);
    }
  };

  const rssUrl =
    typeof window !== "undefined"
      ? `${window.location.origin}${buildApiUrl(`/api/v1/public/status/${slug}/rss.xml`)}`
      : buildApiUrl(`/api/v1/public/status/${slug}/rss.xml`);

  if (loading) {
    return (
      <div
        className={cn("min-h-dvh bg-shell", scopeThemeClass)}
        style={scopeThemeStyle}
      >
        <div className="border-b border-border bg-surface/85">
          <div className="mx-auto flex w-full max-w-[880px] items-center justify-between px-5 py-4">
            <div className="flex items-center gap-3">
              <Skeleton className="h-8 w-8 rounded-lg" />
              <div className="space-y-1.5">
                <Skeleton className="h-4 w-36" />
                <Skeleton className="h-3 w-52" />
              </div>
            </div>
            <Skeleton className="h-8 w-28 rounded-lg" />
          </div>
        </div>
        <div className="mx-auto max-w-[880px] px-5 py-8 space-y-6">
          <Skeleton className="h-24 w-full rounded-2xl" />
          <Skeleton className="h-64 w-full rounded-2xl" />
          <Skeleton className="h-44 w-full rounded-2xl" />
        </div>
      </div>
    );
  }

  if (locked) {
    return (
      <div
        className={cn(
          "relative min-h-dvh bg-shell flex flex-col overflow-hidden",
          scopeThemeClass,
        )}
        style={scopeThemeStyle}
      >
        <div
          aria-hidden="true"
          className="pointer-events-none absolute inset-x-0 top-0 h-[340px] upzo-grid-bg opacity-65"
        />
        <header className="relative z-10 mx-auto flex w-full max-w-5xl items-center justify-between px-6 py-5">
          <div className="inline-flex items-center gap-2.5 text-[15px] font-semibold tracking-[-0.02em] text-ink">
            <BrandMark size={22} />
            <span>{data?.page?.title || "Upzo Status"}</span>
          </div>
          {renderScopedThemeToggle()}
        </header>

        <main className="relative z-10 flex flex-1 items-center justify-center px-4 pb-16 pt-4">
          <div className="w-full max-w-[400px] rounded-2xl border border-border bg-surface p-8 shadow-[var(--shadow-lg)] space-y-6 animate-fade-in">
            <div className="space-y-3">
              <div className="flex h-10 w-10 items-center justify-center rounded-xl border border-border bg-subtle text-ink shadow-[var(--shadow-xs)]">
                <Lock className="h-5 w-5" strokeWidth={1.6} />
              </div>
              <div>
                <h1 className="text-[20px] font-semibold tracking-[-0.025em] text-ink leading-tight">
                  Protected status page
                </h1>
                <p className="mt-1 text-[13px] text-secondary leading-5">
                  Enter the access password to view live system availability and
                  incident history.
                </p>
              </div>
            </div>

            <form onSubmit={handleUnlock} className="space-y-4" noValidate>
              <Field label="Access password" required>
                <Input
                  type="password"
                  autoComplete="current-password"
                  placeholder="Enter status page password"
                  value={unlockPassword}
                  onChange={(e) => setUnlockPassword(e.target.value)}
                  autoFocus
                />
              </Field>

              {unlockError && (
                <div
                  role="alert"
                  className="rounded-xl border border-[var(--status-down-border)] bg-[var(--status-down-soft)] px-3.5 py-2.5 text-xs font-medium text-[var(--status-down)]"
                >
                  {unlockError}
                </div>
              )}

              <Button
                type="submit"
                variant="primary"
                size="md"
                loading={unlocking}
                className="w-full"
              >
                Unlock status page
                <ArrowRight className="h-3.5 w-3.5" strokeWidth={1.7} />
              </Button>
            </form>
          </div>
        </main>
      </div>
    );
  }

  if (error || !data) {
    return (
      <div
        className={cn("min-h-dvh bg-shell flex flex-col", scopeThemeClass)}
        style={scopeThemeStyle}
      >
        <header className="border-b border-border bg-surface/85 backdrop-blur-md">
          <div className="mx-auto flex w-full max-w-[880px] items-center justify-between px-5 py-4">
            <div className="flex items-center gap-2.5 text-[15px] font-semibold tracking-[-0.02em] text-ink">
              <BrandMark size={22} />
              <span>Upzo Status</span>
            </div>
            {renderScopedThemeToggle()}
          </div>
        </header>
        <main className="mx-auto w-full max-w-[880px] flex-1 px-5 py-12">
          <ErrorState
            variant="card"
            title="Status page unavailable"
            message={error ?? "This status page could not be found."}
            onRetry={() => fetchStatus(true)}
          />
        </main>
      </div>
    );
  }

  const overall =
    OVERALL_STATUS_META[data.overall_status] ?? OVERALL_STATUS_META.operational;
  const accentColor = /^#[0-9a-fA-F]{6}$/.test(data.page.accent_color ?? "")
    ? data.page.accent_color
    : null;
  const accentStyle = accentColor
    ? ({
        "--status-up": accentColor,
        "--status-up-soft": `${accentColor}1f`,
        "--status-up-border": `${accentColor}47`,
      } as React.CSSProperties)
    : undefined;

  const overallDotStatus =
    data.overall_status === "operational"
      ? "up"
      : data.overall_status === "degraded"
        ? "degraded"
        : data.overall_status === "maintenance"
          ? "maintenance"
          : "down";

  const totalServices = (data.groups ?? []).reduce(
    (sum, g) => sum + (g.items?.length ?? 0),
    0,
  );

  return (
    <div
      className={cn(
        "relative min-h-dvh bg-shell flex flex-col",
        scopeThemeClass,
      )}
      style={{ ...scopeThemeStyle, ...accentStyle }}
    >
      <div
        aria-hidden="true"
        className="pointer-events-none absolute inset-x-0 top-0 h-[260px] upzo-grid-bg opacity-45"
      />

      {/* Sticky Brand Header */}
      <header className="sticky top-0 z-20 border-b border-border/90 bg-surface/85 backdrop-blur-md">
        <div className="mx-auto flex w-full max-w-[880px] items-center justify-between gap-4 px-5 py-4">
          <div className="flex items-center gap-3 min-w-0">
            {data.page.logo_url ? (
              // eslint-disable-next-line @next/next/no-img-element
              <img
                src={data.page.logo_url}
                alt={data.page.title}
                className="h-8 w-8 rounded-lg border border-border bg-surface p-1 object-contain shrink-0 shadow-[var(--shadow-xs)]"
              />
            ) : (
              <BrandMark size={26} />
            )}
            <div className="min-w-0">
              <h1 className="text-[16px] font-semibold tracking-[-0.02em] text-ink truncate leading-5">
                {data.page.title}
              </h1>
              {data.page.description && (
                <p className="mt-0.5 text-[12.5px] text-secondary truncate leading-4">
                  {data.page.description}
                </p>
              )}
            </div>
          </div>

          <div className="flex items-center gap-2 shrink-0">
            <Button
              variant="outline"
              size="sm"
              onClick={() => {
                setSubError(null);
                setSubOpen(true);
              }}
            >
              <Bell className="h-3.5 w-3.5" strokeWidth={1.6} />
              Subscribe
            </Button>
            {renderScopedThemeToggle()}
          </div>
        </div>
      </header>

      <main className="relative z-10 mx-auto w-full max-w-[880px] flex-1 px-5 py-8 space-y-6">
        {/* Overall Status Hero Banner */}
        <Surface className="overflow-hidden">
          <div
            className={cn(
              "flex flex-col sm:flex-row sm:items-center justify-between gap-4 px-6 py-5 border-b",
              overall.bgColor,
              overall.borderColor,
            )}
          >
            <div className="flex items-start gap-3.5">
              <span className="mt-1 flex h-6 w-6 shrink-0 items-center justify-center rounded-full bg-surface/90 border border-border shadow-[var(--shadow-xs)]">
                <StatusDot
                  status={overallDotStatus}
                  size="sm"
                  pulse={data.overall_status !== "maintenance"}
                />
              </span>
              <div>
                <h2
                  className={cn(
                    "text-[19px] font-semibold tracking-[-0.025em] leading-6",
                    overall.textColor,
                  )}
                >
                  {data.overall_label || overall.label}
                </h2>
                <p className="mt-1 text-[13px] text-secondary leading-5">
                  {overall.description}
                </p>
              </div>
            </div>

            <div className="flex flex-wrap sm:flex-col items-center sm:items-end gap-1.5 shrink-0">
              <span className="inline-flex items-center gap-1.5 rounded-full border border-border bg-surface/90 px-2.5 py-1 font-mono text-[11px] tabular-nums text-secondary shadow-[var(--shadow-xs)]">
                <Clock className="h-3 w-3" strokeWidth={1.6} />
                Updated {formatRelativeTime(data.cached_at)}
              </span>
              {data.stale && (
                <Badge variant="degraded">Serving cached snapshot</Badge>
              )}
            </div>
          </div>

          <div className="flex flex-wrap items-center justify-between gap-2 bg-surface px-6 py-2.5 text-[12px] text-muted">
            <span>
              Monitoring{" "}
              <span className="font-mono font-medium text-ink tabular-nums">
                {totalServices}
              </span>{" "}
              {totalServices === 1 ? "component" : "components"} across{" "}
              <span className="font-mono font-medium text-ink tabular-nums">
                {data.groups?.length ?? 0}
              </span>{" "}
              {(data.groups?.length ?? 0) === 1 ? "group" : "groups"}
            </span>
            <span className="font-mono text-[11px]">
              Auto-refreshes every 30s
            </span>
          </div>
        </Surface>

        {/* Active Incidents */}
        {(data.active_incidents ?? []).length > 0 && (
          <section className="space-y-3">
            <div className="flex items-center gap-2 px-0.5">
              <h3 className="text-[11.5px] font-semibold uppercase tracking-[0.06em] text-muted">
                Active incidents
              </h3>
              <Badge variant="down">{data.active_incidents.length}</Badge>
            </div>

            <div className="space-y-3">
              {data.active_incidents.map((inc) => {
                const meta = INCIDENT_STATUS_META[inc.status];
                const sev = INCIDENT_SEVERITY_META[inc.severity];
                return (
                  <Surface
                    key={inc.id}
                    as="article"
                    className="overflow-hidden border-[var(--status-down-border)]"
                  >
                    <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[var(--status-down-border)] bg-[var(--status-down-soft)] px-5 py-3.5">
                      <div className="flex items-center gap-2.5 min-w-0">
                        <AlertTriangle
                          className="h-4 w-4 text-[var(--status-down)] shrink-0"
                          strokeWidth={1.75}
                        />
                        <h4 className="text-[14px] font-semibold tracking-[-0.015em] text-ink truncate">
                          {inc.title}
                        </h4>
                      </div>
                      <div className="flex items-center gap-1.5 shrink-0">
                        {sev && (
                          <Badge
                            variant={
                              inc.severity === "minor" ? "degraded" : "down"
                            }
                          >
                            {sev.label}
                          </Badge>
                        )}
                        <Badge
                          variant={
                            inc.status === "monitoring"
                              ? "maintenance"
                              : inc.status === "identified"
                                ? "degraded"
                                : "down"
                          }
                        >
                          {meta.label}
                        </Badge>
                      </div>
                    </div>

                    <div className="px-5 py-4 space-y-4">
                      <div className="flex flex-wrap items-baseline justify-between gap-2">
                        {inc.summary && (
                          <p className="text-[13px] text-secondary leading-5">
                            {inc.summary}
                          </p>
                        )}
                        <span className="font-mono text-[11px] text-muted tabular-nums">
                          Started {formatDateTime(inc.started_at)}
                        </span>
                      </div>

                      {(inc.updates ?? []).length > 0 && (
                        <ol className="space-y-3.5 border-l border-border pl-4 ml-1.5">
                          {(inc.updates ?? []).map((u) => {
                            const um = INCIDENT_STATUS_META[u.status];
                            return (
                              <li key={u.id} className="relative">
                                <span
                                  className={cn(
                                    "absolute -left-[21px] top-1.5 h-2.5 w-2.5 rounded-full ring-4 ring-surface",
                                    um.dotColor,
                                  )}
                                />
                                <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
                                  <span
                                    className={cn(
                                      "font-semibold",
                                      um.textColor,
                                    )}
                                  >
                                    {um.label}
                                  </span>
                                  <span className="font-mono text-[11px] text-muted tabular-nums">
                                    {formatDateTime(u.created_at)}
                                  </span>
                                </div>
                                <p className="mt-1 text-[13px] text-ink leading-5">
                                  {u.message}
                                </p>
                              </li>
                            );
                          })}
                        </ol>
                      )}
                    </div>
                  </Surface>
                );
              })}
            </div>
          </section>
        )}

        {/* Scheduled Maintenance */}
        {(data.maintenance ?? []).length > 0 && (
          <section className="space-y-3">
            <div className="flex items-center gap-2 px-0.5">
              <h3 className="text-[11.5px] font-semibold uppercase tracking-[0.06em] text-muted">
                Scheduled maintenance
              </h3>
              <Badge variant="maintenance">{data.maintenance.length}</Badge>
            </div>

            <div className="space-y-2.5">
              {data.maintenance.map((w) => (
                <Surface
                  key={w.id}
                  className="border-[var(--status-maintenance-border)] bg-[var(--status-maintenance-soft)]/60 px-5 py-4 space-y-2"
                >
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <div className="flex items-center gap-2.5 text-[14px] font-semibold tracking-[-0.015em] text-ink">
                      <span className="flex h-7 w-7 shrink-0 items-center justify-center rounded-lg border border-[var(--status-maintenance-border)] bg-surface text-[var(--status-maintenance)]">
                        <CalendarClock
                          className="h-3.5 w-3.5"
                          strokeWidth={1.7}
                        />
                      </span>
                      <span>{w.title}</span>
                      {w.active && (
                        <Badge variant="maintenance" dot>
                          In progress
                        </Badge>
                      )}
                    </div>
                    <span className="font-mono text-[11px] text-[var(--status-maintenance)] tabular-nums">
                      {formatDateTime(w.starts_at)} to{" "}
                      {formatDateTime(w.ends_at)}
                    </span>
                  </div>
                  {w.message && (
                    <p className="text-[13px] text-secondary leading-5">
                      {w.message}
                    </p>
                  )}
                </Surface>
              ))}
            </div>
          </section>
        )}

        {/* Component Groups */}
        <section className="space-y-4">
          {(data.groups ?? []).map((group) => (
            <Surface key={group.id} className="overflow-visible">
              <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border px-5 py-3.5">
                <div className="flex items-center gap-2">
                  <h3 className="text-[14px] font-semibold tracking-[-0.015em] text-ink">
                    {group.name}
                  </h3>
                  <span className="rounded-full bg-subtle px-2 py-0.5 font-mono text-[10.5px] text-muted tabular-nums">
                    {group.items?.length ?? 0}
                  </span>
                </div>
                <span className="font-mono text-[11px] text-muted">
                  90-day uptime
                </span>
              </div>

              {(group.items ?? []).length === 0 ? (
                <div className="px-5 py-8 text-center text-xs text-muted">
                  No components assigned to this group yet.
                </div>
              ) : (
                <div className="divide-y divide-border">
                  {(group.items ?? []).map((item) => (
                    <div
                      key={item.monitor_id}
                      className="px-5 py-4 space-y-2.5"
                    >
                      <div className="flex flex-wrap items-center justify-between gap-2">
                        <div className="flex flex-wrap items-center gap-2 min-w-0">
                          <StatusDot
                            status={item.status}
                            size="sm"
                            pulse={item.status === "down"}
                          />
                          <span className="text-[13.5px] font-medium text-ink truncate">
                            {item.display_name}
                          </span>
                          {data.page.show_latency &&
                            item.avg_latency_ms !== undefined &&
                            item.avg_latency_ms > 0 && (
                              <span className="inline-flex items-center rounded-full border border-border bg-subtle px-2 py-0.5 font-mono text-[10.5px] font-medium text-secondary tabular-nums">
                                {formatLatency(item.avg_latency_ms)}
                              </span>
                            )}
                        </div>

                        <div className="flex items-center gap-2.5 shrink-0">
                          <span className="font-mono text-[12.5px] font-medium text-ink tabular-nums">
                            {formatUptime(item.uptime_90d, 3)}
                          </span>
                          <StatusPill status={item.status} pulse={false} />
                        </div>
                      </div>

                      <UptimeBars
                        bars={item.bars}
                        days={90}
                        heightClass="h-8"
                        showLabels={true}
                      />
                    </div>
                  ))}
                </div>
              )}
            </Surface>
          ))}
        </section>

        {/* Collapsible Past Incidents History */}
        <Surface className="overflow-hidden">
          <button
            type="button"
            onClick={() => setHistoryOpen((prev) => !prev)}
            aria-expanded={historyOpen}
            className="flex w-full items-center justify-between px-5 py-4 text-left hover:bg-subtle/45 transition-colors cursor-pointer"
          >
            <div className="flex items-center gap-2.5">
              {historyOpen ? (
                <ChevronDown
                  className="h-4 w-4 text-muted"
                  strokeWidth={1.7}
                />
              ) : (
                <ChevronRight
                  className="h-4 w-4 text-muted"
                  strokeWidth={1.7}
                />
              )}
              <span className="text-[14px] font-semibold tracking-[-0.015em] text-ink">
                Past incidents
              </span>
              <Badge variant="neutral">
                {data.past_incidents?.length ?? 0}
              </Badge>
            </div>
            <span className="text-xs font-medium text-secondary">
              {historyOpen ? "Hide history" : "View history"}
            </span>
          </button>

          {historyOpen && (
            <div className="border-t border-border divide-y divide-border animate-panel-in">
              {(data.past_incidents ?? []).length === 0 ? (
                <div className="flex items-center justify-center gap-2 px-5 py-9 text-[13px] text-secondary">
                  <CheckCircle2
                    className="h-4 w-4 text-[var(--status-up)]"
                    strokeWidth={1.7}
                  />
                  <span>No past incidents reported during this period.</span>
                </div>
              ) : (
                data.past_incidents.map((inc) => (
                  <div key={inc.id} className="px-5 py-4 space-y-2.5">
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="text-[13.5px] font-semibold text-ink">
                          {inc.title}
                        </span>
                        <Badge variant="up" dot>
                          Resolved
                        </Badge>
                      </div>
                      <span className="font-mono text-[11px] text-muted tabular-nums">
                        {formatDateTime(inc.started_at)}
                      </span>
                    </div>
                    {inc.summary && (
                      <p className="text-[13px] text-secondary leading-5">
                        {inc.summary}
                      </p>
                    )}
                    {(inc.updates ?? []).length > 0 && (
                      <ol className="space-y-2 border-l border-border pl-3.5 ml-1 pt-1">
                        {(inc.updates ?? []).map((u) => {
                          const um = INCIDENT_STATUS_META[u.status];
                          return (
                            <li key={u.id} className="text-xs">
                              <div className="flex flex-wrap items-center gap-2">
                                <span
                                  className={cn("font-semibold", um.textColor)}
                                >
                                  {um.label}
                                </span>
                                <span className="font-mono text-[11px] text-muted tabular-nums">
                                  {formatDateTime(u.created_at)}
                                </span>
                              </div>
                              <p className="mt-0.5 text-secondary leading-5">
                                {u.message}
                              </p>
                            </li>
                          );
                        })}
                      </ol>
                    )}
                  </div>
                ))
              )}
            </div>
          )}
        </Surface>
      </main>

      {/* Calm Footer */}
      <footer className="relative z-10 border-t border-border/80 bg-surface/60 mt-10">
        <div className="mx-auto flex w-full max-w-[880px] flex-wrap items-center justify-between gap-3 px-5 py-5 text-xs text-muted">
          <div className="flex items-center gap-2">
            <BrandMark size={16} />
            <span>Powered by Upzo</span>
          </div>
          <div className="flex items-center gap-4">
            <a
              href={rssUrl}
              target="_blank"
              rel="noreferrer"
              className="inline-flex items-center gap-1.5 font-medium text-secondary hover:text-ink transition-colors"
            >
              <Rss className="h-3.5 w-3.5" strokeWidth={1.6} />
              RSS feed
              <ArrowUpRight className="h-3 w-3" strokeWidth={1.6} />
            </a>
          </div>
        </div>
      </footer>

      {/* Refined Subscribe Modal */}
      <Modal
        open={subOpen}
        onClose={() => setSubOpen(false)}
        title="Subscribe to updates"
        description={`Receive automated notifications whenever ${data.page.title} publishes an incident update.`}
      >
        <div className="space-y-5">
          <SegmentedControl<SubscribeMode>
            ariaLabel="Subscription delivery channel"
            value={subType}
            onChange={(next) => {
              setSubType(next);
              setSubTarget("");
              setSubError(null);
            }}
            size="md"
            fullWidth
            options={[
              {
                id: "email",
                label: "Email",
                icon: <Mail className="h-3.5 w-3.5" strokeWidth={1.6} />,
              },
              {
                id: "webhook",
                label: "Webhook",
                icon: <Webhook className="h-3.5 w-3.5" strokeWidth={1.6} />,
              },
            ]}
          />

          <form onSubmit={handleSubscribe} className="space-y-3.5" noValidate>
            <Field
              label={subType === "email" ? "Email address" : "Webhook endpoint"}
              hint={
                subType === "email"
                  ? "Double opt-in confirmation"
                  : "HTTPS POST JSON"
              }
              required
            >
              <Input
                type={subType === "email" ? "email" : "url"}
                placeholder={
                  subType === "email"
                    ? "you@company.com"
                    : "https://hooks.example.com/status"
                }
                value={subTarget}
                onChange={(e) => setSubTarget(e.target.value)}
                autoFocus
              />
            </Field>

            {subError && (
              <div
                role="alert"
                className="rounded-xl border border-[var(--status-down-border)] bg-[var(--status-down-soft)] px-3 py-2 text-xs font-medium text-[var(--status-down)]"
              >
                {subError}
              </div>
            )}

            <Button
              type="submit"
              variant="primary"
              size="md"
              loading={submitting}
              className="w-full"
            >
              {subType === "email"
                ? "Subscribe via email"
                : "Register webhook"}
            </Button>
          </form>

          <div className="rounded-xl border border-border bg-subtle/45 p-3.5 space-y-2">
            <div className="flex items-center justify-between gap-2">
              <div className="flex items-center gap-2 text-xs font-medium text-ink">
                <Rss
                  className="h-3.5 w-3.5 text-secondary"
                  strokeWidth={1.6}
                />
                <span>RSS syndication feed</span>
              </div>
              <CopyButton value={rssUrl} label="Copy RSS" size="xs" />
            </div>
            <div className="truncate rounded-lg border border-border bg-surface px-2.5 py-1.5 font-mono text-[11px] text-secondary">
              {rssUrl}
            </div>
          </div>
        </div>
      </Modal>
    </div>
  );
}

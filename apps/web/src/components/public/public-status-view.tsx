"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { useTheme } from "next-themes";
import {
  AlertTriangle,
  Bell,
  CalendarClock,
  CheckCircle2,
  ChevronDown,
  ChevronRight,
  Clock,
  Rss,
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
  INCIDENT_STATUS_META,
  OVERALL_STATUS_META,
} from "@/lib/status";
import { BrandMark } from "@/components/brand-mark";
import { ThemeToggle } from "@/components/theme-toggle";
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

export function PublicStatusView({ slug }: { slug: string }) {
  const toast = useToast();
  const { setTheme } = useTheme();
  const etagRef = useRef<string | null>(null);

  const [data, setData] = useState<PublicStatusPayload | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [historyOpen, setHistoryOpen] = useState(false);
  const [locked, setLocked] = useState(false);
  const [unlockPassword, setUnlockPassword] = useState("");
  const [unlockError, setUnlockError] = useState<string | null>(null);
  const [unlocking, setUnlocking] = useState(false);

  // Subscribe modal
  const [subOpen, setSubOpen] = useState(false);
  const [subType, setSubType] = useState<"email" | "webhook">("email");
  const [subTarget, setSubTarget] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [subError, setSubError] = useState<string | null>(null);

  const fetchStatus = useCallback(
    async (initial = false) => {
      if (initial) setLoading(true);
      try {
        const res = await api.getPublicStatus(slug, etagRef.current);
        if (res.etag) etagRef.current = res.etag;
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
    const interval = setInterval(() => fetchStatus(false), 30000);
    return () => clearInterval(interval);
  }, [fetchStatus]);

  useEffect(() => {
    const pageTheme = data?.page?.theme;
    if (pageTheme === "light" || pageTheme === "dark" || pageTheme === "system") {
      setTheme(pageTheme);
    }
  }, [data?.page?.theme, setTheme]);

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
      <div className="min-h-dvh bg-canvas">
        <div className="mx-auto max-w-[880px] px-5 py-10 space-y-6">
          <div className="flex items-center justify-between">
            <Skeleton className="h-7 w-40" />
            <Skeleton className="h-8 w-28" />
          </div>
          <Skeleton className="h-24 w-full rounded-2xl" />
          <Skeleton className="h-64 w-full rounded-2xl" />
          <Skeleton className="h-48 w-full rounded-2xl" />
        </div>
      </div>
    );
  }

  if (locked) {
    return (
      <div className="min-h-dvh bg-canvas flex flex-col">
        <header className="mx-auto flex w-full max-w-[880px] items-center justify-between px-5 py-6">
          <div className="flex items-center gap-2 font-semibold text-sm text-ink">
            <BrandMark size={20} />
            Upzo Status
          </div>
          <ThemeToggle variant="icon" />
        </header>
        <main className="mx-auto w-full max-w-[420px] flex-1 px-5 py-16">
          <div className="rounded-2xl border border-border bg-surface p-6 space-y-4">
            <div className="space-y-1">
              <h1 className="text-base font-semibold tracking-tight text-ink">
                Protected status page
              </h1>
              <p className="text-xs text-secondary leading-5">
                Enter the access password to view this status page.
              </p>
            </div>
            <form onSubmit={handleUnlock} className="space-y-3">
              <Field label="Password" required>
                <Input
                  type="password"
                  autoComplete="current-password"
                  value={unlockPassword}
                  onChange={(e) => setUnlockPassword(e.target.value)}
                  autoFocus
                />
              </Field>
              {unlockError && (
                <p className="text-xs text-[var(--status-down)]">{unlockError}</p>
              )}
              <Button
                type="submit"
                variant="primary"
                size="md"
                loading={unlocking}
                className="w-full"
              >
                Unlock status page
              </Button>
            </form>
          </div>
        </main>
      </div>
    );
  }

  if (error || !data) {
    return (
      <div className="min-h-dvh bg-canvas flex flex-col">
        <header className="mx-auto flex w-full max-w-[880px] items-center justify-between px-5 py-6">
          <div className="flex items-center gap-2 font-semibold text-sm text-ink">
            <BrandMark size={20} />
            Upzo Status
          </div>
          <ThemeToggle variant="icon" />
        </header>
        <main className="mx-auto w-full max-w-[880px] flex-1 px-5 py-12">
          <ErrorState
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

  return (
    <div className="min-h-dvh bg-canvas flex flex-col" style={accentStyle}>
      {/* Header */}
      <header className="border-b border-border bg-surface/80 backdrop-blur-sm">
        <div className="mx-auto flex w-full max-w-[880px] items-center justify-between gap-4 px-5 py-5">
          <div className="flex items-center gap-3 min-w-0">
            {data.page.logo_url ? (
              // eslint-disable-next-line @next/next/no-img-element
              <img
                src={data.page.logo_url}
                alt={data.page.title}
                className="h-7 w-7 rounded-md object-contain shrink-0"
              />
            ) : (
              <BrandMark size={24} />
            )}
            <div className="min-w-0">
              <h1 className="text-base font-semibold tracking-tight text-ink truncate">
                {data.page.title}
              </h1>
              {data.page.description && (
                <p className="text-xs text-secondary truncate">
                  {data.page.description}
                </p>
              )}
            </div>
          </div>

          <div className="flex items-center gap-2 shrink-0">
            <Button
              variant="outline"
              size="sm"
              onClick={() => setSubOpen(true)}
            >
              <Bell className="h-3.5 w-3.5" strokeWidth={1.6} />
              Subscribe
            </Button>
            <ThemeToggle variant="icon" />
          </div>
        </div>
      </header>

      <main className="mx-auto w-full max-w-[880px] flex-1 px-5 py-8 space-y-7">
        {/* Overall status hero strip */}
        <section
          className={cn(
            "flex flex-col sm:flex-row sm:items-center justify-between gap-4 rounded-2xl border px-6 py-5",
            overall.bgColor,
            overall.borderColor,
          )}
        >
          <div className="flex items-start gap-3.5">
            <StatusDot
              status={
                data.overall_status === "operational"
                  ? "up"
                  : data.overall_status === "degraded"
                    ? "degraded"
                    : data.overall_status === "maintenance"
                      ? "maintenance"
                      : "down"
              }
              size="md"
              pulse={data.overall_status !== "maintenance"}
              className="mt-1.5"
            />
            <div>
              <h2
                className={cn(
                  "text-lg font-semibold tracking-tight leading-6",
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

          <div className="flex sm:flex-col items-center sm:items-end gap-1.5 shrink-0">
            <span className="inline-flex items-center gap-1.5 rounded-full border border-border bg-surface/80 px-2.5 py-0.5 font-mono text-[11px] tabular-nums text-secondary">
              <Clock className="h-3 w-3" strokeWidth={1.6} />
              Updated {formatRelativeTime(data.cached_at)}
            </span>
          </div>
        </section>

        {/* Active incidents */}
        {(data.active_incidents ?? []).length > 0 && (
          <section className="space-y-3">
            <h3 className="text-xs font-semibold uppercase tracking-wider text-muted">
              Active incidents
            </h3>
            <div className="space-y-3">
              {data.active_incidents.map((inc) => {
                const meta = INCIDENT_STATUS_META[inc.status];
                return (
                  <article
                    key={inc.id}
                    className="rounded-2xl border border-[var(--status-down-border)] bg-surface overflow-hidden"
                  >
                    <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border bg-[var(--status-down-soft)] px-5 py-3.5">
                      <div className="flex items-center gap-2 min-w-0">
                        <AlertTriangle
                          className="h-4 w-4 text-[var(--status-down)] shrink-0"
                          strokeWidth={1.7}
                        />
                        <h4 className="text-sm font-semibold text-ink truncate">
                          {inc.title}
                        </h4>
                      </div>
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
                    <div className="px-5 py-4 space-y-4">
                      {inc.summary && (
                        <p className="text-[13px] text-secondary leading-5">
                          {inc.summary}
                        </p>
                      )}
                      {(inc.updates ?? []).length > 0 && (
                        <ol className="space-y-3 border-l border-border pl-4 ml-1">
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
                  </article>
                );
              })}
            </div>
          </section>
        )}

        {/* Scheduled Maintenance banners */}
        {(data.maintenance ?? []).length > 0 && (
          <section className="space-y-3">
            <h3 className="text-xs font-semibold uppercase tracking-wider text-muted">
              Scheduled maintenance
            </h3>
            <div className="space-y-2.5">
              {data.maintenance.map((w) => (
                <div
                  key={w.id}
                  className="rounded-xl border border-[var(--status-maintenance-border)] bg-[var(--status-maintenance-soft)] px-5 py-3.5 space-y-1"
                >
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <div className="flex items-center gap-2 text-sm font-semibold text-ink">
                      <CalendarClock
                        className="h-4 w-4 text-[var(--status-maintenance)]"
                        strokeWidth={1.6}
                      />
                      {w.title}
                    </div>
                    <span className="font-mono text-[11px] text-[var(--status-maintenance)] tabular-nums">
                      {formatDateTime(w.starts_at)} → {formatDateTime(w.ends_at)}
                    </span>
                  </div>
                  {w.message && (
                    <p className="text-[13px] text-secondary leading-5">
                      {w.message}
                    </p>
                  )}
                </div>
              ))}
            </div>
          </section>
        )}

        {/* Component Groups */}
        <section className="space-y-5">
          {(data.groups ?? []).map((group) => (
            <div
              key={group.id}
              className="rounded-2xl border border-border bg-surface overflow-visible"
            >
              <div className="border-b border-border px-5 py-3 flex items-center justify-between">
                <h3 className="text-sm font-semibold text-ink">
                  {group.name}
                </h3>
                <span className="font-mono text-[11px] text-muted">
                  90-day uptime
                </span>
              </div>
              <div className="divide-y divide-border">
                {(group.items ?? []).map((item) => (
                  <div key={item.monitor_id} className="px-5 py-4 space-y-2.5">
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <div className="flex items-center gap-2.5 min-w-0">
                        <span className="text-[13px] font-medium text-ink truncate">
                          {item.display_name}
                        </span>
                        {data.page.show_latency &&
                          item.avg_latency_ms !== undefined &&
                          item.avg_latency_ms > 0 && (
                            <span className="font-mono text-[11px] text-muted tabular-nums">
                              {formatLatency(item.avg_latency_ms)}
                            </span>
                          )}
                      </div>
                      <div className="flex items-center gap-2.5">
                        <span className="font-mono text-xs font-medium text-ink tabular-nums">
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
            </div>
          ))}
        </section>

        {/* Collapsible past incidents */}
        <section className="rounded-2xl border border-border bg-surface overflow-hidden">
          <button
            type="button"
            onClick={() => setHistoryOpen((prev) => !prev)}
            className="flex w-full items-center justify-between px-5 py-4 text-left hover:bg-subtle/40 transition-colors cursor-pointer"
          >
            <div className="flex items-center gap-2">
              {historyOpen ? (
                <ChevronDown className="h-4 w-4 text-muted" />
              ) : (
                <ChevronRight className="h-4 w-4 text-muted" />
              )}
              <span className="text-sm font-semibold text-ink">
                Past incidents
              </span>
              <span className="font-mono text-xs text-muted tabular-nums">
                ({data.past_incidents?.length ?? 0})
              </span>
            </div>
            <span className="text-xs text-muted">
              {historyOpen ? "Hide" : "Show"}
            </span>
          </button>

          {historyOpen && (
            <div className="border-t border-border divide-y divide-border">
              {(data.past_incidents ?? []).length === 0 ? (
                <div className="flex items-center justify-center gap-2 px-5 py-8 text-xs text-muted">
                  <CheckCircle2
                    className="h-4 w-4 text-[var(--status-up)]"
                    strokeWidth={1.6}
                  />
                  No past incidents reported in this period.
                </div>
              ) : (
                data.past_incidents.map((inc) => (
                  <div key={inc.id} className="px-5 py-4 space-y-2">
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <span className="text-[13px] font-semibold text-ink">
                        {inc.title}
                      </span>
                      <span className="font-mono text-[11px] text-muted tabular-nums">
                        {formatDateTime(inc.started_at)}
                      </span>
                    </div>
                    {inc.summary && (
                      <p className="text-xs text-secondary leading-5">
                        {inc.summary}
                      </p>
                    )}
                    <Badge variant="up">Resolved</Badge>
                  </div>
                ))
              )}
            </div>
          )}
        </section>
      </main>

      {/* Subtle footer */}
      <footer className="border-t border-border mt-10">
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
              className="inline-flex items-center gap-1 hover:text-ink transition-colors"
            >
              <Rss className="h-3.5 w-3.5" strokeWidth={1.5} />
              RSS feed
            </a>
          </div>
        </div>
      </footer>

      {/* Subscribe modal */}
      <Modal
        open={subOpen}
        onClose={() => setSubOpen(false)}
        title="Subscribe to updates"
        description={`Receive real-time incident alerts for ${data.page.title}.`}
      >
        <div className="space-y-4">
          <div className="inline-flex w-full rounded-lg border border-border bg-subtle p-0.5">
            {(["email", "webhook"] as const).map((mode) => (
              <button
                key={mode}
                type="button"
                onClick={() => {
                  setSubType(mode);
                  setSubTarget("");
                  setSubError(null);
                }}
                className={cn(
                  "flex-1 rounded-md py-1.5 text-xs font-medium capitalize transition-all cursor-pointer",
                  subType === mode
                    ? "bg-surface text-ink shadow-[var(--shadow-xs)]"
                    : "text-secondary hover:text-ink",
                )}
              >
                {mode}
              </button>
            ))}
          </div>

          <form onSubmit={handleSubscribe} className="space-y-3.5">
            <Field
              label={subType === "email" ? "Email address" : "Webhook URL"}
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
              <p className="text-xs text-[var(--status-down)]">{subError}</p>
            )}
            <Button
              type="submit"
              variant="primary"
              size="md"
              loading={submitting}
              className="w-full"
            >
              Subscribe
            </Button>
          </form>

          <div className="border-t border-border pt-3.5 flex items-center justify-between gap-3">
            <div className="flex items-center gap-2 text-xs text-secondary min-w-0">
              <Rss className="h-3.5 w-3.5 shrink-0" strokeWidth={1.6} />
              <span className="truncate font-mono text-[11px]">{rssUrl}</span>
            </div>
            <CopyButton value={rssUrl} label="Copy RSS" />
          </div>
        </div>
      </Modal>
    </div>
  );
}

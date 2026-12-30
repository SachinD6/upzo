"use client";

import { Suspense, useCallback, useEffect, useMemo, useState } from "react";
import { useSearchParams } from "next/navigation";
import {
  AlertCircle,
  Bell,
  CheckCircle2,
  Hash,
  Mail,
  MessageSquare,
  Pencil,
  Plus,
  Send,
  ShieldAlert,
  Siren,
  Trash2,
  Webhook,
} from "lucide-react";
import { api } from "@/lib/api";
import { CHANNEL_TYPE_META } from "@/lib/status";
import { cn } from "@/lib/utils";
import { PageHeader } from "@/components/ui/page-header";
import { Surface } from "@/components/ui/surface";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { CardGridSkeleton } from "@/components/ui/skeleton";
import { EmptyState } from "@/components/ui/empty-state";
import { ErrorState } from "@/components/ui/error-state";
import { ChannelDrawer } from "@/components/channels/channel-drawer";
import { useToast } from "@/components/ui/toast";
import { useAuth } from "@/components/providers";
import { canMutate } from "@/lib/roles";
import type { ChannelType, NotificationChannel } from "@/lib/types";

const REDACTED_PLACEHOLDER = "••••••••";

const CHANNEL_ICONS: Record<ChannelType, React.ReactNode> = {
  telegram: <Send className="h-4 w-4" strokeWidth={1.6} />,
  pagerduty: <Siren className="h-4 w-4" strokeWidth={1.6} />,
  opsgenie: <ShieldAlert className="h-4 w-4" strokeWidth={1.6} />,
  discord: <MessageSquare className="h-4 w-4" strokeWidth={1.6} />,
  slack: <Hash className="h-4 w-4" strokeWidth={1.6} />,
  webhook: <Webhook className="h-4 w-4" strokeWidth={1.6} />,
  email: <Mail className="h-4 w-4" strokeWidth={1.6} />,
};

const EVENT_TONE: Record<string, string> = {
  down: "border-[var(--status-down-border)] bg-[var(--status-down-soft)] text-[var(--status-down)]",
  recovered:
    "border-[var(--status-up-border)] bg-[var(--status-up-soft)] text-[var(--status-up)]",
  degraded:
    "border-[var(--status-degraded-border)] bg-[var(--status-degraded-soft)] text-[var(--status-degraded)]",
  tls_expiring:
    "border-[var(--status-maintenance-border)] bg-[var(--status-maintenance-soft)] text-[var(--status-maintenance)]",
  domain_expiring:
    "border-[var(--status-maintenance-border)] bg-[var(--status-maintenance-soft)] text-[var(--status-maintenance)]",
};

function getChannelSubtitle(ch: NotificationChannel): string {
  const provider = CHANNEL_TYPE_META[ch.type]?.label ?? ch.type;
  const cfg = (ch.config ?? {}) as Record<string, unknown>;

  if (ch.type === "telegram" && cfg.chat_id && cfg.chat_id !== REDACTED_PLACEHOLDER) {
    return `${provider} · Chat ${String(cfg.chat_id)}`;
  }
  if (ch.type === "opsgenie") {
    const apiUrl = String(cfg.api_url ?? cfg.url ?? cfg.region ?? "").toLowerCase();
    const region = apiUrl.includes("eu.opsgenie.com") || apiUrl === "eu" ? "EU" : "US";
    return `${provider} · ${region} region`;
  }
  if (ch.type === "email") {
    const to = Array.isArray(cfg.to)
      ? cfg.to.filter(Boolean)
      : typeof cfg.to === "string" && cfg.to.trim()
        ? cfg.to.split(",").map((s) => s.trim()).filter(Boolean)
        : [];
    if (to.length === 1) return `${provider} · ${String(to[0])}`;
    if (to.length > 1) return `${provider} · ${to.length} recipients`;
  }
  if (ch.type === "pagerduty") {
    return `${provider} · Events API v2`;
  }
  if (ch.type === "webhook") {
    return `${provider} · HMAC JSON`;
  }
  return provider;
}

interface TestFeedback {
  ok: boolean;
  message: string;
}

function ChannelsPageContent() {
  const searchParams = useSearchParams();
  const toast = useToast();
  const { user } = useAuth();
  const writable = canMutate(user?.role);

  const [channels, setChannels] = useState<NotificationChannel[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [editing, setEditing] = useState<NotificationChannel | null>(null);
  const [testingId, setTestingId] = useState<string | null>(null);
  const [testFeedback, setTestFeedback] = useState<Record<string, TestFeedback>>(
    {},
  );
  const [confirmDelete, setConfirmDelete] =
    useState<NotificationChannel | null>(null);
  const [deleting, setDeleting] = useState(false);

  useEffect(() => {
    if (writable && searchParams.get("new") === "1") {
      setEditing(null);
      setDrawerOpen(true);
    }
  }, [searchParams, writable]);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = await api.listChannels();
      setChannels(res.channels ?? []);
      setError(null);
    } catch (err) {
      setError(
        err instanceof Error ? err.message : "Failed to load channels.",
      );
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  const enabledCount = useMemo(
    () => channels.filter((c) => c.enabled).length,
    [channels],
  );

  const handleTest = async (ch: NotificationChannel) => {
    setTestingId(ch.id);
    setTestFeedback((prev) => {
      const next = { ...prev };
      delete next[ch.id];
      return next;
    });
    try {
      const res = await api.testChannel(ch.id);
      if (res.ok) {
        setTestFeedback((prev) => ({
          ...prev,
          [ch.id]: { ok: true, message: "Test alert sent" },
        }));
        toast.success("Test notification sent", ch.name);
      } else {
        const msg = res.error || "Unknown delivery error";
        setTestFeedback((prev) => ({
          ...prev,
          [ch.id]: { ok: false, message: msg },
        }));
        toast.error("Test delivery failed", msg);
      }
    } catch (err) {
      const msg =
        err instanceof Error ? err.message : "Unknown delivery error";
      setTestFeedback((prev) => ({
        ...prev,
        [ch.id]: { ok: false, message: msg },
      }));
      toast.error("Test delivery failed", msg);
    } finally {
      setTestingId(null);
    }
  };

  const handleConfirmDelete = async () => {
    if (!confirmDelete) return;
    setDeleting(true);
    try {
      await api.deleteChannel(confirmDelete.id);
      setChannels((prev) =>
        prev.filter((item) => item.id !== confirmDelete.id),
      );
      setTestFeedback((prev) => {
        const next = { ...prev };
        delete next[confirmDelete.id];
        return next;
      });
      toast.success("Channel deleted", confirmDelete.name);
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
        title="Notification Channels"
        description="Deliver alerts to Telegram, PagerDuty, Opsgenie, Discord, Slack, webhooks, or email."
        badge={
          channels.length > 0 ? (
            <Badge variant="neutral">
              {enabledCount}/{channels.length} enabled
            </Badge>
          ) : undefined
        }
        actions={
          writable ? (
            <Button
              variant="primary"
              size="sm"
              onClick={() => {
                setEditing(null);
                setDrawerOpen(true);
              }}
            >
              <Plus className="h-3.5 w-3.5" strokeWidth={1.8} />
              Add channel
            </Button>
          ) : undefined
        }
      />

      {error && <ErrorState message={error} onRetry={load} />}

      {loading ? (
        <CardGridSkeleton count={4} columnsClass="grid-cols-1 md:grid-cols-2" />
      ) : channels.length === 0 ? (
        <EmptyState
          icon={<Bell className="h-5 w-5" strokeWidth={1.5} />}
          title="No notification channels yet"
          description="Connect Telegram (with inline Ack/Mute buttons), PagerDuty, Opsgenie, Slack, Discord, webhooks, or SMTP email to receive instant alerts."
          action={
            writable ? (
              <Button
                variant="primary"
                size="sm"
                onClick={() => {
                  setEditing(null);
                  setDrawerOpen(true);
                }}
              >
                <Plus className="h-3.5 w-3.5" strokeWidth={1.8} />
                Add channel
              </Button>
            ) : undefined
          }
        />
      ) : (
        <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
          {channels.map((ch) => {
            const feedback = testFeedback[ch.id];
            const events = ch.events ?? [];
            return (
              <Surface
                key={ch.id}
                as="article"
                interactive
                padding="md"
                className="flex flex-col justify-between gap-4"
              >
                <div className="space-y-3.5">
                  {/* Card header */}
                  <div className="flex items-start justify-between gap-3">
                    <div className="flex items-start gap-3 min-w-0">
                      <span className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl border border-border bg-subtle text-ink">
                        {CHANNEL_ICONS[ch.type] ?? (
                          <Bell className="h-4 w-4" strokeWidth={1.6} />
                        )}
                      </span>
                      <div className="min-w-0">
                        <h3 className="text-[14.5px] font-semibold tracking-[-0.015em] text-ink leading-5 truncate">
                          {ch.name}
                        </h3>
                        <p className="mt-0.5 text-[11.5px] font-mono text-muted truncate">
                          {getChannelSubtitle(ch)}
                        </p>
                      </div>
                    </div>

                    <Badge variant={ch.enabled ? "up" : "paused"} dot>
                      {ch.enabled ? "Enabled" : "Disabled"}
                    </Badge>
                  </div>

                  {/* Subscribed event pills */}
                  <div className="flex flex-wrap gap-1.5">
                    {events.length === 0 ? (
                      <span className="text-[11px] text-muted">
                        No events subscribed
                      </span>
                    ) : (
                      events.map((ev) => (
                        <span
                          key={ev}
                          className={cn(
                            "inline-flex items-center rounded-full border px-2 py-0.5 font-mono text-[10.5px] font-medium leading-4",
                            EVENT_TONE[ev] ??
                              "border-border bg-subtle text-secondary",
                          )}
                        >
                          {ev}
                        </span>
                      ))
                    )}
                  </div>
                </div>

                {/* Inline actions & feedback */}
                {writable && (
                  <div className="space-y-2.5 border-t border-border pt-3.5">
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <div className="flex items-center gap-2.5 min-w-0">
                        <Button
                          variant="outline"
                          size="xs"
                          loading={testingId === ch.id}
                          onClick={() => handleTest(ch)}
                        >
                          <Send className="h-3 w-3" strokeWidth={1.6} />
                          Test alert
                        </Button>

                        {feedback && feedback.ok && (
                          <span className="inline-flex items-center gap-1 text-[11.5px] font-medium text-[var(--status-up)]">
                            <CheckCircle2
                              className="h-3.5 w-3.5 shrink-0"
                              strokeWidth={1.8}
                            />
                            Sent
                          </span>
                        )}
                        {feedback && !feedback.ok && (
                          <span className="inline-flex items-center gap-1 text-[11.5px] font-medium text-[var(--status-down)]">
                            <AlertCircle
                              className="h-3.5 w-3.5 shrink-0"
                              strokeWidth={1.8}
                            />
                            Failed
                          </span>
                        )}
                      </div>

                      <div className="flex items-center gap-1 shrink-0">
                        <Button
                          variant="ghost"
                          size="xs"
                          onClick={() => {
                            setEditing(ch);
                            setDrawerOpen(true);
                          }}
                        >
                          <Pencil className="h-3 w-3" strokeWidth={1.6} />
                          Edit
                        </Button>
                        <Button
                          variant="ghost"
                          size="icon"
                          className="h-7 w-7 text-muted hover:text-[var(--status-down)] hover:bg-[var(--status-down-soft)]"
                          aria-label={`Delete channel ${ch.name}`}
                          onClick={() => setConfirmDelete(ch)}
                        >
                          <Trash2 className="h-3.5 w-3.5" strokeWidth={1.5} />
                        </Button>
                      </div>
                    </div>

                    {feedback && !feedback.ok && feedback.message && (
                      <div
                        role="alert"
                        className="rounded-lg border border-[var(--status-down-border)] bg-[var(--status-down-soft)] px-2.5 py-1.5 font-mono text-[11px] text-[var(--status-down)] leading-4 break-words"
                      >
                        {feedback.message}
                      </div>
                    )}
                  </div>
                )}
              </Surface>
            );
          })}
        </div>
      )}

      <ConfirmDialog
        open={Boolean(confirmDelete)}
        onClose={() => setConfirmDelete(null)}
        onConfirm={handleConfirmDelete}
        title="Delete notification channel"
        description={
          confirmDelete
            ? `Delete "${confirmDelete.name}"? Monitors linked to this channel will no longer send alerts here.`
            : undefined
        }
        confirmLabel="Delete channel"
        variant="danger"
        loading={deleting}
      />

      <ChannelDrawer
        open={drawerOpen}
        onClose={() => setDrawerOpen(false)}
        channel={editing}
        onSaved={() => load()}
      />
    </div>
  );
}

export default function ChannelsPage() {
  return (
    <Suspense
      fallback={
        <CardGridSkeleton count={4} columnsClass="grid-cols-1 md:grid-cols-2" />
      }
    >
      <ChannelsPageContent />
    </Suspense>
  );
}

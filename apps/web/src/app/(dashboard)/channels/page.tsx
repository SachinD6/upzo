"use client";

import { Suspense, useCallback, useEffect, useState } from "react";
import { useSearchParams } from "next/navigation";
import {
  Bell,
  Pencil,
  Plus,
  Send,
  Trash2,
} from "lucide-react";
import { api } from "@/lib/api";
import { CHANNEL_TYPE_META } from "@/lib/status";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { TableRowsSkeleton } from "@/components/ui/skeleton";
import { EmptyState } from "@/components/ui/empty-state";
import { ErrorState } from "@/components/ui/error-state";
import { ChannelDrawer } from "@/components/channels/channel-drawer";
import { useToast } from "@/components/ui/toast";
import type { NotificationChannel } from "@/lib/types";

function ChannelsPageContent() {
  const searchParams = useSearchParams();
  const toast = useToast();

  const [channels, setChannels] = useState<NotificationChannel[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [editing, setEditing] = useState<NotificationChannel | null>(null);
  const [testingId, setTestingId] = useState<string | null>(null);
  const [deletingId, setDeletingId] = useState<string | null>(null);

  useEffect(() => {
    if (searchParams.get("new") === "1") {
      setEditing(null);
      setDrawerOpen(true);
    }
  }, [searchParams]);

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

  const handleTest = async (ch: NotificationChannel) => {
    setTestingId(ch.id);
    try {
      const res = await api.testChannel(ch.id);
      if (res.ok) {
        toast.success("Test notification sent", ch.name);
      } else {
        toast.error("Test delivery failed", res.error || "Unknown error");
      }
    } catch (err) {
      toast.error(
        "Test delivery failed",
        err instanceof Error ? err.message : undefined,
      );
    } finally {
      setTestingId(null);
    }
  };

  const handleDelete = async (ch: NotificationChannel) => {
    if (!window.confirm(`Delete channel "${ch.name}"?`)) return;
    setDeletingId(ch.id);
    try {
      await api.deleteChannel(ch.id);
      setChannels((prev) => prev.filter((item) => item.id !== ch.id));
      toast.success("Channel deleted", ch.name);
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
            Notification Channels
          </h1>
          <p className="mt-0.5 text-[13px] text-secondary">
            Deliver alerts to Telegram, Slack, Discord, webhooks, or email.
          </p>
        </div>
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
      </div>

      {error && <ErrorState message={error} onRetry={load} />}

      {loading ? (
        <TableRowsSkeleton rows={4} />
      ) : channels.length === 0 ? (
        <EmptyState
          icon={<Bell className="h-5 w-5" strokeWidth={1.5} />}
          title="No notification channels yet"
          description="Connect Telegram (with inline Ack/Mute buttons), Slack, Discord, webhooks, or SMTP email to receive instant alerts."
          action={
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
          }
        />
      ) : (
        <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
          {channels.map((ch) => (
            <div
              key={ch.id}
              className="flex flex-col justify-between rounded-xl border border-border bg-surface p-5 gap-4"
            >
              <div className="space-y-2">
                <div className="flex items-start justify-between gap-3">
                  <div>
                    <div className="flex items-center gap-2">
                      <h3 className="text-sm font-semibold text-ink">
                        {ch.name}
                      </h3>
                      <Badge variant={ch.enabled ? "up" : "paused"}>
                        {ch.enabled ? "Enabled" : "Disabled"}
                      </Badge>
                    </div>
                    <p className="mt-0.5 text-xs text-muted uppercase tracking-wider font-mono">
                      {CHANNEL_TYPE_META[ch.type]?.label ?? ch.type}
                    </p>
                  </div>
                </div>

                <div className="flex flex-wrap gap-1.5 pt-1">
                  {(ch.events ?? []).map((ev) => (
                    <span
                      key={ev}
                      className="rounded border border-border bg-canvas px-2 py-0.5 font-mono text-[10px] text-secondary"
                    >
                      {ev}
                    </span>
                  ))}
                </div>
              </div>

              <div className="flex items-center justify-between gap-2 border-t border-border pt-3.5">
                <Button
                  variant="outline"
                  size="xs"
                  loading={testingId === ch.id}
                  onClick={() => handleTest(ch)}
                >
                  <Send className="h-3 w-3" strokeWidth={1.6} />
                  Send test alert
                </Button>
                <div className="flex items-center gap-1">
                  <Button
                    variant="ghost"
                    size="icon"
                    className="h-7 w-7"
                    aria-label="Edit channel"
                    onClick={() => {
                      setEditing(ch);
                      setDrawerOpen(true);
                    }}
                  >
                    <Pencil className="h-3.5 w-3.5" strokeWidth={1.5} />
                  </Button>
                  <Button
                    variant="ghost"
                    size="icon"
                    className="h-7 w-7 hover:text-[var(--status-down)]"
                    loading={deletingId === ch.id}
                    aria-label="Delete channel"
                    onClick={() => handleDelete(ch)}
                  >
                    <Trash2 className="h-3.5 w-3.5" strokeWidth={1.5} />
                  </Button>
                </div>
              </div>
            </div>
          ))}
        </div>
      )}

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
    <Suspense fallback={<TableRowsSkeleton rows={4} />}>
      <ChannelsPageContent />
    </Suspense>
  );
}

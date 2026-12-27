"use client";

import { useEffect, useState } from "react";
import { Info } from "lucide-react";
import { Drawer } from "@/components/ui/drawer";
import { Button } from "@/components/ui/button";
import { Field, Input } from "@/components/ui/input";
import { Switch } from "@/components/ui/switch";
import { useToast } from "@/components/ui/toast";
import { api } from "@/lib/api";
import { CHANNEL_TYPE_META } from "@/lib/status";
import { cn } from "@/lib/utils";
import type { ChannelType, NotificationChannel } from "@/lib/types";

const EVENT_OPTIONS = [
  { id: "down", label: "Down" },
  { id: "recovered", label: "Recovered" },
  { id: "degraded", label: "Degraded" },
  { id: "tls_expiring", label: "TLS expiring" },
];

export function ChannelDrawer({
  open,
  onClose,
  channel,
  onSaved,
}: {
  open: boolean;
  onClose: () => void;
  channel?: NotificationChannel | null;
  onSaved: (ch: NotificationChannel) => void;
}) {
  const toast = useToast();
  const isEditing = Boolean(channel);

  const [name, setName] = useState("");
  const [type, setType] = useState<ChannelType>("telegram");
  const [enabled, setEnabled] = useState(true);
  const [events, setEvents] = useState<string[]>([
    "down",
    "recovered",
    "degraded",
    "tls_expiring",
  ]);

  // Config fields
  const [botToken, setBotToken] = useState("");
  const [chatId, setChatId] = useState("");
  const [webhookUrl, setWebhookUrl] = useState("");
  const [webhookSecret, setWebhookSecret] = useState("");
  const [emailTo, setEmailTo] = useState("");
  const [smtpHost, setSmtpHost] = useState("");
  const [smtpPort, setSmtpPort] = useState("587");
  const [smtpFrom, setSmtpFrom] = useState("");
  const [smtpUser, setSmtpUser] = useState("");
  const [smtpPass, setSmtpPass] = useState("");

  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!open) return;
    setError(null);
    if (channel) {
      setName(channel.name);
      setType(channel.type);
      setEnabled(channel.enabled);
      setEvents(
        channel.events?.length
          ? channel.events
          : ["down", "recovered", "degraded", "tls_expiring"],
      );
      const cfg = (channel.config ?? {}) as Record<string, unknown>;
      setBotToken(String(cfg.bot_token ?? ""));
      setChatId(String(cfg.chat_id ?? ""));
      setWebhookUrl(String(cfg.url ?? cfg.webhook_url ?? ""));
      setWebhookSecret(String(cfg.secret ?? ""));
      setEmailTo(
        Array.isArray(cfg.to)
          ? cfg.to.join(", ")
          : String(cfg.to ?? ""),
      );
      setSmtpHost(String(cfg.smtp_host ?? cfg.host ?? ""));
      setSmtpPort(String(cfg.smtp_port ?? cfg.port ?? "587"));
      setSmtpFrom(String(cfg.from ?? ""));
      setSmtpUser(String(cfg.username ?? ""));
      setSmtpPass(String(cfg.password ?? ""));
    } else {
      setName("");
      setType("telegram");
      setEnabled(true);
      setEvents(["down", "recovered", "degraded", "tls_expiring"]);
      setBotToken("");
      setChatId("");
      setWebhookUrl("");
      setWebhookSecret("");
      setEmailTo("");
      setSmtpHost("");
      setSmtpPort("587");
      setSmtpFrom("");
      setSmtpUser("");
      setSmtpPass("");
    }
  }, [open, channel]);

  const toggleEvent = (id: string) => {
    setEvents((prev) =>
      prev.includes(id) ? prev.filter((e) => e !== id) : [...prev, id],
    );
  };

  const handleSubmit = async (e?: React.FormEvent) => {
    e?.preventDefault();
    setError(null);
    if (!name.trim()) {
      setError("Channel name is required.");
      return;
    }

    let config: Record<string, unknown> = {};
    if (type === "telegram") {
      if (!botToken.trim() || !chatId.trim()) {
        setError("Both Bot Token and Chat ID are required for Telegram.");
        return;
      }
      config = {
        bot_token: botToken.trim(),
        chat_id: chatId.trim(),
      };
    } else if (type === "discord" || type === "slack") {
      if (!webhookUrl.trim()) {
        setError("Webhook URL is required.");
        return;
      }
      config = { webhook_url: webhookUrl.trim(), url: webhookUrl.trim() };
    } else if (type === "webhook") {
      if (!webhookUrl.trim()) {
        setError("Endpoint URL is required.");
        return;
      }
      config = {
        url: webhookUrl.trim(),
        ...(webhookSecret.trim() ? { secret: webhookSecret.trim() } : {}),
      };
    } else if (type === "email") {
      if (!emailTo.trim()) {
        setError("Enter at least one recipient email address.");
        return;
      }
      config = {
        to: emailTo
          .split(",")
          .map((s) => s.trim())
          .filter(Boolean),
        smtp_host: smtpHost.trim(),
        smtp_port: parseInt(smtpPort, 10) || 587,
        from: smtpFrom.trim(),
        username: smtpUser.trim(),
        password: smtpPass,
      };
    }

    setSubmitting(true);
    try {
      const payload = {
        name: name.trim(),
        type,
        config,
        events: events.length ? events : ["down", "recovered"],
        enabled,
      };
      const saved =
        isEditing && channel
          ? await api.updateChannel(channel.id, payload)
          : await api.createChannel(payload);
      toast.success(
        isEditing ? "Channel updated" : "Channel created",
        saved.name,
      );
      onSaved(saved);
      onClose();
    } catch (err) {
      setError(
        err instanceof Error ? err.message : "Failed to save channel.",
      );
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Drawer
      open={open}
      onClose={onClose}
      title={isEditing ? `Edit ${channel?.name}` : "Add alert channel"}
      description="Route downtime, recovery, degraded, and TLS alerts."
      widthClass="max-w-lg"
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            Cancel
          </Button>
          <Button
            variant="primary"
            loading={submitting}
            onClick={() => handleSubmit()}
          >
            {isEditing ? "Save channel" : "Create channel"}
          </Button>
        </>
      }
    >
      <form onSubmit={handleSubmit} className="space-y-5">
        <div className="space-y-1.5">
          <span className="text-xs font-medium text-ink">Provider</span>
          <div className="grid grid-cols-2 sm:grid-cols-3 gap-2">
            {(Object.keys(CHANNEL_TYPE_META) as ChannelType[]).map((key) => (
              <button
                key={key}
                type="button"
                onClick={() => setType(key)}
                className={cn(
                  "rounded-lg border px-3 py-2 text-left text-xs font-medium transition-colors cursor-pointer",
                  type === key
                    ? "border-ink bg-subtle text-ink"
                    : "border-border bg-surface text-secondary hover:border-border-strong",
                )}
              >
                {CHANNEL_TYPE_META[key].label}
              </button>
            ))}
          </div>
          <p className="text-[11px] text-muted">
            {CHANNEL_TYPE_META[type].description}
          </p>
        </div>

        <Field label="Channel name" required>
          <Input
            placeholder={
              type === "telegram"
                ? "On-call Telegram"
                : type === "slack"
                  ? "#ops-alerts"
                  : type === "discord"
                    ? "Ops Discord"
                    : type === "webhook"
                      ? "PagerDuty relay"
                      : "SRE mailing list"
            }
            value={name}
            onChange={(e) => setName(e.target.value)}
          />
        </Field>

        {/* Guided Telegram Setup */}
        {type === "telegram" && (
          <div className="space-y-4 rounded-xl border border-border bg-canvas/50 p-4">
            <div className="flex items-start gap-2.5 text-xs text-secondary leading-5">
              <Info
                className="h-4 w-4 shrink-0 text-[var(--status-maintenance)] mt-0.5"
                strokeWidth={1.6}
              />
              <div className="space-y-1.5">
                <p className="font-semibold text-ink">
                  2-step Telegram setup (no public webhook required)
                </p>
                <ol className="list-decimal list-inside space-y-1 text-[11px]">
                  <li>
                    Create a bot with{" "}
                    <span className="font-mono text-ink">@BotFather</span> and
                    paste the token below. Add the bot to your group or DM it
                    once.
                  </li>
                  <li>
                    Paste your numeric Chat ID (use{" "}
                    <span className="font-mono text-ink">@userinfobot</span> or{" "}
                    <span className="font-mono text-ink">/getUpdates</span>).
                    Upzo uses long-polling for inline{" "}
                    <span className="font-medium text-ink">Ack / Mute</span>{" "}
                    buttons automatically.
                  </li>
                </ol>
              </div>
            </div>

            <Field label="Bot token" required>
              <Input
                placeholder="123456789:AAH..."
                className="font-mono text-xs"
                value={botToken}
                onChange={(e) => setBotToken(e.target.value)}
              />
            </Field>
            <Field label="Chat ID" required hint="e.g. -1001234567890">
              <Input
                placeholder="-1001234567890"
                className="font-mono text-xs"
                value={chatId}
                onChange={(e) => setChatId(e.target.value)}
              />
            </Field>
          </div>
        )}

        {(type === "discord" || type === "slack" || type === "webhook") && (
          <div className="space-y-3.5 rounded-xl border border-border bg-canvas/50 p-4">
            <Field
              label={
                type === "discord"
                  ? "Discord webhook URL"
                  : type === "slack"
                    ? "Slack incoming webhook URL"
                    : "Webhook endpoint URL"
              }
              required
            >
              <Input
                placeholder="https://..."
                className="font-mono text-xs"
                value={webhookUrl}
                onChange={(e) => setWebhookUrl(e.target.value)}
              />
            </Field>
            {type === "webhook" && (
              <Field label="Signing secret" hint="Optional HMAC header">
                <Input
                  placeholder="whsec_..."
                  className="font-mono text-xs"
                  value={webhookSecret}
                  onChange={(e) => setWebhookSecret(e.target.value)}
                />
              </Field>
            )}
          </div>
        )}

        {type === "email" && (
          <div className="space-y-3.5 rounded-xl border border-border bg-canvas/50 p-4">
            <Field label="Recipients" hint="Comma-separated" required>
              <Input
                placeholder="oncall@company.com, ops@company.com"
                value={emailTo}
                onChange={(e) => setEmailTo(e.target.value)}
              />
            </Field>
            <div className="grid grid-cols-3 gap-2.5">
              <Field label="SMTP host" className="col-span-2">
                <Input
                  placeholder="smtp.resend.com"
                  className="font-mono text-xs"
                  value={smtpHost}
                  onChange={(e) => setSmtpHost(e.target.value)}
                />
              </Field>
              <Field label="Port">
                <Input
                  className="font-mono text-xs"
                  value={smtpPort}
                  onChange={(e) => setSmtpPort(e.target.value)}
                />
              </Field>
            </div>
            <Field label="From address">
              <Input
                placeholder="alerts@company.com"
                value={smtpFrom}
                onChange={(e) => setSmtpFrom(e.target.value)}
              />
            </Field>
            <div className="grid grid-cols-2 gap-2.5">
              <Field label="Username">
                <Input
                  value={smtpUser}
                  onChange={(e) => setSmtpUser(e.target.value)}
                />
              </Field>
              <Field label="Password">
                <Input
                  type="password"
                  value={smtpPass}
                  onChange={(e) => setSmtpPass(e.target.value)}
                />
              </Field>
            </div>
          </div>
        )}

        {/* Events */}
        <div className="space-y-2">
          <span className="text-xs font-medium text-ink">Events to send</span>
          <div className="flex flex-wrap gap-1.5">
            {EVENT_OPTIONS.map((ev) => {
              const active = events.includes(ev.id);
              return (
                <button
                  key={ev.id}
                  type="button"
                  onClick={() => toggleEvent(ev.id)}
                  className={cn(
                    "rounded-full border px-2.5 py-1 text-xs font-medium transition-colors cursor-pointer",
                    active
                      ? "border-ink bg-ink text-canvas"
                      : "border-border bg-surface text-secondary hover:border-border-strong",
                  )}
                >
                  {ev.label}
                </button>
              );
            })}
          </div>
        </div>

        <label className="flex items-center justify-between rounded-lg border border-border bg-canvas/50 px-3.5 py-2.5 cursor-pointer">
          <div>
            <div className="text-xs font-medium text-ink">Channel enabled</div>
            <div className="text-[11px] text-muted">
              Temporarily disable delivery without deleting credentials
            </div>
          </div>
          <Switch
            checked={enabled}
            onCheckedChange={setEnabled}
            label="Enable channel"
          />
        </label>

        {error && (
          <div
            role="alert"
            className="rounded-lg border border-[var(--status-down-border)] bg-[var(--status-down-soft)] px-3 py-2 text-xs text-[var(--status-down)]"
          >
            {error}
          </div>
        )}
      </form>
    </Drawer>
  );
}

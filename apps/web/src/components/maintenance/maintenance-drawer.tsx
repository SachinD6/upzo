"use client";

import { useEffect, useState } from "react";
import { Drawer } from "@/components/ui/drawer";
import { Button } from "@/components/ui/button";
import { Field, Input, Textarea } from "@/components/ui/input";
import { useToast } from "@/components/ui/toast";
import { api } from "@/lib/api";
import { cn, toLocalDateTimeInput } from "@/lib/utils";
import type { MaintenanceWindow, Monitor } from "@/lib/types";

export function MaintenanceDrawer({
  open,
  onClose,
  onCreated,
}: {
  open: boolean;
  onClose: () => void;
  onCreated: (window: MaintenanceWindow) => void;
}) {
  const toast = useToast();
  const [monitors, setMonitors] = useState<Monitor[]>([]);
  const [title, setTitle] = useState("");
  const [message, setMessage] = useState("");
  const [selectedIds, setSelectedIds] = useState<string[]>([]);
  const [startsAt, setStartsAt] = useState("");
  const [endsAt, setEndsAt] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!open) return;
    setError(null);
    setTitle("");
    setMessage("");
    setSelectedIds([]);
    const now = new Date();
    const oneHour = new Date(now.getTime() + 60 * 60 * 1000);
    setStartsAt(toLocalDateTimeInput(now));
    setEndsAt(toLocalDateTimeInput(oneHour));
    api
      .listMonitors()
      .then((res) => setMonitors(res.monitors ?? []))
      .catch(() => setMonitors([]));
  }, [open]);

  const toggleMonitor = (id: string) => {
    setSelectedIds((prev) =>
      prev.includes(id) ? prev.filter((m) => m !== id) : [...prev, id],
    );
  };

  const handleSubmit = async (e?: React.FormEvent) => {
    e?.preventDefault();
    setError(null);
    if (!title.trim()) {
      setError("Window title is required.");
      return;
    }
    const start = new Date(startsAt);
    const end = new Date(endsAt);
    if (Number.isNaN(start.getTime()) || Number.isNaN(end.getTime())) {
      setError("Enter valid start and end timestamps.");
      return;
    }
    if (end <= start) {
      setError("End time must be after start time.");
      return;
    }

    setSubmitting(true);
    try {
      const created = await api.createMaintenance({
        title: title.trim(),
        message: message.trim(),
        monitor_ids: selectedIds,
        starts_at: start.toISOString(),
        ends_at: end.toISOString(),
      });
      toast.success("Maintenance scheduled", created.title);
      onCreated(created);
      onClose();
    } catch (err) {
      setError(
        err instanceof Error ? err.message : "Failed to schedule maintenance.",
      );
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Drawer
      open={open}
      onClose={onClose}
      title="Schedule maintenance"
      description="Suppress noisy outage alerts and display planned downtime on status pages."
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
            Schedule window
          </Button>
        </>
      }
    >
      <form onSubmit={handleSubmit} className="space-y-4">
        <Field label="Title" required>
          <Input
            placeholder="Primary database upgrade"
            value={title}
            onChange={(e) => setTitle(e.target.value)}
            autoFocus
          />
        </Field>

        <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
          <Field label="Starts at" required>
            <Input
              type="datetime-local"
              value={startsAt}
              onChange={(e) => setStartsAt(e.target.value)}
              className="font-mono text-xs"
            />
          </Field>
          <Field label="Ends at" required>
            <Input
              type="datetime-local"
              value={endsAt}
              onChange={(e) => setEndsAt(e.target.value)}
              className="font-mono text-xs"
            />
          </Field>
        </div>

        <Field label="Public message" hint="Shown on status pages">
          <Textarea
            rows={3}
            placeholder="Brief read-only failover expected for ~2 minutes during schema migration."
            value={message}
            onChange={(e) => setMessage(e.target.value)}
          />
        </Field>

        <div className="space-y-2">
          <div className="flex items-center justify-between">
            <span className="text-xs font-medium text-ink">
              Affected monitors
            </span>
            <span className="text-[11px] text-muted">
              {selectedIds.length} selected
            </span>
          </div>
          {monitors.length === 0 ? (
            <p className="text-xs text-muted rounded-lg border border-dashed border-border p-3">
              No monitors available yet.
            </p>
          ) : (
            <div className="max-h-56 overflow-y-auto rounded-xl border border-border divide-y divide-border bg-canvas/40">
              {monitors.map((m) => {
                const selected = selectedIds.includes(m.id);
                return (
                  <button
                    key={m.id}
                    type="button"
                    onClick={() => toggleMonitor(m.id)}
                    className={cn(
                      "flex w-full items-center justify-between px-3 py-2 text-left text-xs transition-colors cursor-pointer",
                      selected ? "bg-subtle text-ink" : "hover:bg-subtle/50 text-secondary",
                    )}
                  >
                    <div className="min-w-0">
                      <div className="font-medium text-ink truncate">
                        {m.name}
                      </div>
                      <div className="font-mono text-[10px] text-muted truncate">
                        {m.target}
                      </div>
                    </div>
                    <span
                      className={cn(
                        "ml-3 h-4 w-4 shrink-0 rounded border flex items-center justify-center text-[10px]",
                        selected
                          ? "border-ink bg-ink text-canvas"
                          : "border-border-strong bg-surface",
                      )}
                    >
                      {selected ? "✓" : ""}
                    </span>
                  </button>
                );
              })}
            </div>
          )}
        </div>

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

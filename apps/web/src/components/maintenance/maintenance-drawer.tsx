"use client";

import { useEffect, useMemo, useState } from "react";
import { Check, Clock, Repeat, Search } from "lucide-react";
import { Drawer } from "@/components/ui/drawer";
import { Button } from "@/components/ui/button";
import { Field, Input, Textarea } from "@/components/ui/input";
import { SegmentedControl } from "@/components/ui/tabs";
import { StatusDot } from "@/components/ui/status-dot";
import { useToast } from "@/components/ui/toast";
import { api } from "@/lib/api";
import { cn, formatDuration, toLocalDateTimeInput } from "@/lib/utils";
import type { MaintenanceWindow, Monitor } from "@/lib/types";

type RecurrenceValue = "once" | "daily" | "weekly";

const RECURRENCE_OPTIONS: Array<{ id: RecurrenceValue; label: string }> = [
  { id: "once", label: "One-time" },
  { id: "daily", label: "Daily" },
  { id: "weekly", label: "Weekly" },
];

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
  const [monitorQuery, setMonitorQuery] = useState("");
  const [title, setTitle] = useState("");
  const [message, setMessage] = useState("");
  const [selectedIds, setSelectedIds] = useState<string[]>([]);
  const [startsAt, setStartsAt] = useState("");
  const [endsAt, setEndsAt] = useState("");
  const [recurrence, setRecurrence] = useState<RecurrenceValue>("once");
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!open) return;
    setError(null);
    setTitle("");
    setMessage("");
    setSelectedIds([]);
    setMonitorQuery("");
    const now = new Date();
    const oneHour = new Date(now.getTime() + 60 * 60 * 1000);
    setStartsAt(toLocalDateTimeInput(now));
    setEndsAt(toLocalDateTimeInput(oneHour));
    setRecurrence("once");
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

  const filteredMonitors = useMemo(() => {
    const q = monitorQuery.trim().toLowerCase();
    if (!q) return monitors;
    return monitors.filter(
      (m) =>
        m.name.toLowerCase().includes(q) ||
        m.target.toLowerCase().includes(q),
    );
  }, [monitors, monitorQuery]);

  const durationSummary = useMemo(() => {
    const start = new Date(startsAt);
    const end = new Date(endsAt);
    if (Number.isNaN(start.getTime()) || Number.isNaN(end.getTime())) {
      return { valid: false, label: "Enter valid start and end times." };
    }
    if (end <= start) {
      return { valid: false, label: "End time must be after start time." };
    }
    const dur = formatDuration(start.toISOString(), end.toISOString());
    if (recurrence === "daily") {
      return { valid: true, label: `Repeats daily for ${dur}` };
    }
    if (recurrence === "weekly") {
      return { valid: true, label: `Repeats weekly for ${dur}` };
    }
    return { valid: true, label: `Duration: ${dur}` };
  }, [startsAt, endsAt, recurrence]);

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
      const apiRecurrence: "" | "daily" | "weekly" =
        recurrence === "once" ? "" : recurrence;
      const created = await api.createMaintenance({
        title: title.trim(),
        message: message.trim(),
        monitor_ids: selectedIds,
        starts_at: start.toISOString(),
        ends_at: end.toISOString(),
        recurrence: apiRecurrence,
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
          <Button variant="ghost" size="sm" onClick={onClose}>
            Cancel
          </Button>
          <Button
            variant="primary"
            size="sm"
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

        <div className="space-y-2">
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <Field label="Starts at" required>
              <Input
                type="datetime-local"
                value={startsAt}
                onChange={(e) => setStartsAt(e.target.value)}
                className="font-mono text-xs tabular-nums"
              />
            </Field>
            <Field label="Ends at" required>
              <Input
                type="datetime-local"
                value={endsAt}
                onChange={(e) => setEndsAt(e.target.value)}
                className="font-mono text-xs tabular-nums"
              />
            </Field>
          </div>
          <div
            className={cn(
              "inline-flex items-center gap-1.5 rounded-lg border px-2.5 py-1 text-[11.5px] font-medium",
              durationSummary.valid
                ? "border-border bg-subtle/40 text-secondary"
                : "border-[var(--status-down-border)] bg-[var(--status-down-soft)] text-[var(--status-down)]",
            )}
          >
            {recurrence !== "once" && durationSummary.valid ? (
              <Repeat className="h-3 w-3 shrink-0" strokeWidth={1.6} />
            ) : (
              <Clock className="h-3 w-3 shrink-0" strokeWidth={1.6} />
            )}
            <span className="font-mono tabular-nums">
              {durationSummary.label}
            </span>
          </div>
        </div>

        <div className="space-y-1.5">
          <div className="flex items-baseline justify-between gap-2">
            <span className="text-[12px] font-medium text-ink leading-4">
              Recurrence
            </span>
            <span className="text-[11.5px] text-muted leading-4">
              Reuses the same window duration
            </span>
          </div>
          <SegmentedControl<RecurrenceValue>
            ariaLabel="Maintenance recurrence"
            fullWidth
            size="md"
            value={recurrence}
            onChange={setRecurrence}
            options={RECURRENCE_OPTIONS}
          />
        </div>

        <Field label="Public message" hint="Shown on status pages">
          <Textarea
            rows={3}
            placeholder="Brief read-only failover expected for ~2 minutes during schema migration."
            value={message}
            onChange={(e) => setMessage(e.target.value)}
          />
        </Field>

        <div className="space-y-2.5">
          <div className="flex items-center justify-between gap-2">
            <span className="text-[12px] font-medium text-ink">
              Affected monitors
            </span>
            <div className="flex items-center gap-2 text-[11.5px]">
              <span className="font-mono text-muted tabular-nums">
                {selectedIds.length}/{monitors.length}
              </span>
              {monitors.length > 0 && (
                <>
                  <button
                    type="button"
                    onClick={() => setSelectedIds(monitors.map((m) => m.id))}
                    className="font-medium text-secondary hover:text-ink transition-colors cursor-pointer"
                  >
                    All
                  </button>
                  <button
                    type="button"
                    onClick={() => setSelectedIds([])}
                    className="font-medium text-secondary hover:text-ink transition-colors cursor-pointer"
                  >
                    Clear
                  </button>
                </>
              )}
            </div>
          </div>

          {monitors.length > 6 && (
            <div className="relative">
              <Search
                className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 h-3.5 w-3.5 text-muted"
                strokeWidth={1.6}
              />
              <Input
                placeholder="Filter monitors..."
                value={monitorQuery}
                onChange={(e) => setMonitorQuery(e.target.value)}
                className="pl-8 h-8 text-xs"
              />
            </div>
          )}

          {monitors.length === 0 ? (
            <p className="rounded-xl border border-dashed border-border bg-subtle/30 p-4 text-center text-xs text-muted">
              No monitors available yet.
            </p>
          ) : filteredMonitors.length === 0 ? (
            <p className="rounded-xl border border-dashed border-border bg-subtle/30 p-4 text-center text-xs text-muted">
              No monitors match your filter.
            </p>
          ) : (
            <div className="flex flex-wrap gap-1.5 rounded-xl border border-border bg-subtle/30 p-3 max-h-56 overflow-y-auto">
              {filteredMonitors.map((m) => {
                const selected = selectedIds.includes(m.id);
                return (
                  <button
                    key={m.id}
                    type="button"
                    aria-pressed={selected}
                    title={m.target}
                    onClick={() => toggleMonitor(m.id)}
                    className={cn(
                      "inline-flex items-center gap-1.5 rounded-full border px-2.5 py-1 text-[12px] font-medium transition-all duration-150 cursor-pointer select-none active:scale-[0.98]",
                      selected
                        ? "border-ink bg-ink text-canvas shadow-[var(--shadow-xs)]"
                        : "border-border bg-surface text-secondary hover:border-border-strong hover:text-ink",
                    )}
                  >
                    {selected ? (
                      <Check className="h-3 w-3 shrink-0" strokeWidth={2.2} />
                    ) : (
                      <StatusDot status={m.status} size="xs" pulse={false} />
                    )}
                    <span className="max-w-[180px] truncate">{m.name}</span>
                  </button>
                );
              })}
            </div>
          )}
        </div>

        {error && (
          <div
            role="alert"
            className="rounded-xl border border-[var(--status-down-border)] bg-[var(--status-down-soft)] px-3.5 py-2.5 text-xs text-[var(--status-down)]"
          >
            {error}
          </div>
        )}
      </form>
    </Drawer>
  );
}

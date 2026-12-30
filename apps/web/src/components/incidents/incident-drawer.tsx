"use client";

import { useEffect, useState } from "react";
import { Drawer } from "@/components/ui/drawer";
import { Button } from "@/components/ui/button";
import { Field, Input, Select, Textarea } from "@/components/ui/input";
import { SegmentedControl } from "@/components/ui/tabs";
import { Switch } from "@/components/ui/switch";
import { useToast } from "@/components/ui/toast";
import { api } from "@/lib/api";
import type {
  Incident,
  IncidentSeverity,
  IncidentStatus,
  Monitor,
} from "@/lib/types";

const SEVERITY_OPTIONS: Array<{
  id: IncidentSeverity;
  label: string;
  icon: React.ReactNode;
}> = [
  {
    id: "minor",
    label: "Minor",
    icon: (
      <span
        aria-hidden="true"
        className="h-2 w-2 rounded-full bg-[var(--status-degraded)]"
      />
    ),
  },
  {
    id: "major",
    label: "Major",
    icon: (
      <span
        aria-hidden="true"
        className="h-2 w-2 rounded-full bg-[var(--status-down)] opacity-85"
      />
    ),
  },
  {
    id: "critical",
    label: "Critical",
    icon: (
      <span
        aria-hidden="true"
        className="h-2 w-2 rounded-full bg-[var(--status-down)] ring-2 ring-[var(--status-down-soft)]"
      />
    ),
  },
];

export function IncidentDrawer({
  open,
  onClose,
  onCreated,
}: {
  open: boolean;
  onClose: () => void;
  onCreated: (incident: Incident) => void;
}) {
  const toast = useToast();
  const [monitors, setMonitors] = useState<Monitor[]>([]);
  const [monitorId, setMonitorId] = useState("");
  const [title, setTitle] = useState("");
  const [summary, setSummary] = useState("");
  const [severity, setSeverity] = useState<IncidentSeverity>("major");
  const [status, setStatus] = useState<IncidentStatus>("investigating");
  const [isPublic, setIsPublic] = useState(true);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!open) return;
    setError(null);
    setTitle("");
    setSummary("");
    setMonitorId("");
    setSeverity("major");
    setStatus("investigating");
    setIsPublic(true);
    api
      .listMonitors()
      .then((res) => setMonitors(res.monitors ?? []))
      .catch(() => setMonitors([]));
  }, [open]);

  const handleSubmit = async (e?: React.FormEvent) => {
    e?.preventDefault();
    setError(null);
    if (!title.trim()) {
      setError("Incident title is required.");
      return;
    }
    setSubmitting(true);
    try {
      const created = await api.createIncident({
        monitor_id: monitorId || null,
        title: title.trim(),
        summary: summary.trim(),
        severity,
        status,
        public: isPublic,
      });
      toast.success("Incident declared", created.title);
      onCreated(created);
      onClose();
    } catch (err) {
      setError(
        err instanceof Error ? err.message : "Failed to declare incident.",
      );
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Drawer
      open={open}
      onClose={onClose}
      title="Declare incident"
      description="Open a manual incident timeline and optionally publish it to status pages."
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
            Declare incident
          </Button>
        </>
      }
    >
      <form onSubmit={handleSubmit} className="space-y-4">
        <Field label="Title" required>
          <Input
            placeholder="Elevated API error rate in us-east"
            value={title}
            onChange={(e) => setTitle(e.target.value)}
            autoFocus
          />
        </Field>

        <Field label="Affected monitor" hint="Optional">
          <Select
            value={monitorId}
            onChange={(e) => setMonitorId(e.target.value)}
          >
            <option value="">None / System-wide</option>
            {monitors.map((m) => (
              <option key={m.id} value={m.id}>
                {m.name} ({m.target})
              </option>
            ))}
          </Select>
        </Field>

        <div className="space-y-1.5">
          <span className="block text-[12px] font-medium text-ink leading-4">
            Severity
          </span>
          <SegmentedControl<IncidentSeverity>
            ariaLabel="Incident severity"
            fullWidth
            size="md"
            value={severity}
            onChange={setSeverity}
            options={SEVERITY_OPTIONS}
          />
        </div>

        <Field label="Initial status">
          <Select
            value={status}
            onChange={(e) => setStatus(e.target.value as IncidentStatus)}
          >
            <option value="investigating">Investigating</option>
            <option value="identified">Identified</option>
            <option value="monitoring">Monitoring</option>
          </Select>
        </Field>

        <Field label="Summary">
          <Textarea
            rows={4}
            placeholder="Describe customer impact and initial observations..."
            value={summary}
            onChange={(e) => setSummary(e.target.value)}
          />
        </Field>

        <label className="flex items-center justify-between gap-4 rounded-xl border border-border bg-subtle/40 px-4 py-3 cursor-pointer transition-colors hover:border-border-strong">
          <div className="min-w-0">
            <div className="text-[12.5px] font-medium text-ink">
              Show on public status page
            </div>
            <div className="mt-0.5 text-[11.5px] text-muted">
              Visible to customers and included in RSS feeds
            </div>
          </div>
          <Switch
            checked={isPublic}
            onCheckedChange={setIsPublic}
            label="Public incident"
          />
        </label>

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

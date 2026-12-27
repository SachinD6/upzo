"use client";

import { useEffect, useState } from "react";
import { Plus, Trash2 } from "lucide-react";
import { Drawer } from "@/components/ui/drawer";
import { Button } from "@/components/ui/button";
import { Field, Input, Select, Textarea } from "@/components/ui/input";
import { Switch } from "@/components/ui/switch";
import { useToast } from "@/components/ui/toast";
import { api } from "@/lib/api";
import { cn, slugify } from "@/lib/utils";
import type { Monitor, StatusPage, StatusPagePayload } from "@/lib/types";

interface GroupDraft {
  name: string;
  items: Array<{ monitor_id: string; display_name: string }>;
}

export function StatusPageDrawer({
  open,
  onClose,
  page,
  onSaved,
}: {
  open: boolean;
  onClose: () => void;
  page?: StatusPage | null;
  onSaved: (saved: StatusPage) => void;
}) {
  const toast = useToast();
  const isEditing = Boolean(page);

  const [monitors, setMonitors] = useState<Monitor[]>([]);
  const [title, setTitle] = useState("");
  const [slug, setSlug] = useState("");
  const [description, setDescription] = useState("");
  const [customDomain, setCustomDomain] = useState("");
  const [logoUrl, setLogoUrl] = useState("");
  const [accentColor, setAccentColor] = useState("#0D9488");
  const [theme, setTheme] = useState("system");
  const [isPublic, setIsPublic] = useState(true);
  const [showLatency, setShowLatency] = useState(true);
  const [password, setPassword] = useState("");
  const [removePassword, setRemovePassword] = useState(false);
  const [groups, setGroups] = useState<GroupDraft[]>([
    { name: "Core Services", items: [] },
  ]);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!open) return;
    setError(null);
    api
      .listMonitors()
      .then((res) => setMonitors(res.monitors ?? []))
      .catch(() => setMonitors([]));

    if (page) {
      setTitle(page.title);
      setSlug(page.slug);
      setDescription(page.description ?? "");
      setCustomDomain(page.custom_domain ?? "");
      setLogoUrl(page.logo_url ?? "");
      setAccentColor(page.accent_color || "#0D9488");
      setTheme(page.theme || "system");
      setIsPublic(page.is_public);
      setShowLatency(page.show_latency);
      setPassword("");
      setRemovePassword(false);
      setGroups(
        page.groups?.length
          ? page.groups.map((g) => ({
              name: g.name,
              items: (g.items ?? []).map((item) => ({
                monitor_id: item.monitor_id,
                display_name: item.display_name,
              })),
            }))
          : [{ name: "Core Services", items: [] }],
      );
    } else {
      setTitle("");
      setSlug("");
      setDescription("Live uptime and incident history.");
      setCustomDomain("");
      setLogoUrl("");
      setAccentColor("#0D9488");
      setTheme("system");
      setIsPublic(true);
      setShowLatency(true);
      setPassword("");
      setRemovePassword(false);
      setGroups([{ name: "Core Services", items: [] }]);
    }
  }, [open, page]);

  const addGroup = () => {
    setGroups((prev) => [...prev, { name: "New Group", items: [] }]);
  };

  const removeGroup = (idx: number) => {
    setGroups((prev) => prev.filter((_, i) => i !== idx));
  };

  const updateGroupName = (idx: number, value: string) => {
    setGroups((prev) =>
      prev.map((g, i) => (i === idx ? { ...g, name: value } : g)),
    );
  };

  const toggleMonitorInGroup = (groupIdx: number, monitor: Monitor) => {
    setGroups((prev) =>
      prev.map((g, i) => {
        if (i !== groupIdx) return g;
        const exists = g.items.some((it) => it.monitor_id === monitor.id);
        return {
          ...g,
          items: exists
            ? g.items.filter((it) => it.monitor_id !== monitor.id)
            : [
                ...g.items,
                { monitor_id: monitor.id, display_name: monitor.name },
              ],
        };
      }),
    );
  };

  const handleSubmit = async (e?: React.FormEvent) => {
    e?.preventDefault();
    setError(null);
    if (!title.trim()) {
      setError("Title is required.");
      return;
    }
    const finalSlug = slug.trim() || slugify(title.trim());
    if (!finalSlug) {
      setError("Slug is required.");
      return;
    }

    const payload: StatusPagePayload = {
      title: title.trim(),
      slug: finalSlug,
      description: description.trim(),
      custom_domain: customDomain.trim() || null,
      logo_url: logoUrl.trim(),
      accent_color: accentColor || "#0D9488",
      theme,
      is_public: isPublic,
      show_latency: showLatency,
      ...(removePassword
        ? { password: "" }
        : password.trim()
          ? { password: password.trim() }
          : {}),
      groups: groups
        .filter((g) => g.name.trim())
        .map((g, gi) => ({
          name: g.name.trim(),
          position: gi,
          items: g.items.map((it, ii) => ({
            monitor_id: it.monitor_id,
            display_name: it.display_name,
            position: ii,
          })),
        })),
    };

    setSubmitting(true);
    try {
      const saved =
        isEditing && page
          ? await api.updateStatusPage(page.id, payload)
          : await api.createStatusPage(payload);
      toast.success(
        isEditing ? "Status page updated" : "Status page created",
        saved.title,
      );
      onSaved(saved);
      onClose();
    } catch (err) {
      setError(
        err instanceof Error ? err.message : "Failed to save status page.",
      );
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Drawer
      open={open}
      onClose={onClose}
      title={isEditing ? `Edit ${page?.title}` : "Create status page"}
      description="Configure branding, component groups, and public visibility."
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
            {isEditing ? "Save changes" : "Create page"}
          </Button>
        </>
      }
    >
      <form onSubmit={handleSubmit} className="space-y-5">
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-3.5">
          <Field label="Title" required>
            <Input
              placeholder="Acme Status"
              value={title}
              onChange={(e) => {
                setTitle(e.target.value);
                if (!isEditing) setSlug(slugify(e.target.value));
              }}
            />
          </Field>
          <Field label="URL slug" required hint="/status/[slug]">
            <Input
              placeholder="acme"
              className="font-mono text-xs"
              value={slug}
              onChange={(e) => setSlug(e.target.value)}
            />
          </Field>
        </div>

        <Field label="Description">
          <Textarea
            rows={2}
            placeholder="Real-time status for Acme APIs and infrastructure."
            value={description}
            onChange={(e) => setDescription(e.target.value)}
            className="min-h-[60px]"
          />
        </Field>

        <Field label="Logo URL" hint="Optional">
          <Input
            placeholder="https://acme.com/logo.svg"
            className="font-mono text-xs"
            value={logoUrl}
            onChange={(e) => setLogoUrl(e.target.value)}
          />
        </Field>

        <Field
          label="Access password"
          hint={
            isEditing && page?.has_password
              ? removePassword
                ? "Password will be removed"
                : "Leave blank to keep current password"
              : "Optional"
          }
        >
          <Input
            type="password"
            autoComplete="new-password"
            placeholder={
              isEditing && page?.has_password && !removePassword
                ? "Unchanged"
                : "Set a password to protect this status page"
            }
            value={password}
            disabled={removePassword}
            onChange={(e) => setPassword(e.target.value)}
          />
        </Field>
        {isEditing && page?.has_password && (
          <label className="flex items-center justify-between rounded-lg border border-border bg-canvas/50 px-3.5 py-2.5 cursor-pointer">
            <span className="text-xs font-medium text-ink">
              Remove password protection
            </span>
            <Switch
              size="sm"
              checked={removePassword}
              onCheckedChange={(checked) => {
                setRemovePassword(checked);
                if (checked) setPassword("");
              }}
              label="Remove status page password"
            />
          </label>
        )}

        <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
          <Field label="Custom domain" hint="CNAME to this server" className="sm:col-span-2">
            <Input
              placeholder="status.acme.com"
              className="font-mono text-xs"
              value={customDomain}
              onChange={(e) => setCustomDomain(e.target.value)}
            />
          </Field>
          <Field label="Theme">
            <Select value={theme} onChange={(e) => setTheme(e.target.value)}>
              <option value="system">System</option>
              <option value="light">Light</option>
              <option value="dark">Dark</option>
            </Select>
          </Field>
        </div>

        <Field label="Accent color" hint="Hex">
          <div className="flex items-center gap-2">
            <input
              type="color"
              value={accentColor}
              onChange={(e) => setAccentColor(e.target.value)}
              className="h-9 w-11 rounded-lg border border-border bg-surface p-0.5 cursor-pointer"
            />
            <Input
              className="font-mono text-xs max-w-[140px]"
              value={accentColor}
              onChange={(e) => setAccentColor(e.target.value)}
            />
          </div>
        </Field>

        <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
          <label className="flex items-center justify-between rounded-lg border border-border bg-canvas/50 px-3.5 py-2.5 cursor-pointer">
            <span className="text-xs font-medium text-ink">Publicly accessible</span>
            <Switch
              size="sm"
              checked={isPublic}
              onCheckedChange={setIsPublic}
              label="Public status page"
            />
          </label>
          <label className="flex items-center justify-between rounded-lg border border-border bg-canvas/50 px-3.5 py-2.5 cursor-pointer">
            <span className="text-xs font-medium text-ink">Show latency</span>
            <Switch
              size="sm"
              checked={showLatency}
              onCheckedChange={setShowLatency}
              label="Show latency"
            />
          </label>
        </div>

        {/* Component groups */}
        <div className="space-y-3">
          <div className="flex items-center justify-between">
            <span className="text-xs font-semibold text-ink">
              Component groups
            </span>
            <Button variant="outline" size="xs" onClick={addGroup}>
              <Plus className="h-3 w-3" strokeWidth={1.7} />
              Add group
            </Button>
          </div>

          <div className="space-y-3">
            {groups.map((group, gi) => (
              <div
                key={gi}
                className="rounded-xl border border-border bg-canvas/40 p-3.5 space-y-3"
              >
                <div className="flex items-center gap-2">
                  <Input
                    value={group.name}
                    onChange={(e) => updateGroupName(gi, e.target.value)}
                    placeholder="Group name"
                    className="h-8 text-xs font-medium"
                  />
                  {groups.length > 1 && (
                    <Button
                      variant="ghost"
                      size="icon"
                      className="h-8 w-8 shrink-0 hover:text-[var(--status-down)]"
                      onClick={() => removeGroup(gi)}
                      aria-label="Remove group"
                    >
                      <Trash2 className="h-3.5 w-3.5" strokeWidth={1.5} />
                    </Button>
                  )}
                </div>

                {monitors.length === 0 ? (
                  <p className="text-[11px] text-muted">
                    Create monitors first to attach them to this group.
                  </p>
                ) : (
                  <div className="flex flex-wrap gap-1.5">
                    {monitors.map((m) => {
                      const active = group.items.some(
                        (it) => it.monitor_id === m.id,
                      );
                      return (
                        <button
                          key={m.id}
                          type="button"
                          onClick={() => toggleMonitorInGroup(gi, m)}
                          className={cn(
                            "rounded-full border px-2.5 py-1 text-[11px] font-medium transition-colors cursor-pointer",
                            active
                              ? "border-ink bg-ink text-canvas"
                              : "border-border bg-surface text-secondary hover:border-border-strong",
                          )}
                        >
                          {m.name}
                        </button>
                      );
                    })}
                  </div>
                )}
              </div>
            ))}
          </div>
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

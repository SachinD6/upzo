"use client";

import { useEffect, useState } from "react";
import {
  Check,
  Globe,
  Layers,
  Lock,
  Monitor as MonitorIcon,
  Moon,
  Palette,
  Plus,
  Sun,
  Trash2,
} from "lucide-react";
import { Drawer } from "@/components/ui/drawer";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { Field, Input, Textarea } from "@/components/ui/input";
import { SegmentedControl } from "@/components/ui/tabs";
import { Switch } from "@/components/ui/switch";
import { useToast } from "@/components/ui/toast";
import { api } from "@/lib/api";
import { cn, slugify } from "@/lib/utils";
import type { Monitor, StatusPage, StatusPagePayload } from "@/lib/types";

interface GroupDraft {
  name: string;
  items: Array<{ monitor_id: string; display_name: string }>;
}

type ThemeMode = "system" | "light" | "dark";

const ACCENT_PRESETS = [
  { label: "Teal", hex: "#0D9488" },
  { label: "Emerald", hex: "#059669" },
  { label: "Blue", hex: "#2563EB" },
  { label: "Indigo", hex: "#4F46E5" },
  { label: "Amber", hex: "#D97706" },
  { label: "Rose", hex: "#E11D48" },
  { label: "Slate", hex: "#334155" },
] as const;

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
  const [theme, setTheme] = useState<ThemeMode>("system");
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
      const pageTheme =
        page.theme === "light" || page.theme === "dark" ? page.theme : "system";
      setTheme(pageTheme);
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

  const totalSelectedMonitors = groups.reduce(
    (sum, g) => sum + g.items.length,
    0,
  );
  const safeColorValue = /^#[0-9a-fA-F]{6}$/.test(accentColor)
    ? accentColor
    : "#0D9488";

  return (
    <Drawer
      open={open}
      onClose={onClose}
      title={isEditing ? `Edit ${page?.title}` : "Create status page"}
      description="Configure identity, custom domain routing, access controls, and component groups."
      widthClass="max-w-2xl"
      footer={
        <>
          <Button variant="ghost" onClick={onClose} disabled={submitting}>
            Cancel
          </Button>
          <Button
            variant="primary"
            loading={submitting}
            onClick={() => handleSubmit()}
          >
            {isEditing ? "Save changes" : "Create status page"}
          </Button>
        </>
      }
    >
      <form onSubmit={handleSubmit} className="space-y-6">
        {/* Section 1: Identity & Branding */}
        <section className="rounded-2xl border border-border bg-subtle/30 p-4 sm:p-5 space-y-4">
          <div className="flex items-center gap-2.5">
            <span className="flex h-7 w-7 shrink-0 items-center justify-center rounded-lg border border-border bg-surface text-ink shadow-[var(--shadow-xs)]">
              <Palette className="h-3.5 w-3.5" strokeWidth={1.6} />
            </span>
            <div>
              <h3 className="text-[13.5px] font-semibold tracking-[-0.015em] text-ink leading-5">
                Identity & Branding
              </h3>
              <p className="text-[12px] text-secondary leading-4">
                Public title, URL slug, color accent, and default appearance.
              </p>
            </div>
          </div>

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
              placeholder="Real-time operational status for Acme APIs and infrastructure."
              value={description}
              onChange={(e) => setDescription(e.target.value)}
              className="min-h-[64px]"
            />
          </Field>

          <Field label="Logo URL" hint="Optional SVG or PNG">
            <Input
              placeholder="https://acme.com/logo.svg"
              className="font-mono text-xs"
              value={logoUrl}
              onChange={(e) => setLogoUrl(e.target.value)}
            />
          </Field>

          <div className="space-y-1.5">
            <div className="flex items-baseline justify-between gap-2">
              <span className="text-[12px] font-medium text-ink leading-4">
                Default theme
              </span>
              <span className="text-[11.5px] text-muted leading-4">
                Visitors can still toggle locally
              </span>
            </div>
            <SegmentedControl<ThemeMode>
              ariaLabel="Status page default theme"
              value={theme}
              onChange={setTheme}
              size="md"
              fullWidth
              options={[
                {
                  id: "system",
                  label: "System",
                  icon: <MonitorIcon className="h-3.5 w-3.5" strokeWidth={1.6} />,
                },
                {
                  id: "light",
                  label: "Light",
                  icon: <Sun className="h-3.5 w-3.5" strokeWidth={1.6} />,
                },
                {
                  id: "dark",
                  label: "Dark",
                  icon: <Moon className="h-3.5 w-3.5" strokeWidth={1.6} />,
                },
              ]}
            />
          </div>

          <div className="space-y-2">
            <div className="flex items-baseline justify-between gap-2">
              <span className="text-[12px] font-medium text-ink leading-4">
                Accent color
              </span>
              <span className="text-[11.5px] text-muted leading-4">
                Preset or custom hex
              </span>
            </div>
            <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-border bg-surface p-2.5 shadow-[var(--shadow-xs)]">
              <div className="flex flex-wrap items-center gap-1.5">
                {ACCENT_PRESETS.map((preset) => {
                  const active =
                    accentColor.toUpperCase() === preset.hex.toUpperCase();
                  return (
                    <button
                      key={preset.hex}
                      type="button"
                      title={`${preset.label} (${preset.hex})`}
                      aria-label={`Select ${preset.label} accent`}
                      onClick={() => setAccentColor(preset.hex)}
                      className={cn(
                        "relative flex h-7 w-7 items-center justify-center rounded-lg border transition-transform duration-150 cursor-pointer",
                        active
                          ? "scale-105 border-ink ring-2 ring-[var(--ring)]"
                          : "border-black/10 dark:border-white/15 hover:scale-105",
                      )}
                      style={{ backgroundColor: preset.hex }}
                    >
                      {active && (
                        <Check
                          className="h-3.5 w-3.5 text-white drop-shadow-xs"
                          strokeWidth={2.4}
                        />
                      )}
                    </button>
                  );
                })}
              </div>

              <div className="flex items-center gap-2">
                <input
                  type="color"
                  aria-label="Custom accent color picker"
                  value={safeColorValue}
                  onChange={(e) => setAccentColor(e.target.value.toUpperCase())}
                  className="h-8 w-9 rounded-lg border border-border bg-subtle p-0.5 cursor-pointer"
                />
                <Input
                  aria-label="Accent hex color"
                  className="h-8 w-28 font-mono text-xs uppercase"
                  placeholder="#0D9488"
                  value={accentColor}
                  onChange={(e) => setAccentColor(e.target.value)}
                />
              </div>
            </div>
          </div>
        </section>

        {/* Section 2: Custom Domain & Access */}
        <section className="rounded-2xl border border-border bg-subtle/30 p-4 sm:p-5 space-y-4">
          <div className="flex items-center gap-2.5">
            <span className="flex h-7 w-7 shrink-0 items-center justify-center rounded-lg border border-border bg-surface text-ink shadow-[var(--shadow-xs)]">
              <Globe className="h-3.5 w-3.5" strokeWidth={1.6} />
            </span>
            <div>
              <h3 className="text-[13.5px] font-semibold tracking-[-0.015em] text-ink leading-5">
                Custom Domain & Access
              </h3>
              <p className="text-[12px] text-secondary leading-4">
                Domain mapping, visibility toggles, and optional password gate.
              </p>
            </div>
          </div>

          <Field label="Custom domain" hint="Point a CNAME record to this host">
            <Input
              placeholder="status.acme.com"
              className="font-mono text-xs"
              value={customDomain}
              onChange={(e) => setCustomDomain(e.target.value)}
            />
          </Field>

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <label className="flex items-center justify-between gap-3 rounded-xl border border-border bg-surface px-3.5 py-3 shadow-[var(--shadow-xs)] cursor-pointer">
              <div className="min-w-0">
                <div className="text-[12.5px] font-medium text-ink leading-4">
                  Publicly accessible
                </div>
                <div className="mt-0.5 text-[11px] text-muted leading-4">
                  Serve at public status URL
                </div>
              </div>
              <Switch
                size="sm"
                checked={isPublic}
                onCheckedChange={setIsPublic}
                label="Public status page"
              />
            </label>

            <label className="flex items-center justify-between gap-3 rounded-xl border border-border bg-surface px-3.5 py-3 shadow-[var(--shadow-xs)] cursor-pointer">
              <div className="min-w-0">
                <div className="text-[12.5px] font-medium text-ink leading-4">
                  Show response latency
                </div>
                <div className="mt-0.5 text-[11px] text-muted leading-4">
                  Display average ms per service
                </div>
              </div>
              <Switch
                size="sm"
                checked={showLatency}
                onCheckedChange={setShowLatency}
                label="Show latency"
              />
            </label>
          </div>

          <div className="rounded-xl border border-border bg-surface p-3.5 shadow-[var(--shadow-xs)] space-y-3">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex items-center gap-2">
                <Lock className="h-3.5 w-3.5 text-secondary" strokeWidth={1.6} />
                <span className="text-[12.5px] font-medium text-ink">
                  Access password
                </span>
              </div>
              {isEditing && page?.has_password ? (
                removePassword ? (
                  <Badge variant="paused">Will be cleared on save</Badge>
                ) : password.trim() ? (
                  <Badge variant="up">Updating password</Badge>
                ) : (
                  <Badge variant="degraded">Password active</Badge>
                )
              ) : password.trim() ? (
                <Badge variant="degraded">Will protect on save</Badge>
              ) : (
                <Badge variant="neutral">Open access</Badge>
              )}
            </div>

            <div className="flex items-center gap-2">
              <Input
                type="password"
                autoComplete="new-password"
                placeholder={
                  isEditing && page?.has_password
                    ? removePassword
                      ? "Password protection will be removed"
                      : "Leave blank to keep existing, or enter a new password"
                    : "Optional password required to view this page"
                }
                value={password}
                disabled={removePassword}
                onChange={(e) => setPassword(e.target.value)}
              />
              {password && !removePassword && (
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => setPassword("")}
                >
                  Clear
                </Button>
              )}
            </div>

            {isEditing && page?.has_password && (
              <label className="flex items-center justify-between gap-3 rounded-lg border border-border bg-subtle/50 px-3 py-2 cursor-pointer">
                <span className="text-xs text-secondary">
                  Remove password protection and make page open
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
          </div>
        </section>

        {/* Section 3: Component Groups & Monitors */}
        <section className="rounded-2xl border border-border bg-subtle/30 p-4 sm:p-5 space-y-4">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="flex items-center gap-2.5">
              <span className="flex h-7 w-7 shrink-0 items-center justify-center rounded-lg border border-border bg-surface text-ink shadow-[var(--shadow-xs)]">
                <Layers className="h-3.5 w-3.5" strokeWidth={1.6} />
              </span>
              <div>
                <div className="flex items-center gap-2">
                  <h3 className="text-[13.5px] font-semibold tracking-[-0.015em] text-ink leading-5">
                    Component Groups & Monitors
                  </h3>
                  <Badge variant="neutral">
                    {totalSelectedMonitors} selected
                  </Badge>
                </div>
                <p className="text-[12px] text-secondary leading-4">
                  Organize monitored services into clear customer-facing groups.
                </p>
              </div>
            </div>

            <Button variant="outline" size="xs" onClick={addGroup}>
              <Plus className="h-3 w-3" strokeWidth={1.8} />
              Add group
            </Button>
          </div>

          <div className="space-y-3">
            {groups.map((group, gi) => (
              <div
                key={gi}
                className="rounded-xl border border-border bg-surface p-3.5 shadow-[var(--shadow-xs)] space-y-3"
              >
                <div className="flex items-center gap-2">
                  <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg border border-border bg-subtle font-mono text-[11px] font-medium text-muted tabular-nums">
                    {String(gi + 1).padStart(2, "0")}
                  </span>
                  <Input
                    value={group.name}
                    onChange={(e) => updateGroupName(gi, e.target.value)}
                    placeholder="Group name (e.g. Core API)"
                    className="h-8 text-xs font-medium"
                  />
                  <span className="hidden sm:inline-flex shrink-0 font-mono text-[11px] text-muted tabular-nums px-1">
                    {group.items.length}{" "}
                    {group.items.length === 1 ? "service" : "services"}
                  </span>
                  {groups.length > 1 && (
                    <Button
                      variant="ghost"
                      size="icon"
                      className="h-8 w-8 shrink-0 text-muted hover:text-[var(--status-down)] hover:bg-[var(--status-down-soft)]"
                      onClick={() => removeGroup(gi)}
                      aria-label="Remove group"
                    >
                      <Trash2 className="h-3.5 w-3.5" strokeWidth={1.5} />
                    </Button>
                  )}
                </div>

                {monitors.length === 0 ? (
                  <p className="rounded-lg border border-dashed border-border bg-subtle/40 px-3 py-2.5 text-xs text-muted">
                    No monitors found yet. Create monitors first to attach them
                    to this group.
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
                            "inline-flex items-center gap-1.5 rounded-full border px-2.5 py-1 text-[11.5px] font-medium transition-all duration-150 cursor-pointer",
                            active
                              ? "border-ink bg-ink text-canvas shadow-[var(--shadow-xs)]"
                              : "border-border bg-subtle/50 text-secondary hover:border-border-strong hover:bg-subtle hover:text-ink",
                          )}
                        >
                          {active && (
                            <Check
                              className="h-3 w-3 shrink-0"
                              strokeWidth={2.2}
                            />
                          )}
                          <span>{m.name}</span>
                        </button>
                      );
                    })}
                  </div>
                )}
              </div>
            ))}
          </div>
        </section>

        {error && (
          <div
            role="alert"
            className="rounded-xl border border-[var(--status-down-border)] bg-[var(--status-down-soft)] px-3.5 py-2.5 text-xs font-medium text-[var(--status-down)]"
          >
            {error}
          </div>
        )}
      </form>
    </Drawer>
  );
}

"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import { useRouter } from "next/navigation";
import { useTheme } from "next-themes";
import {
  Activity,
  AlertTriangle,
  Bell,
  CalendarClock,
  CornerDownLeft,
  FileCode2,
  Globe,
  LayoutDashboard,
  Moon,
  Plus,
  Search,
  Settings,
  Sun,
  X,
} from "lucide-react";
import { api } from "@/lib/api";
import { useOverlay } from "@/lib/overlay";
import { canMutate } from "@/lib/roles";
import { cn, formatLatency } from "@/lib/utils";
import { StatusDot } from "@/components/ui/status-dot";
import { useAuth } from "@/components/providers";
import type { Monitor } from "@/lib/types";

interface PaletteItem {
  id: string;
  group: "Actions" | "Monitors" | "Pages";
  label: string;
  hint?: string;
  keywords?: string;
  icon?: React.ReactNode;
  status?: string;
  onSelect: () => void;
}

export function CommandPalette({
  open,
  onClose,
}: {
  open: boolean;
  onClose: () => void;
}) {
  const router = useRouter();
  const { user } = useAuth();
  const { resolvedTheme, setTheme } = useTheme();
  const writable = canMutate(user?.role);
  const dialogRef = useRef<HTMLDivElement>(null);
  const inputRef = useRef<HTMLInputElement>(null);
  const listRef = useRef<HTMLDivElement>(null);
  const [query, setQuery] = useState("");
  const [monitors, setMonitors] = useState<Monitor[]>([]);
  const [activeIndex, setActiveIndex] = useState(0);

  useOverlay({
    open,
    onClose,
    containerRef: dialogRef,
    initialFocusRef: inputRef,
  });

  useEffect(() => {
    if (!open) return;
    setQuery("");
    setActiveIndex(0);
    let cancelled = false;
    api
      .listMonitors()
      .then((res) => {
        if (!cancelled) setMonitors(res.monitors ?? []);
      })
      .catch(() => {
        if (!cancelled) setMonitors([]);
      });
    return () => {
      cancelled = true;
    };
  }, [open]);

  const items = useMemo<PaletteItem[]>(() => {
    const go = (href: string) => () => {
      onClose();
      router.push(href);
    };

    const isDark = resolvedTheme === "dark";

    const nav: PaletteItem[] = [
      {
        id: "nav-overview",
        group: "Pages",
        label: "Overview",
        hint: "Dashboard & KPIs",
        icon: <LayoutDashboard className="h-4 w-4" strokeWidth={1.55} />,
        onSelect: go("/"),
      },
      {
        id: "nav-monitors",
        group: "Pages",
        label: "Monitors",
        hint: "HTTP, TCP, DNS, TLS, Ping, Domain, Heartbeat",
        icon: <Activity className="h-4 w-4" strokeWidth={1.55} />,
        onSelect: go("/monitors"),
      },
      {
        id: "nav-incidents",
        group: "Pages",
        label: "Incidents",
        hint: "Active & historical outages",
        icon: <AlertTriangle className="h-4 w-4" strokeWidth={1.55} />,
        onSelect: go("/incidents"),
      },
      {
        id: "nav-maintenance",
        group: "Pages",
        label: "Maintenance",
        hint: "Scheduled windows",
        icon: <CalendarClock className="h-4 w-4" strokeWidth={1.55} />,
        onSelect: go("/maintenance"),
      },
      {
        id: "nav-channels",
        group: "Pages",
        label: "Alert Channels",
        hint: "Telegram, Slack, Discord, Webhook, Email, PagerDuty, Opsgenie",
        icon: <Bell className="h-4 w-4" strokeWidth={1.55} />,
        onSelect: go("/channels"),
      },
      {
        id: "nav-status-pages",
        group: "Pages",
        label: "Status Pages",
        hint: "Public status branding & groups",
        icon: <Globe className="h-4 w-4" strokeWidth={1.55} />,
        onSelect: go("/status-pages"),
      },
      {
        id: "nav-config",
        group: "Pages",
        label: "YAML Config",
        hint: "Two-way config-as-code sync",
        icon: <FileCode2 className="h-4 w-4" strokeWidth={1.55} />,
        onSelect: go("/config"),
      },
      {
        id: "nav-settings",
        group: "Pages",
        label: "Settings",
        hint: "Probes, API keys & instance info",
        icon: <Settings className="h-4 w-4" strokeWidth={1.55} />,
        onSelect: go("/settings"),
      },
    ];

    const writeActions: PaletteItem[] = writable
      ? [
          {
            id: "act-new-monitor",
            group: "Actions",
            label: "Create monitor",
            hint: "Add an HTTP, TCP, DNS, TLS, Ping, Domain, or Heartbeat check",
            keywords: "new add check endpoint icmp rdap",
            icon: <Plus className="h-4 w-4" strokeWidth={1.65} />,
            onSelect: go("/monitors?new=1"),
          },
          {
            id: "act-new-incident",
            group: "Actions",
            label: "Declare incident",
            hint: "Open a new incident timeline",
            keywords: "outage alert report",
            icon: <AlertTriangle className="h-4 w-4" strokeWidth={1.6} />,
            onSelect: go("/incidents?new=1"),
          },
          {
            id: "act-new-maintenance",
            group: "Actions",
            label: "Schedule maintenance window",
            hint: "Pause alerting during planned work",
            keywords: "window deploy downtime",
            icon: <CalendarClock className="h-4 w-4" strokeWidth={1.6} />,
            onSelect: go("/maintenance?new=1"),
          },
          {
            id: "act-new-channel",
            group: "Actions",
            label: "Add notification channel",
            hint: "Connect Telegram, Slack, Discord, Webhook, Email, PagerDuty, or Opsgenie",
            keywords: "alert notify pagerduty opsgenie",
            icon: <Bell className="h-4 w-4" strokeWidth={1.6} />,
            onSelect: go("/channels?new=1"),
          },
        ]
      : [];

    const themeAction: PaletteItem = {
      id: "act-toggle-theme",
      group: "Actions",
      label: "Toggle theme",
      hint: isDark ? "Switch to light mode" : "Switch to dark mode",
      keywords: "dark light appearance color mode",
      icon: isDark ? (
        <Sun className="h-4 w-4" strokeWidth={1.6} />
      ) : (
        <Moon className="h-4 w-4" strokeWidth={1.6} />
      ),
      onSelect: () => {
        setTheme(isDark ? "light" : "dark");
        onClose();
      },
    };

    const actions: PaletteItem[] = [...writeActions, themeAction];

    const monitorItems: PaletteItem[] = monitors.map((m) => ({
      id: `mon-${m.id}`,
      group: "Monitors",
      label: m.name,
      hint: `${m.target}${m.last_latency_ms !== null ? ` · ${formatLatency(m.last_latency_ms)}` : ""}`,
      keywords: `${m.type} ${m.status}`,
      status: m.status,
      onSelect: go(`/monitors/${m.id}`),
    }));

    const q = query.trim().toLowerCase();
    const all = [...actions, ...monitorItems, ...nav];
    if (!q) return [...actions, ...monitorItems.slice(0, 8), ...nav];
    return all.filter(
      (item) =>
        item.label.toLowerCase().includes(q) ||
        (item.hint?.toLowerCase().includes(q) ?? false) ||
        (item.keywords?.toLowerCase().includes(q) ?? false) ||
        item.group.toLowerCase().includes(q),
    );
  }, [monitors, query, onClose, router, writable, resolvedTheme, setTheme]);

  useEffect(() => {
    setActiveIndex(0);
  }, [query]);

  useEffect(() => {
    if (!open) return;
    const activeEl = listRef.current?.querySelector<HTMLButtonElement>(
      `[data-palette-index="${activeIndex}"]`,
    );
    activeEl?.scrollIntoView({ block: "nearest" });
  }, [activeIndex, open]);

  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "ArrowDown") {
        e.preventDefault();
        setActiveIndex((prev) =>
          items.length ? (prev + 1) % items.length : 0,
        );
      } else if (e.key === "ArrowUp") {
        e.preventDefault();
        setActiveIndex((prev) =>
          items.length ? (prev - 1 + items.length) % items.length : 0,
        );
      } else if (e.key === "Enter") {
        e.preventDefault();
        const target = items[activeIndex];
        target?.onSelect();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [open, items, activeIndex]);

  if (!open) return null;

  const groups: PaletteItem["group"][] = ["Actions", "Monitors", "Pages"];

  return (
    <div
      ref={dialogRef}
      tabIndex={-1}
      className="fixed inset-0 z-[70] flex items-start justify-center pt-[13vh] px-4 focus:outline-none"
      role="dialog"
      aria-modal="true"
      aria-label="Command palette"
    >
      <div
        className="fixed inset-0 bg-black/30 dark:bg-black/65 backdrop-blur-[2px] animate-overlay-in"
        onClick={onClose}
      />
      <div className="relative z-10 w-full max-w-lg overflow-hidden rounded-2xl border border-border bg-surface shadow-[var(--shadow-lg)] animate-modal-in">
        <div className="flex items-center gap-2.5 border-b border-border px-4 py-3">
          <Search className="h-4 w-4 text-muted shrink-0" strokeWidth={1.6} />
          <input
            ref={inputRef}
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="Jump to monitor, page, or action..."
            aria-label="Search commands, pages, and monitors"
            className="w-full bg-transparent text-[14px] text-ink placeholder:text-muted focus:outline-none"
          />
          {query && (
            <button
              type="button"
              onClick={() => {
                setQuery("");
                inputRef.current?.focus();
              }}
              aria-label="Clear search"
              className="flex h-6 w-6 shrink-0 items-center justify-center rounded-md text-muted hover:bg-subtle hover:text-ink transition-colors duration-150 cursor-pointer"
            >
              <X className="h-3.5 w-3.5" strokeWidth={1.6} />
            </button>
          )}
          <kbd className="hidden sm:inline-flex items-center rounded-md border border-border bg-subtle px-1.5 py-0.5 font-mono text-[10px] text-muted">
            ESC
          </kbd>
        </div>

        <div
          ref={listRef}
          role="listbox"
          className="max-h-[380px] overflow-y-auto p-2"
        >
          {items.length === 0 ? (
            <div className="px-4 py-12 text-center text-[13px] text-muted">
              No matching commands, pages, or monitors.
            </div>
          ) : (
            groups.map((group) => {
              const groupItems = items.filter((i) => i.group === group);
              if (!groupItems.length) return null;
              return (
                <div key={group} className="mb-2 last:mb-0">
                  <div className="px-2.5 py-1.5 text-[10.5px] font-medium uppercase tracking-[0.06em] text-muted">
                    {group}
                  </div>
                  <div className="space-y-0.5">
                    {groupItems.map((item) => {
                      const flatIdx = items.indexOf(item);
                      const isActive = flatIdx === activeIndex;
                      return (
                        <button
                          key={item.id}
                          type="button"
                          role="option"
                          aria-selected={isActive}
                          data-palette-index={flatIdx}
                          onMouseEnter={() => setActiveIndex(flatIdx)}
                          onClick={item.onSelect}
                          className={cn(
                            "flex w-full items-center gap-3 rounded-xl px-2.5 py-2 text-left transition-colors duration-150 cursor-pointer",
                            isActive
                              ? "bg-subtle text-ink"
                              : "text-secondary hover:bg-subtle/60",
                          )}
                        >
                          <span
                            className={cn(
                              "flex h-7 w-7 shrink-0 items-center justify-center rounded-lg border transition-colors duration-150",
                              isActive
                                ? "border-border-strong bg-surface text-ink shadow-[var(--shadow-xs)]"
                                : "border-border bg-subtle/70 text-muted",
                            )}
                          >
                            {item.status ? (
                              <StatusDot
                                status={item.status}
                                size="sm"
                                pulse={false}
                              />
                            ) : (
                              item.icon
                            )}
                          </span>
                          <div className="min-w-0 flex-1">
                            <div className="truncate text-[13px] font-medium text-ink leading-4">
                              {item.label}
                            </div>
                            {item.hint && (
                              <div
                                className={cn(
                                  "mt-0.5 truncate text-[11.5px] text-muted leading-4",
                                  item.group === "Monitors" && "font-mono",
                                )}
                              >
                                {item.hint}
                              </div>
                            )}
                          </div>
                          {isActive && (
                            <CornerDownLeft
                              className="h-3.5 w-3.5 shrink-0 text-muted"
                              strokeWidth={1.6}
                            />
                          )}
                        </button>
                      );
                    })}
                  </div>
                </div>
              );
            })
          )}
        </div>

        <div className="flex items-center justify-between border-t border-border bg-subtle/40 px-4 py-2.5 text-[11px] text-muted">
          <div className="flex items-center gap-3.5">
            <span className="inline-flex items-center gap-1">
              <kbd className="font-mono text-[10px] px-1.5 py-0.5 rounded-md border border-border bg-surface text-secondary">
                ↑↓
              </kbd>
              Navigate
            </span>
            <span className="inline-flex items-center gap-1">
              <kbd className="font-mono text-[10px] px-1.5 py-0.5 rounded-md border border-border bg-surface text-secondary">
                ↵
              </kbd>
              Open
            </span>
          </div>
          <span className="font-medium text-secondary">Upzo Command</span>
        </div>
      </div>
    </div>
  );
}

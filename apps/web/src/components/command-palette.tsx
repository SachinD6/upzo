"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import { useRouter } from "next/navigation";
import {
  Activity,
  AlertTriangle,
  Bell,
  CalendarClock,
  CornerDownLeft,
  FileCode2,
  Globe,
  LayoutDashboard,
  Plus,
  Search,
  Settings,
} from "lucide-react";
import { api } from "@/lib/api";
import { cn, formatLatency } from "@/lib/utils";
import { StatusDot } from "@/components/ui/status-dot";
import type { Monitor } from "@/lib/types";

interface PaletteItem {
  id: string;
  group: "Pages" | "Monitors" | "Actions";
  label: string;
  hint?: string;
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
  const inputRef = useRef<HTMLInputElement>(null);
  const [query, setQuery] = useState("");
  const [monitors, setMonitors] = useState<Monitor[]>([]);
  const [activeIndex, setActiveIndex] = useState(0);

  useEffect(() => {
    if (!open) return;
    setQuery("");
    setActiveIndex(0);
    setTimeout(() => inputRef.current?.focus(), 10);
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

    const nav: PaletteItem[] = [
      {
        id: "nav-overview",
        group: "Pages",
        label: "Overview",
        hint: "Dashboard & KPIs",
        icon: <LayoutDashboard className="h-4 w-4" strokeWidth={1.5} />,
        onSelect: go("/"),
      },
      {
        id: "nav-monitors",
        group: "Pages",
        label: "Monitors",
        hint: "HTTP, TCP, DNS, TLS, heartbeat",
        icon: <Activity className="h-4 w-4" strokeWidth={1.5} />,
        onSelect: go("/monitors"),
      },
      {
        id: "nav-incidents",
        group: "Pages",
        label: "Incidents",
        hint: "Active & historical outages",
        icon: <AlertTriangle className="h-4 w-4" strokeWidth={1.5} />,
        onSelect: go("/incidents"),
      },
      {
        id: "nav-maintenance",
        group: "Pages",
        label: "Maintenance",
        hint: "Scheduled windows",
        icon: <CalendarClock className="h-4 w-4" strokeWidth={1.5} />,
        onSelect: go("/maintenance"),
      },
      {
        id: "nav-channels",
        group: "Pages",
        label: "Alert Channels",
        hint: "Telegram, Slack, Discord, Webhook, Email",
        icon: <Bell className="h-4 w-4" strokeWidth={1.5} />,
        onSelect: go("/channels"),
      },
      {
        id: "nav-status-pages",
        group: "Pages",
        label: "Status Pages",
        hint: "Public status branding & groups",
        icon: <Globe className="h-4 w-4" strokeWidth={1.5} />,
        onSelect: go("/status-pages"),
      },
      {
        id: "nav-config",
        group: "Pages",
        label: "YAML Config",
        hint: "Two-way config-as-code sync",
        icon: <FileCode2 className="h-4 w-4" strokeWidth={1.5} />,
        onSelect: go("/config"),
      },
      {
        id: "nav-settings",
        group: "Pages",
        label: "Settings",
        hint: "Probes, API keys & instance info",
        icon: <Settings className="h-4 w-4" strokeWidth={1.5} />,
        onSelect: go("/settings"),
      },
    ];

    const actions: PaletteItem[] = [
      {
        id: "act-new-monitor",
        group: "Actions",
        label: "Create new monitor",
        icon: <Plus className="h-4 w-4" strokeWidth={1.6} />,
        onSelect: go("/monitors?new=1"),
      },
      {
        id: "act-new-incident",
        group: "Actions",
        label: "Declare incident",
        icon: <Plus className="h-4 w-4" strokeWidth={1.6} />,
        onSelect: go("/incidents?new=1"),
      },
      {
        id: "act-new-maintenance",
        group: "Actions",
        label: "Schedule maintenance window",
        icon: <Plus className="h-4 w-4" strokeWidth={1.6} />,
        onSelect: go("/maintenance?new=1"),
      },
      {
        id: "act-new-channel",
        group: "Actions",
        label: "Add notification channel",
        icon: <Plus className="h-4 w-4" strokeWidth={1.6} />,
        onSelect: go("/channels?new=1"),
      },
    ];

    const monitorItems: PaletteItem[] = monitors.map((m) => ({
      id: `mon-${m.id}`,
      group: "Monitors",
      label: m.name,
      hint: `${m.target}${m.last_latency_ms !== null ? ` · ${formatLatency(m.last_latency_ms)}` : ""}`,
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
        item.group.toLowerCase().includes(q),
    );
  }, [monitors, query, onClose, router]);

  useEffect(() => {
    setActiveIndex(0);
  }, [query]);

  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        e.preventDefault();
        onClose();
      } else if (e.key === "ArrowDown") {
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
  }, [open, items, activeIndex, onClose]);

  if (!open) return null;

  const groups: PaletteItem["group"][] = ["Actions", "Monitors", "Pages"];

  return (
    <div
      className="fixed inset-0 z-[70] flex items-start justify-center pt-[14vh] px-4"
      role="dialog"
      aria-modal="true"
      aria-label="Command palette"
    >
      <div
        className="fixed inset-0 bg-black/35 dark:bg-black/65 backdrop-blur-[1px] animate-overlay-in"
        onClick={onClose}
      />
      <div className="relative z-10 w-full max-w-lg overflow-hidden rounded-xl border border-border bg-surface shadow-[var(--shadow-lg)] animate-fade-in">
        <div className="flex items-center gap-2.5 border-b border-border px-3.5 py-2.5">
          <Search className="h-4 w-4 text-muted shrink-0" strokeWidth={1.6} />
          <input
            ref={inputRef}
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="Jump to monitor, page, or action…"
            className="w-full bg-transparent text-sm text-ink placeholder:text-muted focus:outline-none"
          />
          <kbd className="hidden sm:inline-flex items-center rounded border border-border bg-subtle px-1.5 py-0.5 font-mono text-[10px] text-muted">
            ESC
          </kbd>
        </div>

        <div className="max-h-[360px] overflow-y-auto p-1.5">
          {items.length === 0 ? (
            <div className="px-4 py-10 text-center text-xs text-muted">
              No matching commands or monitors.
            </div>
          ) : (
            groups.map((group) => {
              const groupItems = items.filter((i) => i.group === group);
              if (!groupItems.length) return null;
              return (
                <div key={group} className="mb-1.5 last:mb-0">
                  <div className="px-2.5 py-1.5 text-[10px] font-medium uppercase tracking-wider text-muted">
                    {group}
                  </div>
                  {groupItems.map((item) => {
                    const flatIdx = items.indexOf(item);
                    const isActive = flatIdx === activeIndex;
                    return (
                      <button
                        key={item.id}
                        type="button"
                        onMouseEnter={() => setActiveIndex(flatIdx)}
                        onClick={item.onSelect}
                        className={cn(
                          "flex w-full items-center gap-2.5 rounded-lg px-2.5 py-2 text-left transition-colors cursor-pointer",
                          isActive ? "bg-subtle text-ink" : "text-secondary",
                        )}
                      >
                        <span className="flex h-5 w-5 shrink-0 items-center justify-center text-muted">
                          {item.status ? (
                            <StatusDot status={item.status} size="sm" pulse={false} />
                          ) : (
                            item.icon
                          )}
                        </span>
                        <div className="min-w-0 flex-1">
                          <div className="truncate text-[13px] font-medium text-ink">
                            {item.label}
                          </div>
                          {item.hint && (
                            <div className="truncate text-[11px] text-muted font-mono">
                              {item.hint}
                            </div>
                          )}
                        </div>
                        {isActive && (
                          <CornerDownLeft
                            className="h-3.5 w-3.5 shrink-0 text-muted"
                            strokeWidth={1.5}
                          />
                        )}
                      </button>
                    );
                  })}
                </div>
              );
            })
          )}
        </div>

        <div className="flex items-center justify-between border-t border-border bg-canvas/60 px-3.5 py-2 text-[11px] text-muted">
          <div className="flex items-center gap-3">
            <span>
              <kbd className="font-mono text-[10px] px-1 py-0.5 rounded border border-border bg-surface mr-1">
                ↑↓
              </kbd>
              Navigate
            </span>
            <span>
              <kbd className="font-mono text-[10px] px-1 py-0.5 rounded border border-border bg-surface mr-1">
                ↵
              </kbd>
              Open
            </span>
          </div>
          <span>Upzo Command</span>
        </div>
      </div>
    </div>
  );
}

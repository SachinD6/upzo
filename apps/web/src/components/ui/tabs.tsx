"use client";

import * as React from "react";
import { cn } from "@/lib/utils";

export interface UnderlineTabItem<T extends string = string> {
  id: T;
  label: string;
  count?: number;
  countVariant?: "neutral" | "up" | "degraded" | "down";
  icon?: React.ReactNode;
  disabled?: boolean;
}

export interface UnderlineTabsProps<T extends string = string> {
  items: UnderlineTabItem<T>[];
  value: T;
  onChange: (value: T) => void;
  title?: React.ReactNode;
  right?: React.ReactNode;
  ariaLabel?: string;
  className?: string;
}

const countVariantClasses: Record<
  NonNullable<UnderlineTabItem["countVariant"]>,
  string
> = {
  neutral: "bg-subtle text-muted",
  up: "bg-[var(--status-up-soft)] text-[var(--status-up-text)]",
  degraded: "bg-[var(--status-degraded-soft)] text-[var(--status-degraded-text)]",
  down: "bg-[var(--status-down-soft)] text-[var(--status-down-text)]",
};

function moveRovingFocus<T extends string>(
  e: React.KeyboardEvent,
  items: Array<{ id: T; disabled?: boolean }>,
  currentIndex: number,
  btnRefs: React.MutableRefObject<Array<HTMLButtonElement | null>>,
  onChange: (value: T) => void,
  vertical = false,
) {
  const enabledIndices = items
    .map((item, idx) => (item.disabled ? -1 : idx))
    .filter((idx) => idx !== -1);
  if (enabledIndices.length === 0) return;

  const pos = enabledIndices.indexOf(currentIndex);
  let targetIdx: number | undefined;

  if (e.key === "ArrowRight" || (vertical && e.key === "ArrowDown")) {
    targetIdx = enabledIndices[(pos + 1) % enabledIndices.length];
  } else if (e.key === "ArrowLeft" || (vertical && e.key === "ArrowUp")) {
    targetIdx =
      enabledIndices[(pos - 1 + enabledIndices.length) % enabledIndices.length];
  } else if (e.key === "Home") {
    targetIdx = enabledIndices[0];
  } else if (e.key === "End") {
    targetIdx = enabledIndices[enabledIndices.length - 1];
  }

  if (targetIdx === undefined) return;
  const targetItem = items[targetIdx];
  if (!targetItem) return;
  e.preventDefault();
  btnRefs.current[targetIdx]?.focus();
  onChange(targetItem.id);
}

export function UnderlineTabs<T extends string = string>({
  items,
  value,
  onChange,
  title,
  right,
  ariaLabel = "Section tabs",
  className,
}: UnderlineTabsProps<T>) {
  const tabRefs = React.useRef<Array<HTMLButtonElement | null>>([]);
  const hasActiveMatch = items.some((item) => item.id === value && !item.disabled);
  const firstEnabledIdx = items.findIndex((item) => !item.disabled);

  return (
    <div
      className={cn(
        "flex flex-wrap items-center justify-between gap-4 border-b border-border",
        className,
      )}
    >
      <div className="flex items-center gap-6 overflow-x-auto overflow-y-hidden [scrollbar-width:none] [&::-webkit-scrollbar]:hidden min-w-0">
        {title && (
          <h2 className="pb-3 text-[15px] font-semibold tracking-[-0.015em] text-ink shrink-0">
            {title}
          </h2>
        )}
        <div
          className="flex items-center gap-1"
          role="tablist"
          aria-label={ariaLabel}
        >
          {items.map((item, idx) => {
            const active = value === item.id;
            const variant = item.countVariant ?? "neutral";
            const tabIndex =
              active || (!hasActiveMatch && idx === firstEnabledIdx) ? 0 : -1;
            return (
              <button
                key={item.id}
                ref={(el) => {
                  tabRefs.current[idx] = el;
                }}
                type="button"
                role="tab"
                aria-selected={active}
                tabIndex={tabIndex}
                disabled={item.disabled}
                onClick={() => onChange(item.id)}
                onKeyDown={(e) =>
                  moveRovingFocus(e, items, idx, tabRefs, onChange, false)
                }
                className={cn(
                  "relative inline-flex items-center gap-1.5 px-2.5 pb-3 pt-0.5 text-[13px] font-medium whitespace-nowrap transition-colors duration-150 cursor-pointer select-none",
                  "focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--ring)] focus-visible:rounded-md",
                  "disabled:opacity-45 disabled:pointer-events-none",
                  active ? "text-ink" : "text-muted hover:text-secondary",
                )}
              >
                {item.icon && (
                  <span
                    className={cn(
                      "inline-flex shrink-0 transition-colors duration-150",
                      active ? "text-ink" : "text-muted",
                    )}
                  >
                    {item.icon}
                  </span>
                )}
                <span>{item.label}</span>
                {item.count !== undefined && item.count > 0 && (
                  <span
                    className={cn(
                      "ml-0.5 inline-flex h-[18px] min-w-[18px] items-center justify-center rounded-full px-1.5 font-mono text-[10px] font-medium tabular-nums",
                      countVariantClasses[variant],
                    )}
                  >
                    {item.count}
                  </span>
                )}
                <span
                  aria-hidden="true"
                  className={cn(
                    "pointer-events-none absolute inset-x-1 bottom-0 h-[2px] rounded-full transition-all duration-150",
                    active ? "bg-ink opacity-100" : "bg-transparent opacity-0",
                  )}
                />
              </button>
            );
          })}
        </div>
      </div>
      {right && <div className="pb-2.5 shrink-0">{right}</div>}
    </div>
  );
}

export interface SegmentedOption<T extends string = string> {
  id: T;
  label: string;
  icon?: React.ReactNode;
  count?: number;
  disabled?: boolean;
}

export interface SegmentedControlProps<T extends string = string> {
  options: SegmentedOption<T>[];
  value: T;
  onChange: (value: T) => void;
  size?: "xs" | "sm" | "md";
  fullWidth?: boolean;
  ariaLabel?: string;
  className?: string;
}

const segmentedSizeClasses: Record<
  NonNullable<SegmentedControlProps["size"]>,
  string
> = {
  xs: "h-6 px-2 text-[11.5px] gap-1",
  sm: "h-7 px-2.5 text-[12px] gap-1.5",
  md: "h-8 px-3 text-[13px] gap-1.5",
};

export function SegmentedControl<T extends string = string>({
  options,
  value,
  onChange,
  size = "sm",
  fullWidth = false,
  ariaLabel = "View options",
  className,
}: SegmentedControlProps<T>) {
  const radioRefs = React.useRef<Array<HTMLButtonElement | null>>([]);
  const hasActiveMatch = options.some(
    (opt) => opt.id === value && !opt.disabled,
  );
  const firstEnabledIdx = options.findIndex((opt) => !opt.disabled);

  return (
    <div
      role="radiogroup"
      aria-label={ariaLabel}
      className={cn(
        "inline-flex items-center rounded-lg border border-border bg-subtle p-0.5",
        fullWidth && "flex w-full",
        className,
      )}
    >
      {options.map((opt, idx) => {
        const active = value === opt.id;
        const tabIndex =
          active || (!hasActiveMatch && idx === firstEnabledIdx) ? 0 : -1;
        return (
          <button
            key={opt.id}
            ref={(el) => {
              radioRefs.current[idx] = el;
            }}
            type="button"
            role="radio"
            aria-checked={active}
            tabIndex={tabIndex}
            disabled={opt.disabled}
            onClick={() => onChange(opt.id)}
            onKeyDown={(e) =>
              moveRovingFocus(e, options, idx, radioRefs, onChange, true)
            }
            className={cn(
              "inline-flex items-center justify-center rounded-[6px] font-medium whitespace-nowrap transition-all duration-150 cursor-pointer select-none",
              "focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--ring)]",
              "disabled:opacity-45 disabled:pointer-events-none active:scale-[0.985]",
              fullWidth && "flex-1",
              segmentedSizeClasses[size],
              active
                ? "bg-surface text-ink shadow-[var(--shadow-pill)]"
                : "text-secondary hover:text-ink",
            )}
          >
            {opt.icon && (
              <span className="inline-flex shrink-0">{opt.icon}</span>
            )}
            <span>{opt.label}</span>
            {opt.count !== undefined && (
              <span
                className={cn(
                  "font-mono text-[10px] tabular-nums",
                  active ? "text-secondary" : "text-muted",
                )}
              >
                {opt.count}
              </span>
            )}
          </button>
        );
      })}
    </div>
  );
}

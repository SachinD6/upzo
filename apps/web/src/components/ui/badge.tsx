import * as React from "react";
import { cn } from "@/lib/utils";

export type BadgeVariant =
  | "neutral"
  | "up"
  | "degraded"
  | "down"
  | "maintenance"
  | "paused";

const badgeVariants: Record<BadgeVariant, string> = {
  neutral: "bg-subtle text-secondary border-border",
  up: "bg-[var(--status-up-soft)] text-[var(--status-up-text)] border-[var(--status-up-border)]",
  degraded:
    "bg-[var(--status-degraded-soft)] text-[var(--status-degraded-text)] border-[var(--status-degraded-border)]",
  down: "bg-[var(--status-down-soft)] text-[var(--status-down-text)] border-[var(--status-down-border)]",
  maintenance:
    "bg-[var(--status-maintenance-soft)] text-[var(--status-maintenance-text)] border-[var(--status-maintenance-border)]",
  paused:
    "bg-[var(--status-paused-soft)] text-[var(--status-paused-text)] border-[var(--status-paused-border)]",
};

const dotVariants: Record<BadgeVariant, string> = {
  neutral: "bg-muted",
  up: "bg-[var(--status-up)]",
  degraded: "bg-[var(--status-degraded)]",
  down: "bg-[var(--status-down)]",
  maintenance: "bg-[var(--status-maintenance)]",
  paused: "bg-[var(--status-paused)]",
};

export interface BadgeProps {
  children: React.ReactNode;
  variant?: BadgeVariant;
  dot?: boolean;
  className?: string;
}

export function Badge({
  children,
  variant = "neutral",
  dot = false,
  className,
}: BadgeProps) {
  return (
    <span
      className={cn(
        "inline-flex items-center gap-1.5 rounded-full border px-2.5 py-0.5 text-[11px] font-medium leading-4 tracking-[0.005em] whitespace-nowrap transition-colors duration-150",
        badgeVariants[variant],
        className,
      )}
    >
      {dot && (
        <span
          aria-hidden="true"
          className={cn("h-1.5 w-1.5 shrink-0 rounded-full", dotVariants[variant])}
        />
      )}
      {children}
    </span>
  );
}

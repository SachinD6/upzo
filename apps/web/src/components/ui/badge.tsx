import { cn } from "@/lib/utils";

type BadgeVariant =
  | "neutral"
  | "up"
  | "degraded"
  | "down"
  | "maintenance"
  | "paused";

const badgeVariants: Record<BadgeVariant, string> = {
  neutral: "bg-subtle text-secondary border-border",
  up: "bg-[var(--status-up-soft)] text-[var(--status-up)] border-[var(--status-up-border)]",
  degraded:
    "bg-[var(--status-degraded-soft)] text-[var(--status-degraded)] border-[var(--status-degraded-border)]",
  down: "bg-[var(--status-down-soft)] text-[var(--status-down)] border-[var(--status-down-border)]",
  maintenance:
    "bg-[var(--status-maintenance-soft)] text-[var(--status-maintenance)] border-[var(--status-maintenance-border)]",
  paused:
    "bg-[var(--status-paused-soft)] text-[var(--status-paused)] border-[var(--status-paused-border)]",
};

export function Badge({
  children,
  variant = "neutral",
  className,
}: {
  children: React.ReactNode;
  variant?: BadgeVariant;
  className?: string;
}) {
  return (
    <span
      className={cn(
        "inline-flex items-center gap-1 rounded-full border px-2 py-0.5 text-[11px] font-medium leading-4 whitespace-nowrap",
        badgeVariants[variant],
        className,
      )}
    >
      {children}
    </span>
  );
}

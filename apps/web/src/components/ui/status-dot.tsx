import { cn } from "@/lib/utils";
import { getMonitorStatusMeta } from "@/lib/status";
import type { MonitorStatus } from "@/lib/types";

export interface StatusDotProps {
  status?: MonitorStatus | string;
  pulse?: boolean;
  size?: "xs" | "sm" | "md";
  className?: string;
}

export function StatusDot({
  status,
  pulse,
  size = "sm",
  className,
}: StatusDotProps) {
  const meta = getMonitorStatusMeta(status);
  const shouldPulse = pulse ?? (status === "down" || status === "degraded");
  const sizeClass =
    size === "xs"
      ? "h-1.5 w-1.5"
      : size === "md"
        ? "h-2.5 w-2.5"
        : "h-2 w-2";

  return (
    <span
      className={cn(
        "relative inline-flex shrink-0 items-center justify-center",
        sizeClass,
        className,
      )}
      aria-label={meta.label}
    >
      {shouldPulse && (
        <span
          aria-hidden="true"
          className={cn(
            "absolute inline-flex h-full w-full rounded-full opacity-75 animate-upzo-ping",
            meta.dotColor,
          )}
        />
      )}
      <span
        className={cn(
          "relative inline-flex h-full w-full rounded-full",
          meta.dotColor,
        )}
      />
    </span>
  );
}

export interface StatusPillProps {
  status?: MonitorStatus | string;
  label?: string;
  className?: string;
  pulse?: boolean;
}

export function StatusPill({
  status,
  label,
  className,
  pulse,
}: StatusPillProps) {
  const meta = getMonitorStatusMeta(status);
  return (
    <span
      className={cn(
        "inline-flex items-center gap-1.5 rounded-full border px-2.5 py-0.5 text-[11px] font-medium leading-4 tracking-[0.005em] whitespace-nowrap transition-colors duration-150",
        meta.bgColor,
        meta.borderColor,
        meta.textColor,
        className,
      )}
    >
      <StatusDot status={status} size="xs" pulse={pulse ?? status === "down"} />
      {label ?? meta.label}
    </span>
  );
}

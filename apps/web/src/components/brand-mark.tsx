import { cn } from "@/lib/utils";

export function BrandMark({
  className,
  size = 22,
}: {
  className?: string;
  size?: number;
}) {
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 32 32"
      fill="none"
      aria-hidden="true"
      className={cn("shrink-0", className)}
    >
      <rect width="32" height="32" rx="8.5" className="fill-ink" />
      <rect
        x="7.5"
        y="13"
        width="4.4"
        height="11"
        rx="2.2"
        fill="var(--canvas)"
        fillOpacity="0.62"
      />
      <rect
        x="13.8"
        y="9"
        width="4.4"
        height="15"
        rx="2.2"
        fill="var(--status-up)"
      />
      <rect
        x="20.1"
        y="7"
        width="4.4"
        height="17"
        rx="2.2"
        fill="var(--canvas)"
      />
    </svg>
  );
}

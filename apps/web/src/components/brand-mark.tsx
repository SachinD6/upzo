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
      <path
        d="M9.5 9.5V16.8C9.5 20.5 12.4 23.2 16 23.2C19.6 23.2 22.5 20.5 22.5 16.8V15.5"
        stroke="var(--canvas)"
        strokeWidth="3.6"
        strokeLinecap="round"
      />
      <circle cx="22.5" cy="9.7" r="2.7" fill="var(--status-up)" />
    </svg>
  );
}

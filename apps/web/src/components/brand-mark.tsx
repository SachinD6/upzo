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
      viewBox="0 0 24 24"
      fill="none"
      aria-hidden="true"
      className={cn("shrink-0", className)}
    >
      <rect
        x="2"
        y="2"
        width="20"
        height="20"
        rx="5.5"
        className="fill-ink"
      />
      <path
        d="M6.5 13.5H9.2L10.9 8.2L13.3 15.8L15 11.5H17.5"
        stroke="var(--canvas)"
        strokeWidth="1.9"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
      <circle cx="17.5" cy="11.5" r="1.4" fill="var(--status-up)" />
    </svg>
  );
}

import { cn } from "@/utils/cn";

const circumference = 2 * Math.PI * 16;

export function TaskProgressRing({ percent }: { percent?: number }) {
  return (
    <svg
      aria-hidden="true"
      className={cn(
        "pointer-events-none absolute inset-0 m-auto size-9 -rotate-90 text-brand-500",
        percent === undefined && "motion-safe:animate-spin",
      )}
      viewBox="0 0 36 36"
      fill="none"
      stroke="currentColor"
      strokeWidth="2.25"
    >
      <circle cx="18" cy="18" r="16" opacity="0.18" />
      <circle
        cx="18"
        cy="18"
        r="16"
        strokeLinecap="round"
        strokeDasharray={circumference}
        strokeDashoffset={circumference * (1 - (percent ?? 30) / 100)}
        className="motion-safe:transition-[stroke-dashoffset] duration-300"
      />
    </svg>
  );
}

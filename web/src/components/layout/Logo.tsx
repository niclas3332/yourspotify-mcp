import { cn } from "@/lib/utils";

/** Wordmark: three level bars (a VU meter) and the app name. */
export function Logo({ className }: { className?: string }) {
  return (
    <span className={cn("inline-flex items-center gap-2.5", className)}>
      <svg viewBox="0 0 24 24" className="size-6 shrink-0" aria-hidden>
        <rect
          x="2"
          y="10"
          width="5"
          height="12"
          rx="1.5"
          className="fill-primary"
        />
        <rect
          x="9.5"
          y="4"
          width="5"
          height="18"
          rx="1.5"
          className="fill-primary"
        />
        <rect
          x="17"
          y="13"
          width="5"
          height="9"
          rx="1.5"
          className="fill-primary opacity-60"
        />
      </svg>
      <span className="display text-[1.35rem] font-bold tracking-tight">
        your spotify
      </span>
    </span>
  );
}

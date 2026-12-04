import type { ReactNode } from "react";
import { cn } from "@/lib/utils";

/** Small status label (gelöscht, +3, −2 …). */
export function Badge({
  children,
  tone = "muted",
}: {
  children: ReactNode;
  tone?: "muted" | "bad" | "good";
}) {
  return (
    <span
      className={cn(
        "inline-flex items-center rounded-md px-1.5 py-0.5 text-xs leading-4 font-medium whitespace-nowrap",
        tone === "bad" && "bg-bad/10 text-bad",
        tone === "good" && "bg-good/10 text-good",
        tone === "muted" && "bg-muted text-muted-foreground",
      )}
    >
      {children}
    </span>
  );
}

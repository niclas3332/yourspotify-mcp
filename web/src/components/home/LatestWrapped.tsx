import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import { ChevronRight } from "lucide-react";
import { api } from "@/api/endpoints";
import { WrappedArt } from "@/components/wrapped/WrappedCard";
import { formatWrappedPeriod } from "@/lib/wrapped";

/**
 * Banner for the newest Wrapped on the start page (nothing when there is
 * none). The whole banner opens the Wrapped.
 */
export function LatestWrapped() {
  const { t } = useTranslation("home");
  const q = useQuery({ queryKey: ["wrapped"], queryFn: api.wrappedList });
  const w = q.data?.[0];
  if (!w) return null;
  const period = formatWrappedPeriod(w.periodFrom, w.periodTo);
  return (
    <Link
      to={`/wrapped/${encodeURIComponent(w.id)}`}
      className="group relative flex items-center gap-4 overflow-hidden rounded-xl border bg-[#1b0f3b] p-3 pr-4 text-white transition-colors hover:bg-[#241452] sm:gap-5"
    >
      <span
        aria-hidden
        className="pointer-events-none absolute -top-16 -left-10 size-48 rounded-full bg-[#ff3d8b] opacity-40 blur-3xl"
      />
      <WrappedArt
        entry={w}
        className="relative size-16 shrink-0 rounded-lg sm:size-20"
      />
      <div className="relative min-w-0 flex-1">
        <p className="text-xs font-medium tracking-wide text-white/70 uppercase">
          {t("latestWrapped.label")}
        </p>
        <p className="display truncate text-xl font-bold sm:text-2xl">
          {w.title}
        </p>
        <p className="truncate text-sm text-white/75">
          {w.summary || period || t("latestWrapped.fallback")}
        </p>
      </div>
      <ChevronRight
        className="relative size-5 shrink-0 text-white/70 transition-transform group-hover:translate-x-0.5"
        aria-hidden
      />
    </Link>
  );
}

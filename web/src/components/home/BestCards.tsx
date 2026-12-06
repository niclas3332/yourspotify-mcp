import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { api } from "@/api/endpoints";
import type { SpotifyImage } from "@/api/types";
import { Cover, PlayCover } from "@/components/Cover";
import { ArtistLink, TrackLink } from "@/components/Links";
import { ErrorState } from "@/components/States";
import { Skeleton } from "@/components/ui/skeleton";
import { useIntervalQuery } from "@/hooks/use-interval-query";
import { formatMinutes, formatNumber, pickImage } from "@/lib/format";
import { cn } from "@/lib/utils";

/**
 * Feature card: large artwork with a blurred copy of it as backdrop,
 * the name in display type and two or three figures.
 */
function FeatureCard({
  label,
  images,
  art,
  title,
  subtitle,
  facts,
  loading,
  error,
  onRetry,
  empty,
  className,
}: {
  label: string;
  images?: SpotifyImage[];
  art: ReactNode;
  title?: ReactNode;
  subtitle?: ReactNode;
  facts: { value: string; label: string }[];
  loading: boolean;
  error: unknown;
  onRetry: () => void;
  empty: boolean;
  className?: string;
}) {
  const { t } = useTranslation("home");
  const backdrop = pickImage(images, 64);
  return (
    <section
      aria-label={label}
      className={cn(
        "bg-card relative isolate flex min-h-full flex-col overflow-hidden rounded-xl border",
        className,
      )}
    >
      {backdrop && !loading && (
        <img
          src={backdrop}
          alt=""
          aria-hidden
          className="pointer-events-none absolute inset-0 -z-10 size-full scale-125 object-cover opacity-25 blur-3xl saturate-150 dark:opacity-30"
        />
      )}
      <div className="flex flex-1 flex-col gap-5 p-5">
        <h2 className="text-muted-foreground text-sm font-medium">{label}</h2>
        {error ? (
          <ErrorState error={error} retry={onRetry} />
        ) : loading ? (
          <div className="flex flex-col gap-4">
            <Skeleton className="aspect-square w-full max-w-56 rounded-lg" />
            <Skeleton className="h-8 w-3/4" />
            <Skeleton className="h-4 w-1/2" />
          </div>
        ) : empty ? (
          <p className="text-muted-foreground text-sm">
            {t("bestCards.empty")}
          </p>
        ) : (
          <div className="flex flex-1 flex-col gap-5 sm:flex-row sm:items-end lg:flex-col lg:items-start">
            {art}
            <div className="min-w-0">
              <p className="display line-clamp-2 text-3xl font-bold break-words">
                {title}
              </p>
              {subtitle && (
                <p className="text-muted-foreground mt-1.5 truncate text-[15px]">
                  {subtitle}
                </p>
              )}
              <dl className="mt-4 flex flex-wrap gap-x-6 gap-y-2">
                {facts.map((f) => (
                  <div key={f.label}>
                    <dt className="text-muted-foreground text-xs">{f.label}</dt>
                    <dd className="text-lg font-semibold">{f.value}</dd>
                  </div>
                ))}
              </dl>
            </div>
          </div>
        )}
      </div>
    </section>
  );
}

export function BestArtistCard({ className }: { className?: string }) {
  const { t } = useTranslation("home");
  const q = useIntervalQuery(["top-artists", 1], (i) =>
    api.topArtists(i.start, i.end, 1, 0),
  );
  const best = q.data?.[0];
  return (
    <FeatureCard
      label={t("bestCards.bestArtist")}
      className={className}
      loading={q.isLoading}
      error={q.error}
      onRetry={q.refetch}
      empty={!best}
      images={best?.artist.images}
      art={
        best && (
          <Cover
            images={best.artist.images}
            size={176}
            kind="artist"
            alt={best.artist.name}
            className={cn(
              "shadow-xl transition-opacity",
              q.stale && "opacity-50",
            )}
          />
        )
      }
      title={best && <ArtistLink artist={best.artist} />}
      subtitle={best?.artist.genres.slice(0, 3).join(", ")}
      facts={
        best
          ? [
              {
                value: formatNumber(best.count),
                label: t("bestCards.timesPlayed"),
              },
              {
                value: formatMinutes(best.duration_ms),
                label: t("bestCards.minutes"),
              },
              {
                value: formatNumber(best.differents),
                label: t("bestCards.differentSongs"),
              },
            ]
          : []
      }
    />
  );
}

export function BestSongCard({ className }: { className?: string }) {
  const { t } = useTranslation("home");
  const q = useIntervalQuery(["top-songs", 1], (i) =>
    api.topSongs(i.start, i.end, 1, 0),
  );
  const best = q.data?.[0];
  return (
    <FeatureCard
      label={t("bestCards.bestSong")}
      className={className}
      loading={q.isLoading}
      error={q.error}
      onRetry={q.refetch}
      empty={!best}
      images={best?.album.images}
      art={
        best && (
          <PlayCover
            trackId={best.track.id}
            trackName={best.track.name}
            images={best.album.images}
            size={176}
            alt={t("bestCards.coverOf", { name: best.album.name })}
            className={cn(
              "rounded-[6px] shadow-xl transition-opacity",
              q.stale && "opacity-50",
            )}
          />
        )
      }
      title={best && <TrackLink track={best.track} />}
      subtitle={best && <ArtistLink artist={best.artist} />}
      facts={
        best
          ? [
              {
                value: formatNumber(best.count),
                label: t("bestCards.timesPlayed"),
              },
              {
                value: formatMinutes(best.duration_ms),
                label: t("bestCards.minutes"),
              },
            ]
          : []
      }
    />
  );
}

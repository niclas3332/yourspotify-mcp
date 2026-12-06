import { useQuery } from "@tanstack/react-query";
import { ExternalLink, Waypoints } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import { api } from "@/api/endpoints";
import { Cover } from "@/components/Cover";
import { Panel } from "@/components/Panel";
import { DateFormatter } from "@/lib/date";
import { formatNumber, imageFromUrl } from "@/lib/format";
import {
  historyLines,
  skipRateText,
  sourceDetailHref,
  sourceLink,
  sourceName,
  typeLabel,
} from "@/lib/sources";

/**
 * "Quellen" on the song page: where the song is played and where it is
 * skipped (per source), plus the data export split into chosen vs passive.
 * Parts without data are hidden; without any data the card is hidden.
 */
export function TrackSourcesCard({ trackId }: { trackId: string }) {
  const { t } = useTranslation("entity");
  const q = useQuery({
    queryKey: ["track-sources", trackId],
    queryFn: () => api.trackSources(trackId),
  });
  const data = q.data;
  if (!data) return null;

  const sources = data.sources.filter((s) => s.plays > 0 || s.events > 0);
  const lines = historyLines(data.history);
  if (sources.length === 0 && lines.length === 0) return null;

  return (
    <Panel
      title={t("trackSources.title")}
      description={t("trackSources.description")}
      className="mt-5"
    >
      <div className="grid gap-6 lg:grid-cols-[minmax(0,3fr)_minmax(0,2fr)]">
        {sources.length > 0 && (
          <section
            aria-label={t("trackSources.title")}
            className="grid content-start gap-2"
          >
            <ul className="grid grid-cols-[minmax(0,1fr)] gap-1">
              {sources.map((s, i) => {
                const link = sourceLink(s);
                const name = sourceName(s);
                const skips = skipRateText(s.skips, s.events);
                return (
                  <li
                    key={`${s.uri}-${i}`}
                    className="flex items-center gap-3 py-1"
                  >
                    {s.type === "none" || !s.image ? (
                      <span
                        className="bg-muted text-muted-foreground flex size-10 shrink-0 items-center justify-center rounded-[6px]"
                        aria-hidden
                      >
                        <Waypoints className="size-4" />
                      </span>
                    ) : (
                      <Cover
                        images={imageFromUrl(s.image)}
                        size={40}
                        kind={s.type === "artist" ? "artist" : "album"}
                      />
                    )}
                    <div className="min-w-0 flex-1">
                      <span className="flex max-w-full items-center gap-1">
                        <Link
                          to={sourceDetailHref(s.uri)}
                          className="truncate font-medium hover:underline"
                          title={t("trackSources.details", { name })}
                        >
                          {name}
                        </Link>
                        {link?.external && (
                          <a
                            href={link.href}
                            target="_blank"
                            rel="noreferrer"
                            className="text-muted-foreground hover:text-foreground shrink-0"
                            title={t("trackSources.openInSpotify")}
                          >
                            <ExternalLink className="size-3.5" aria-hidden />
                            <span className="sr-only">
                              {t("trackSources.openNameInSpotify", { name })}
                            </span>
                          </a>
                        )}
                      </span>
                      <span className="text-muted-foreground block text-xs">
                        {name !== typeLabel(s.type) && (
                          <>{typeLabel(s.type)} · </>
                        )}
                        {t("trackSources.plays", {
                          count: s.plays,
                          n: formatNumber(s.plays),
                        })}
                        {s.events > 0 && (
                          <>
                            {" · "}
                            {t("trackSources.measured", {
                              count: s.events,
                              n: formatNumber(s.events),
                            })}
                          </>
                        )}
                      </span>
                    </div>
                    {skips && (
                      <span className="tabular text-muted-foreground shrink-0 text-right text-xs sm:text-sm">
                        {skips}
                      </span>
                    )}
                  </li>
                );
              })}
            </ul>
            {data.unknownPlays > 0 && (
              <p className="text-muted-foreground text-xs">
                {data.contextSince
                  ? t("trackSources.unknownPlaysSince", {
                      count: data.unknownPlays,
                      n: formatNumber(data.unknownPlays),
                      date: DateFormatter.dayMonthYear(
                        new Date(data.contextSince),
                      ),
                    })
                  : t("trackSources.unknownPlays", {
                      count: data.unknownPlays,
                      n: formatNumber(data.unknownPlays),
                    })}
              </p>
            )}
          </section>
        )}

        {lines.length > 0 && (
          <section
            aria-labelledby="track-history"
            className="bg-muted/60 grid content-start gap-2 rounded-lg px-4 py-3"
          >
            <h3 id="track-history" className="text-sm font-semibold">
              {t("trackSources.historyTitle")}
            </h3>
            <dl className="grid gap-1.5 text-sm">
              {lines.map((l) => (
                <div
                  key={l.label}
                  className="flex flex-wrap items-baseline justify-between gap-x-3"
                >
                  <dt className="text-muted-foreground">{l.label}</dt>
                  <dd className="tabular font-medium">{l.value}</dd>
                </div>
              ))}
            </dl>
            <p className="text-muted-foreground text-xs">
              {t("trackSources.historyHint")}
            </p>
          </section>
        )}
      </div>
    </Panel>
  );
}

import { useState } from "react";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Link, useSearchParams } from "react-router";
import { ChevronDown, History, Trophy } from "lucide-react";
import { ApiError } from "@/api/client";
import { api } from "@/api/endpoints";
import type {
  SpotifyTopEntry,
  SpotifyTopKind,
  SpotifyTopRange,
  SpotifyTopSnapshot,
} from "@/api/types";
import { PlayCover } from "@/components/Cover";
import { ArtistLinks } from "@/components/Links";
import { PageHeader } from "@/components/PageHeader";
import { Panel } from "@/components/Panel";
import { SpotifyReconnect } from "@/components/SpotifyReconnect";
import { EmptyState, ErrorState, Spinner } from "@/components/States";
import { Button } from "@/components/ui/button";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { useApp } from "@/context/app-context";
import { DateFormatter } from "@/lib/date";
import { imageFromUrl } from "@/lib/format";
import {
  changeSummary,
  kindOptions,
  parseKind,
  parseRange,
  parseSnapshot,
  rankChange,
  rankChangeLabel,
  rankChangeText,
  rangeOptions,
  type RankChange,
} from "@/lib/spotify-top";
import { cn } from "@/lib/utils";
import { Segmented } from "@/pages/settings/parts";

const day = (iso: string) => DateFormatter.dayMonthYear(new Date(iso));

export default function SpotifyTop() {
  const { t } = useTranslation("spotifyTop");
  const { guest } = useApp();
  const [params, setParams] = useSearchParams();
  const kind = parseKind(params.get("kind"));
  const range = parseRange(params.get("range"));
  const snapshot = parseSnapshot(params.get("snapshot"));

  const update = (patch: {
    kind?: SpotifyTopKind;
    range?: SpotifyTopRange;
    snapshot?: number | null;
  }) => {
    const next = new URLSearchParams(params);
    if (patch.kind) next.set("kind", patch.kind);
    if (patch.range) next.set("range", patch.range);
    // Another list has other snapshots: kind/range changes go back to the newest.
    if (patch.kind || patch.range || patch.snapshot === null)
      next.delete("snapshot");
    else if (patch.snapshot !== undefined)
      next.set("snapshot", String(patch.snapshot));
    setParams(next, { replace: true });
  };

  const q = useQuery({
    queryKey: ["spotify-top", kind, range, snapshot ?? "latest"],
    queryFn: () => api.spotifyTop(kind, range, snapshot),
    placeholderData: keepPreviousData,
    retry: (count, err) =>
      !(err instanceof ApiError && err.status === 404) && count < 1,
  });
  const data = q.data;
  const current = data?.current ?? null;
  // Snapshots are newest first: the one after the current is the previous one.
  const index =
    current && data ? data.snapshots.findIndex((s) => s.id === current.id) : -1;
  const hasPrevious = index >= 0 && index < (data?.snapshots.length ?? 0) - 1;
  const notFound = q.error instanceof ApiError && q.error.status === 404;

  return (
    <>
      <PageHeader
        title={t("title")}
        subtitle={t("subtitle")}
        showInterval={false}
      />

      <div className="grid gap-6">
        <div className="flex flex-wrap items-center gap-3">
          <Segmented
            label={t("kind.label")}
            value={kind}
            options={kindOptions()}
            onChange={(v) => update({ kind: v })}
          />
          <Segmented
            label={t("range.label")}
            value={range}
            options={rangeOptions()}
            onChange={(v) => update({ range: v })}
          />
        </div>

        {data &&
          data.missingScopes.length > 0 &&
          (guest ? (
            <p className="bg-muted text-muted-foreground rounded-lg px-4 py-2.5 text-sm">
              {t("missingScopeGuest", {
                scopes: data.missingScopes.join(", "),
              })}
            </p>
          ) : (
            <SpotifyReconnect
              missingScopes={data.missingScopes}
              text={t("missingScope")}
            />
          ))}

        {q.isLoading && <Spinner className="py-16" />}

        {notFound && (
          <Panel>
            <EmptyState
              title={t("notFound.title")}
              action={
                <Button
                  variant="outline"
                  onClick={() => update({ snapshot: null })}
                >
                  {t("notFound.showNewest")}
                </Button>
              }
            >
              {t("notFound.text")}
            </EmptyState>
          </Panel>
        )}
        {q.error && !notFound && !data && (
          <ErrorState error={q.error} retry={() => void q.refetch()} />
        )}

        {data && !notFound && current === null && (
          <Panel>
            <EmptyState
              icon={<History className="size-6" />}
              title={t("noList.title")}
            >
              {t("noList.text")}
            </EmptyState>
          </Panel>
        )}

        {data && !notFound && current && (
          <div
            className={cn(
              "grid gap-6 transition-opacity",
              q.isPlaceholderData && "opacity-60",
            )}
          >
            <SnapshotPicker
              snapshots={data.snapshots}
              current={current}
              onPick={(id) =>
                update({ snapshot: id === data.snapshots[0]?.id ? null : id })
              }
            />

            <Panel
              title={
                kind === "tracks"
                  ? t("listTitle.tracks")
                  : t("listTitle.artists")
              }
              description={
                <Summary entries={data.entries} hasPrevious={hasPrevious} />
              }
              bodyClassName="px-2 sm:px-3"
            >
              {data.entries.length === 0 ? (
                <EmptyState title={t("emptyList")} />
              ) : (
                <EntryList
                  entries={data.entries}
                  kind={kind}
                  hasPrevious={hasPrevious}
                />
              )}
            </Panel>

            {data.dropped.length > 0 && (
              <Dropped entries={data.dropped} kind={kind} />
            )}
          </div>
        )}
      </div>
    </>
  );
}

function SnapshotPicker({
  snapshots,
  current,
  onPick,
}: {
  snapshots: SpotifyTopSnapshot[];
  current: SpotifyTopSnapshot;
  onPick: (id: number) => void;
}) {
  const { t } = useTranslation("spotifyTop");
  const newest = snapshots[0]?.id === current.id;
  return (
    <div className="bg-card grid gap-2 rounded-xl border px-5 py-4">
      <div className="flex flex-wrap items-center gap-3">
        <span className="text-sm font-medium" id="snapshot-label">
          {t("snapshot.label")}
        </span>
        <Select
          value={String(current.id)}
          onValueChange={(v) => onPick(Number(v))}
        >
          <SelectTrigger className="w-56" aria-labelledby="snapshot-label">
            <SelectValue />
          </SelectTrigger>
          <SelectContent position="popper">
            {snapshots.map((s, i) => (
              <SelectItem key={s.id} value={String(s.id)}>
                {day(s.takenAt)}
                {i === 0 ? ` ${t("snapshot.newest")}` : ""}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        <span className="text-muted-foreground text-sm">
          {newest ? t("snapshot.unchangedUntil") : t("snapshot.validUntil")}{" "}
          {DateFormatter.dateTime(new Date(current.lastCheckedAt))}
        </span>
      </div>
      <p className="text-muted-foreground text-xs">
        {t("snapshot.hint")}
        {snapshots.length > 1 &&
          ` ${t("snapshot.saved", { count: snapshots.length })}`}
      </p>
    </div>
  );
}

function Summary({
  entries,
  hasPrevious,
}: {
  entries: SpotifyTopEntry[];
  hasPrevious: boolean;
}) {
  const { t } = useTranslation("spotifyTop");
  if (!hasPrevious) return <>{t("summary.first")}</>;
  const s = changeSummary(entries, true);
  return <>{t("summary.changes", s)}</>;
}

function ChangeBadge({ change }: { change: RankChange }) {
  const text = rankChangeText(change);
  if (!text) return null;
  return (
    <span
      className={cn(
        "tabular inline-flex min-w-9 justify-center rounded-md px-1.5 py-0.5 text-xs font-medium",
        change.type === "up" && "text-good bg-good/10",
        change.type === "down" && "text-bad bg-bad/10",
        change.type === "new" && "bg-signal-soft text-signal",
        change.type === "same" && "text-muted-foreground bg-muted",
      )}
      title={rankChangeLabel(change)}
    >
      <span aria-hidden>{text}</span>
      <span className="sr-only">{rankChangeLabel(change)}</span>
    </span>
  );
}

function EntryName({
  entry,
  kind,
}: {
  entry: SpotifyTopEntry;
  kind: SpotifyTopKind;
}) {
  const href =
    kind === "tracks"
      ? `/song/${encodeURIComponent(entry.id)}`
      : `/artist/${encodeURIComponent(entry.id)}`;
  return (
    <div className="min-w-0 flex-1">
      <span className="block truncate font-medium">
        <Link to={href} className="hover:underline">
          {entry.name}
        </Link>
      </span>
      {kind === "tracks" && entry.artists.length > 0 && (
        <ArtistLinks
          artists={entry.artists}
          className="text-muted-foreground block truncate text-sm"
        />
      )}
    </div>
  );
}

function EntryList({
  entries,
  kind,
  hasPrevious,
}: {
  entries: SpotifyTopEntry[];
  kind: SpotifyTopKind;
  hasPrevious: boolean;
}) {
  const { t } = useTranslation("spotifyTop");
  return (
    <ol className="grid grid-cols-[minmax(0,1fr)] gap-0.5">
      {entries.map((e) => (
        <li
          key={`${e.rank}-${e.id}`}
          className="hover:bg-accent/60 flex items-center gap-3 rounded-lg px-2 py-2"
        >
          <span className="tabular w-7 shrink-0 text-right text-sm font-semibold">
            {e.rank}
          </span>
          {hasPrevious && (
            <span className="w-11 shrink-0">
              <ChangeBadge change={rankChange(e, true)} />
            </span>
          )}
          <PlayCover
            trackId={e.id}
            trackName={e.name}
            images={imageFromUrl(e.image)}
            size={40}
            kind={kind === "artists" ? "artist" : "album"}
          />
          <EntryName entry={e} kind={kind} />
          <div className="text-muted-foreground hidden shrink-0 text-right text-xs sm:block">
            <span className="inline-flex items-center gap-1">
              <Trophy className="size-3" aria-hidden />
              {t("entry.bestRank", { rank: e.bestRank })}
            </span>
            <span className="block">
              {t("entry.since", { date: day(e.firstSeenAt) })}
            </span>
          </div>
          <span
            className="text-muted-foreground tabular shrink-0 text-xs sm:hidden"
            title={t("entry.since", { date: day(e.firstSeenAt) })}
          >
            {t("entry.bestRankShort", { rank: e.bestRank })}
          </span>
        </li>
      ))}
    </ol>
  );
}

function Dropped({
  entries,
  kind,
}: {
  entries: SpotifyTopEntry[];
  kind: SpotifyTopKind;
}) {
  const { t } = useTranslation("spotifyTop");
  const [open, setOpen] = useState(false);
  return (
    <section
      className="bg-card rounded-xl border"
      aria-labelledby="dropped-title"
    >
      <button
        type="button"
        aria-expanded={open}
        aria-controls="dropped-list"
        onClick={() => setOpen((o) => !o)}
        className="hover:bg-accent/40 flex w-full items-center justify-between gap-3 rounded-xl px-5 py-4 text-left"
      >
        <span>
          <span id="dropped-title" className="block text-[15px] font-semibold">
            {t("dropped.title", { n: entries.length })}
          </span>
          <span className="text-muted-foreground block text-sm">
            {t("dropped.description")}
          </span>
        </span>
        <ChevronDown
          className={cn(
            "size-4 shrink-0 transition-transform",
            open && "rotate-180",
          )}
          aria-hidden
        />
      </button>
      {open && (
        <ol
          id="dropped-list"
          className="grid grid-cols-[minmax(0,1fr)] gap-0.5 px-2 pb-3 sm:px-3"
        >
          {entries.map((e) => (
            <li
              key={`${e.rank}-${e.id}`}
              className="flex items-center gap-3 rounded-lg px-2 py-2"
            >
              <span className="tabular text-muted-foreground w-7 shrink-0 text-right text-sm">
                {e.rank}
              </span>
              <PlayCover
                trackId={e.id}
                trackName={e.name}
                images={imageFromUrl(e.image)}
                size={40}
                kind={kind === "artists" ? "artist" : "album"}
              />
              <EntryName entry={e} kind={kind} />
              <span className="text-muted-foreground hidden shrink-0 text-right text-xs sm:block">
                {t("entry.bestRank", { rank: e.bestRank })} ·{" "}
                {t("entry.since", { date: day(e.firstSeenAt) })}
              </span>
            </li>
          ))}
        </ol>
      )}
    </section>
  );
}

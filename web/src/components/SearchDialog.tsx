import { useQuery } from "@tanstack/react-query";
import { useEffect, useId, useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { Search } from "lucide-react";
import { Dialog as DialogPrimitive } from "radix-ui";
import { api } from "@/api/endpoints";
import type {
  Artist,
  AlbumWithFullArtist,
  SpotifyImage,
  TrackWithFullArtistAlbum,
} from "@/api/types";
import { joinNames } from "@/lib/format";
import { cn } from "@/lib/utils";
import { Cover } from "./Cover";
import { ErrorState, Spinner } from "./States";

export type SearchKind = "track" | "artist" | "album";

export type SearchPick =
  | { kind: "track"; item: TrackWithFullArtistAlbum }
  | { kind: "artist"; item: Artist }
  | { kind: "album"; item: AlbumWithFullArtist };

interface Props {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  kinds?: SearchKind[];
  onPick: (pick: SearchPick) => void;
  title?: string;
}

interface Row {
  key: string;
  pick: SearchPick;
  title: string;
  subtitle: string;
  images: SpotifyImage[] | undefined;
  round: boolean;
}

/** Entity key in common:entities per search kind (plural is the section label). */
const SECTION_ENTITY: Record<SearchKind, string> = {
  track: "song",
  artist: "artist",
  album: "album",
};

function useDebounced<T>(value: T, ms: number): T {
  const [v, setV] = useState(value);
  useEffect(() => {
    const t = setTimeout(() => setV(value), ms);
    return () => clearTimeout(t);
  }, [value, ms]);
  return v;
}

/** Search over songs, artists and albums (GET /api/search/:query, at least 3 characters). */
export function SearchDialog({
  open,
  onOpenChange,
  kinds = ["track", "artist", "album"],
  onPick,
  title,
}: Props) {
  const { t } = useTranslation("components");
  const sectionLabel = (kind: SearchKind) =>
    t(`common:entities.${SECTION_ENTITY[kind]}`, { count: 2 });
  const [text, setText] = useState("");
  const [active, setActive] = useState(0);
  const query = useDebounced(text.trim(), 200);
  const listId = useId();
  const listRef = useRef<HTMLDivElement>(null);

  const enabled = query.length >= 3 && query.length <= 64;
  const result = useQuery({
    queryKey: ["search", query],
    queryFn: () => api.search(query),
    enabled,
    staleTime: 60_000,
  });

  const sections = useMemo(() => {
    const data = enabled ? result.data : undefined;
    const out: { kind: SearchKind; rows: Row[] }[] = [];
    for (const kind of (["track", "artist", "album"] as const).filter((k) =>
      kinds.includes(k),
    )) {
      let rows: Row[] = [];
      if (kind === "track")
        rows = (data?.tracks ?? []).map((t) => ({
          key: `t-${t.id}`,
          pick: { kind, item: t },
          title: t.name,
          subtitle: joinNames(t.full_artists),
          images: t.full_album?.images,
          round: false,
        }));
      if (kind === "artist")
        rows = (data?.artists ?? []).map((a) => ({
          key: `a-${a.id}`,
          pick: { kind, item: a },
          title: a.name,
          subtitle: a.genres?.slice(0, 3).join(", ") ?? "",
          images: a.images,
          round: true,
        }));
      if (kind === "album")
        rows = (data?.albums ?? []).map((al) => ({
          key: `al-${al.id}`,
          pick: { kind, item: al },
          title: al.name,
          subtitle: joinNames(al.full_artists),
          images: al.images,
          round: false,
        }));
      if (rows.length > 0) out.push({ kind, rows });
    }
    return out;
  }, [enabled, result.data, kinds]);

  const flat = sections.flatMap((s) => s.rows);
  const activeRow = flat[Math.min(active, flat.length - 1)];

  useEffect(() => setActive(0), [query]);
  useEffect(() => {
    if (!activeRow) return;
    listRef.current
      ?.querySelector(`[data-key="${activeRow.key}"]`)
      ?.scrollIntoView({ block: "nearest" });
  }, [activeRow]);

  const pick = (row: Row) => {
    onPick(row.pick);
    setText("");
    onOpenChange(false);
  };

  const onKeyDown = (e: React.KeyboardEvent) => {
    if (e.key === "ArrowDown") {
      e.preventDefault();
      setActive((i) => Math.min(i + 1, Math.max(flat.length - 1, 0)));
    } else if (e.key === "ArrowUp") {
      e.preventDefault();
      setActive((i) => Math.max(i - 1, 0));
    } else if (e.key === "Enter" && activeRow) {
      e.preventDefault();
      pick(activeRow);
    }
  };

  const placeholder = t("searchDialog.placeholder", {
    kinds: kinds.map((k) => t(`searchDialog.placeholderKinds.${k}`)).join(", "),
  });

  return (
    <DialogPrimitive.Root open={open} onOpenChange={onOpenChange}>
      <DialogPrimitive.Portal>
        <DialogPrimitive.Overlay className="data-[state=open]:animate-in data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=open]:fade-in-0 fixed inset-0 z-50 bg-black/60" />
        <DialogPrimitive.Content
          className="bg-popover text-popover-foreground data-[state=open]:animate-in data-[state=open]:fade-in-0 data-[state=open]:zoom-in-95 fixed top-[12vh] left-1/2 z-50 w-[min(640px,94vw)] -translate-x-1/2 overflow-hidden rounded-xl border shadow-2xl"
          onOpenAutoFocus={(e) => {
            e.preventDefault();
            (e.currentTarget as HTMLElement).querySelector("input")?.focus();
          }}
        >
          <DialogPrimitive.Title className="sr-only">
            {title ?? t("searchDialog.title")}
          </DialogPrimitive.Title>
          <DialogPrimitive.Description className="sr-only">
            {t("searchDialog.hint")}
          </DialogPrimitive.Description>
          <div className="flex items-center gap-3 border-b px-4">
            <Search
              className="text-muted-foreground size-5 shrink-0"
              aria-hidden
            />
            <input
              role="combobox"
              aria-expanded={flat.length > 0}
              aria-controls={listId}
              aria-activedescendant={
                activeRow ? `${listId}-${activeRow.key}` : undefined
              }
              aria-autocomplete="list"
              value={text}
              onChange={(e) => setText(e.target.value)}
              onKeyDown={onKeyDown}
              placeholder={placeholder}
              className="h-14 w-full bg-transparent text-base outline-none placeholder:text-muted-foreground"
              maxLength={64}
            />
            {result.isFetching && enabled && (
              <Spinner label="" className="shrink-0" />
            )}
          </div>
          <div
            ref={listRef}
            id={listId}
            role="listbox"
            aria-label={t("searchDialog.results")}
            className="max-h-[60vh] overflow-y-auto p-2"
          >
            {text.trim().length < 3 && (
              <p className="text-muted-foreground px-3 py-6 text-sm">
                {t("searchDialog.minChars")}
              </p>
            )}
            {enabled && result.isError && (
              <ErrorState error={result.error} className="px-3" />
            )}
            {enabled && result.isSuccess && flat.length === 0 && (
              <p className="text-muted-foreground px-3 py-6 text-sm">
                {t("searchDialog.noResults", { query })}
              </p>
            )}
            {sections.map((section) => (
              <div
                key={section.kind}
                role="group"
                aria-label={sectionLabel(section.kind)}
                className="pb-2"
              >
                <p className="text-muted-foreground px-3 pt-2 pb-1 text-xs font-medium">
                  {sectionLabel(section.kind)}
                </p>
                {section.rows.map((row) => {
                  const isActive = row.key === activeRow?.key;
                  return (
                    <div
                      key={row.key}
                      id={`${listId}-${row.key}`}
                      data-key={row.key}
                      role="option"
                      aria-selected={isActive}
                      onMouseMove={() => setActive(flat.indexOf(row))}
                      onClick={() => pick(row)}
                      className={cn(
                        "flex cursor-pointer items-center gap-3 rounded-lg px-3 py-2",
                        isActive && "bg-accent",
                      )}
                    >
                      <Cover
                        images={row.images}
                        size={36}
                        kind={row.round ? "artist" : "album"}
                      />
                      <div className="min-w-0">
                        <p className="truncate text-sm font-medium">
                          {row.title}
                        </p>
                        {row.subtitle && (
                          <p className="text-muted-foreground truncate text-xs">
                            {row.subtitle}
                          </p>
                        )}
                      </div>
                    </div>
                  );
                })}
              </div>
            ))}
          </div>
        </DialogPrimitive.Content>
      </DialogPrimitive.Portal>
    </DialogPrimitive.Root>
  );
}

import { useId, type ReactNode } from "react";
import { Panel } from "@/components/Panel";
import { PresetNumber } from "@/components/PresetNumber";
import { Checkbox } from "@/components/ui/checkbox";
import { Segmented } from "@/pages/settings/parts";
import {
  LIKED_ELSEWHERE_HINT,
  countryName,
  type CleanupFilters,
} from "@/lib/cleanup";
import { cn } from "@/lib/utils";

function FilterRow({
  checked,
  onChecked,
  title,
  description,
  children,
}: {
  checked: boolean;
  onChecked: (v: boolean) => void;
  title: string;
  description?: ReactNode;
  children?: ReactNode;
}) {
  const id = useId();
  return (
    <div className="grid gap-2 border-t py-3 first:border-t-0 first:pt-0 last:pb-0">
      <div className="flex items-start gap-3">
        <Checkbox
          id={id}
          checked={checked}
          onCheckedChange={(v) => onChecked(v === true)}
          className="mt-0.5"
        />
        <div className="min-w-0">
          <label htmlFor={id} className="text-sm font-medium">
            {title}
          </label>
          {description && (
            <p className="text-muted-foreground text-sm">{description}</p>
          )}
        </div>
      </div>
      {children && <div className="pl-7">{children}</div>}
    </div>
  );
}

interface Props {
  filters: CleanupFilters;
  onChange: (f: CleanupFilters) => void;
  /** Playlist (not liked songs): duplicate filter available. */
  allowDuplicates: boolean;
  duplicateCount: number;
  /** country of the Spotify account (ISO code) */
  country?: string | null;
  /** songs of the source that are not playable in that country */
  unavailableCount?: number;
}

/** Filters of the cleanup page; all combinable, evaluated on the client. */
export function FilterPanel({
  filters: f,
  onChange,
  allowDuplicates,
  duplicateCount,
  country,
  unavailableCount = 0,
}: Props) {
  const set = (patch: Partial<CleanupFilters>) => onChange({ ...f, ...patch });
  const activeCount = [
    f.notPlayed,
    f.neverSinceAdded,
    f.skipped,
    f.likedElsewhere,
    f.unavailable,
    allowDuplicates && f.duplicates,
  ].filter(Boolean).length;
  const land = countryName(country);
  const historyId = useId();

  return (
    <Panel
      title="Filter"
      description="Wähle, welche Songs als Kandidaten zum Aufräumen gelten."
    >
      {activeCount >= 2 && (
        <div className="mb-3 flex flex-wrap items-center gap-2">
          <span className="text-muted-foreground text-sm">
            Ein Song ist Treffer bei
          </span>
          <Segmented
            label="Filter verknüpfen"
            value={f.mode}
            onChange={(mode) => set({ mode })}
            options={[
              { value: "any", label: "mind. einem Filter" },
              { value: "all", label: "allen Filtern" },
            ]}
          />
        </div>
      )}
      <div className="grid">
        <FilterRow
          checked={f.notPlayed}
          onChecked={(notPlayed) => set({ notPlayed })}
          title="Lange nicht gehört"
          description="Kein Play in den letzten Tagen (auch Songs, die du nie gehört hast)."
        >
          <PresetNumber
            label="Tage ohne Play"
            value={f.notPlayedDays}
            presets={[90, 180, 365, 730]}
            onChange={(notPlayedDays) => set({ notPlayedDays })}
            unit="Tage"
            min={1}
            max={3650}
            disabled={!f.notPlayed}
          />
        </FilterRow>
        <FilterRow
          checked={f.neverSinceAdded}
          onChecked={(neverSinceAdded) => set({ neverSinceAdded })}
          title="Nie gehört seit Hinzufügen"
          description="Seit der Song in der Quelle ist, hast du ihn kein einziges Mal gehört."
        />
        <FilterRow
          checked={f.skipped}
          onChecked={(skipped) => set({ skipped })}
          title="Oft übersprungen"
          description="Skip-Quote ab einem Wert, bei genug gemessenen Wiedergaben."
        >
          <div className="grid gap-2">
            <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
              <span className="text-muted-foreground w-28 text-sm">
                Skip-Quote ab
              </span>
              <PresetNumber
                label="Skip-Quote ab"
                value={f.skipRate}
                presets={[30, 50, 70]}
                onChange={(skipRate) => set({ skipRate })}
                unit="%"
                min={1}
                max={100}
                disabled={!f.skipped}
              />
            </div>
            <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
              <span className="text-muted-foreground w-28 text-sm">
                Mindestens
              </span>
              <PresetNumber
                label="Mindestens gemessene Wiedergaben"
                value={f.skipMinPlays}
                presets={[2, 3, 5, 10]}
                onChange={(skipMinPlays) => set({ skipMinPlays })}
                unit="Wiedergaben"
                min={1}
                max={1000}
                disabled={!f.skipped}
              />
            </div>
            <div className={cn(!f.skipped && "pointer-events-none opacity-50")}>
              <Segmented
                label="Welche Skips zählen"
                value={f.skipOnlySource ? "source" : "all"}
                onChange={(v) => set({ skipOnlySource: v === "source" })}
                options={[
                  { value: "source", label: "Nur aus dieser Quelle" },
                  { value: "all", label: "Alle Skips" },
                ]}
              />
            </div>
            <div
              className={cn(
                "flex items-start gap-3",
                !f.skipped && "pointer-events-none opacity-50",
              )}
            >
              <Checkbox
                id={historyId}
                checked={f.skipIncludeHistory}
                onCheckedChange={(v) => set({ skipIncludeHistory: v === true })}
                disabled={!f.skipped}
                className="mt-0.5"
              />
              <div className="min-w-0">
                <label htmlFor={historyId} className="text-sm">
                  Skips aus dem Datenexport mitzählen
                </label>
                <p className="text-muted-foreground text-xs">
                  Einträge aus dem importierten Spotify-Datenexport, auch unter
                  30 Sekunden. Der Export kennt die Quelle nicht, diese Skips
                  zählen also aus allen Quellen.
                </p>
              </div>
            </div>
          </div>
        </FilterRow>
        <FilterRow
          checked={f.likedElsewhere}
          onChecked={(likedElsewhere) => set({ likedElsewhere })}
          title="Woanders gern gehört"
          description={`${LIKED_ELSEWHERE_HINT}.`}
        />
        <FilterRow
          checked={f.unavailable}
          onChecked={(unavailable) => set({ unavailable })}
          title="Nicht verfügbar"
          description={`Spotify kann den Song ${land ? `in ${land} (Land deines Spotify-Accounts)` : "im Land deines Spotify-Accounts"} nicht abspielen, auch nicht als andere Version. ${unavailableCount === 0 ? "Betrifft keinen Song dieser Quelle." : `Betrifft ${unavailableCount} ${unavailableCount === 1 ? "Song" : "Songs"}.`}`}
        />
        {allowDuplicates && (
          <FilterRow
            checked={f.duplicates}
            onChecked={(duplicates) => set({ duplicates })}
            title="Doppelt"
            description={
              duplicateCount > 0
                ? `${duplicateCount} ${duplicateCount === 1 ? "Eintrag ist" : "Einträge sind"} ein zweites Vorkommen eines Songs.`
                : "In dieser Playlist kommt kein Song doppelt vor."
            }
          />
        )}
      </div>

      <div className="bg-muted/60 mt-4 grid gap-2 rounded-lg px-4 py-3">
        <FilterRow
          checked={f.protectNew}
          onChecked={(protectNew) => set({ protectNew })}
          title="Neu hinzugefügte schützen"
          description="Songs, die in den letzten Tagen hinzugekommen sind, werden nie vorgeschlagen."
        >
          <PresetNumber
            label="Schutz für Songs hinzugefügt in den letzten"
            value={f.protectDays}
            presets={[14, 30, 90]}
            onChange={(protectDays) => set({ protectDays })}
            unit="Tage"
            min={1}
            max={3650}
            disabled={!f.protectNew}
          />
        </FilterRow>
      </div>
    </Panel>
  );
}

import { useId, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Panel } from "@/components/Panel";
import { PresetNumber } from "@/components/PresetNumber";
import { Checkbox } from "@/components/ui/checkbox";
import { Segmented } from "@/pages/settings/parts";
import {
  countryName,
  likedElsewhereHint,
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
  const { t } = useTranslation("cleanup");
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
      title={t("filterPanel.title")}
      description={t("filterPanel.description")}
    >
      {activeCount >= 2 && (
        <div className="mb-3 flex flex-wrap items-center gap-2">
          <span className="text-muted-foreground text-sm">
            {t("filterPanel.mode.prefix")}
          </span>
          <Segmented
            label={t("filterPanel.mode.label")}
            value={f.mode}
            onChange={(mode) => set({ mode })}
            options={[
              { value: "any", label: t("filterPanel.mode.any") },
              { value: "all", label: t("filterPanel.mode.all") },
            ]}
          />
        </div>
      )}
      <div className="grid">
        <FilterRow
          checked={f.notPlayed}
          onChecked={(notPlayed) => set({ notPlayed })}
          title={t("filterPanel.notPlayed.title")}
          description={t("filterPanel.notPlayed.description")}
        >
          <PresetNumber
            label={t("filterPanel.notPlayed.days")}
            value={f.notPlayedDays}
            presets={[90, 180, 365, 730]}
            onChange={(notPlayedDays) => set({ notPlayedDays })}
            unit={t("filterPanel.unitDays")}
            min={1}
            max={3650}
            disabled={!f.notPlayed}
          />
        </FilterRow>
        <FilterRow
          checked={f.neverSinceAdded}
          onChecked={(neverSinceAdded) => set({ neverSinceAdded })}
          title={t("filterPanel.neverSinceAdded.title")}
          description={t("filterPanel.neverSinceAdded.description")}
        />
        <FilterRow
          checked={f.skipped}
          onChecked={(skipped) => set({ skipped })}
          title={t("filterPanel.skipped.title")}
          description={t("filterPanel.skipped.description")}
        >
          <div className="grid gap-2">
            <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
              <span className="text-muted-foreground w-28 text-sm">
                {t("filterPanel.skipped.rate")}
              </span>
              <PresetNumber
                label={t("filterPanel.skipped.rate")}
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
                {t("filterPanel.skipped.minPlays")}
              </span>
              <PresetNumber
                label={t("filterPanel.skipped.minPlaysLabel")}
                value={f.skipMinPlays}
                presets={[2, 3, 5, 10]}
                onChange={(skipMinPlays) => set({ skipMinPlays })}
                unit={t("filterPanel.unitPlays")}
                min={1}
                max={1000}
                disabled={!f.skipped}
              />
            </div>
            <div className={cn(!f.skipped && "pointer-events-none opacity-50")}>
              <Segmented
                label={t("filterPanel.skipped.scope")}
                value={f.skipOnlySource ? "source" : "all"}
                onChange={(v) => set({ skipOnlySource: v === "source" })}
                options={[
                  {
                    value: "source",
                    label: t("filterPanel.skipped.onlySource"),
                  },
                  { value: "all", label: t("filterPanel.skipped.allSkips") },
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
                  {t("filterPanel.skipped.history")}
                </label>
                <p className="text-muted-foreground text-xs">
                  {t("filterPanel.skipped.historyDescription")}
                </p>
              </div>
            </div>
          </div>
        </FilterRow>
        <FilterRow
          checked={f.likedElsewhere}
          onChecked={(likedElsewhere) => set({ likedElsewhere })}
          title={t("filterPanel.likedElsewhere.title")}
          description={`${likedElsewhereHint()}.`}
        />
        <FilterRow
          checked={f.unavailable}
          onChecked={(unavailable) => set({ unavailable })}
          title={t("filterPanel.unavailable.title")}
          description={`${land ? t("filterPanel.unavailable.descriptionIn", { country: land }) : t("filterPanel.unavailable.description")} ${unavailableCount === 0 ? t("filterPanel.unavailable.affectsNone") : t("filterPanel.unavailable.affects", { count: unavailableCount })}`}
        />
        {allowDuplicates && (
          <FilterRow
            checked={f.duplicates}
            onChecked={(duplicates) => set({ duplicates })}
            title={t("filterPanel.duplicates.title")}
            description={
              duplicateCount > 0
                ? t("filterPanel.duplicates.description", {
                    count: duplicateCount,
                  })
                : t("filterPanel.duplicates.none")
            }
          />
        )}
      </div>

      <div className="bg-muted/60 mt-4 grid gap-2 rounded-lg px-4 py-3">
        <FilterRow
          checked={f.protectNew}
          onChecked={(protectNew) => set({ protectNew })}
          title={t("filterPanel.protectNew.title")}
          description={t("filterPanel.protectNew.description")}
        >
          <PresetNumber
            label={t("filterPanel.protectNew.days")}
            value={f.protectDays}
            presets={[14, 30, 90]}
            onChange={(protectDays) => set({ protectDays })}
            unit={t("filterPanel.unitDays")}
            min={1}
            max={3650}
            disabled={!f.protectNew}
          />
        </FilterRow>
      </div>
    </Panel>
  );
}

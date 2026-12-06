import { useQueryClient } from "@tanstack/react-query";
import { useId, useMemo, useState } from "react";
import { Trans, useTranslation } from "react-i18next";
import { Link } from "react-router";
import { Plus, X } from "lucide-react";
import { toast } from "sonner";
import { api } from "@/api/endpoints";
import type { MetricUsed, UserSettings } from "@/api/types";
import { Cover } from "@/components/Cover";
import { ArtistLink } from "@/components/Links";
import { Panel } from "@/components/Panel";
import { SearchDialog } from "@/components/SearchDialog";
import { EmptyState, Spinner, errorText } from "@/components/States";
import { Button } from "@/components/ui/button";
import { Switch } from "@/components/ui/switch";
import { useApp, useUser } from "@/context/app-context";
import { useArtists } from "@/hooks/use-entities";
import {
  ConfirmDialog,
  SearchSelect,
  Segmented,
  SettingRow,
  SettingsColumns,
  type SearchOption,
} from "./parts";

// Locale codes of the original your_spotify date format list.
const DATE_FORMAT_CODES = [
  "af",
  "sq",
  "am",
  "ar",
  "an",
  "hy",
  "ast",
  "az",
  "eu",
  "be",
  "bn",
  "bs",
  "br",
  "bg",
  "ca",
  "ckb",
  "zh",
  "zh-HK",
  "zh-CN",
  "zh-TW",
  "co",
  "hr",
  "cs",
  "da",
  "nl",
  "en",
  "en-AU",
  "en-CA",
  "en-IN",
  "en-NZ",
  "en-ZA",
  "en-GB",
  "en-US",
  "eo",
  "et",
  "fo",
  "fil",
  "fi",
  "fr",
  "fr-CA",
  "fr-FR",
  "fr-CH",
  "gl",
  "ka",
  "de",
  "de-AT",
  "de-DE",
  "de-LI",
  "de-CH",
  "el",
  "gn",
  "gu",
  "ha",
  "haw",
  "he",
  "hi",
  "hu",
  "is",
  "id",
  "ia",
  "ga",
  "it",
  "it-IT",
  "it-CH",
  "ja",
  "kn",
  "kk",
  "km",
  "ko",
  "ku",
  "ky",
  "lo",
  "la",
  "lv",
  "ln",
  "lt",
  "mk",
  "ms",
  "ml",
  "mt",
  "mr",
  "mn",
  "ne",
  "no",
  "nb",
  "nn",
  "oc",
  "or",
  "om",
  "ps",
  "fa",
  "pl",
  "pt",
  "pt-BR",
  "pt-PT",
  "pa",
  "qu",
  "ro",
  "mo",
  "rm",
  "ru",
  "gd",
  "sr",
  "sh",
  "sn",
  "sd",
  "si",
  "sk",
  "sl",
  "so",
  "st",
  "es",
  "es-AR",
  "es-419",
  "es-MX",
  "es-ES",
  "es-US",
  "su",
  "sw",
  "sv",
  "tg",
  "ta",
  "tt",
  "te",
  "th",
  "ti",
  "to",
  "tr",
  "tk",
  "tw",
  "uk",
  "ur",
  "ug",
  "uz",
  "vi",
  "wa",
  "cy",
  "fy",
  "xh",
  "yi",
  "yo",
  "zu",
];

const SERVER_TZ = "__server__";

function languageName(code: string, names: Intl.DisplayNames | null): string {
  try {
    const n = names?.of(code);
    return n && n !== code ? n : code;
  } catch {
    return code;
  }
}

function exampleDate(code: string): string {
  const d = new Date();
  const opts: Intl.DateTimeFormatOptions = {
    day: "2-digit",
    month: "long",
    year: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  };
  try {
    return new Intl.DateTimeFormat(
      code === "default" ? undefined : code,
      opts,
    ).format(d);
  } catch {
    return new Intl.DateTimeFormat(undefined, opts).format(d);
  }
}

/** Saves one setting and reloads the user. Returns false on error. */
function useSaveSetting() {
  const { t } = useTranslation("settings");
  const { refreshUser } = useApp();
  return async <K extends keyof UserSettings>(
    name: K,
    value: UserSettings[K] | null,
    success: string,
  ) => {
    try {
      await api.setSetting(name, value);
      await refreshUser();
      toast.success(success);
      return true;
    } catch (err) {
      toast.error(t("statisticsTab.saveFailed", { error: errorText(err) }));
      return false;
    }
  };
}

export default function StatisticsTab() {
  return (
    <SettingsColumns>
      <Blacklist />
      <Display />
      <SkipTracker />
    </SettingsColumns>
  );
}

function Blacklist() {
  const { t } = useTranslation("settings");
  const user = useUser();
  const { refreshUser } = useApp();
  const ids = user.settings.blacklistedArtists ?? [];
  const { artists, loaded } = useArtists(ids);
  const [searchOpen, setSearchOpen] = useState(false);
  const [toAdd, setToAdd] = useState<{ id: string; name: string } | null>(null);
  const [toRemove, setToRemove] = useState<{ id: string; name: string } | null>(
    null,
  );

  return (
    <Panel
      title={t("statisticsTab.blacklist.title")}
      description={t("statisticsTab.blacklist.description")}
      actions={
        <Button size="sm" variant="outline" onClick={() => setSearchOpen(true)}>
          <Plus className="mr-1.5 size-4" aria-hidden />
          {t("statisticsTab.blacklist.exclude")}
        </Button>
      }
    >
      {ids.length === 0 && (
        <EmptyState title={t("statisticsTab.blacklist.emptyTitle")}>
          {t("statisticsTab.blacklist.emptyText")}
        </EmptyState>
      )}
      {ids.length > 0 && !loaded && <Spinner />}
      {ids.length > 0 && loaded && (
        <ul className="grid">
          {ids.map((id) => {
            const a = artists[id];
            const name = a?.name ?? t("statisticsTab.blacklist.unknownArtist");
            return (
              <li
                key={id}
                className="flex items-center gap-3 border-t py-2 first:border-t-0"
              >
                <Cover images={a?.images} size={36} kind="artist" />
                <span className="min-w-0 flex-1 truncate text-sm font-medium">
                  {a ? <ArtistLink artist={a} /> : name}
                </span>
                <Button
                  variant="ghost"
                  size="icon"
                  className="size-8"
                  aria-label={t("statisticsTab.blacklist.includeAgainLabel", {
                    name,
                  })}
                  onClick={() => setToRemove({ id, name })}
                >
                  <X className="size-4" />
                </Button>
              </li>
            );
          })}
        </ul>
      )}

      <SearchDialog
        open={searchOpen}
        onOpenChange={setSearchOpen}
        kinds={["artist"]}
        title={t("statisticsTab.blacklist.exclude")}
        onPick={(pick) => {
          if (pick.kind !== "artist") return;
          setSearchOpen(false);
          if (ids.includes(pick.item.id)) {
            toast.info(
              t("statisticsTab.blacklist.alreadyExcluded", {
                name: pick.item.name,
              }),
            );
            return;
          }
          setToAdd({ id: pick.item.id, name: pick.item.name });
        }}
      />
      <ConfirmDialog
        open={toAdd !== null}
        title={t("statisticsTab.blacklist.confirmExcludeTitle", {
          name: toAdd?.name ?? t("statisticsTab.blacklist.artistFallback"),
        })}
        description={t("statisticsTab.blacklist.confirmExcludeDescription")}
        confirmLabel={t("statisticsTab.blacklist.confirmExcludeButton")}
        onClose={() => setToAdd(null)}
        onConfirm={async () => {
          if (!toAdd) return;
          try {
            await api.blacklistArtist(toAdd.id);
            await refreshUser();
            toast.success(
              t("statisticsTab.blacklist.excluded", { name: toAdd.name }),
            );
          } catch (err) {
            toast.error(
              t("statisticsTab.blacklist.excludeFailed", {
                error: errorText(err),
              }),
            );
          }
        }}
      />
      <ConfirmDialog
        open={toRemove !== null}
        title={t("statisticsTab.blacklist.confirmIncludeTitle", {
          name: toRemove?.name ?? t("statisticsTab.blacklist.artistFallback"),
        })}
        description={t("statisticsTab.blacklist.confirmIncludeDescription")}
        confirmLabel={t("statisticsTab.blacklist.confirmIncludeButton")}
        onClose={() => setToRemove(null)}
        onConfirm={async () => {
          if (!toRemove) return;
          try {
            await api.unblacklistArtist(toRemove.id);
            await refreshUser();
            toast.success(
              t("statisticsTab.blacklist.included", { name: toRemove.name }),
            );
          } catch (err) {
            toast.error(
              t("statisticsTab.blacklist.changeFailed", {
                error: errorText(err),
              }),
            );
          }
        }}
      />
    </Panel>
  );
}

function Display() {
  const { t, i18n } = useTranslation("settings");
  const uiLanguage = i18n.resolvedLanguage ?? "de";
  const user = useUser();
  const queryClient = useQueryClient();
  const save = useSaveSetting();
  const [busy, setBusy] = useState(false);

  const browserTz = Intl.DateTimeFormat().resolvedOptions().timeZone;
  const tzOptions = useMemo<SearchOption[]>(() => {
    let zones: string[] = [];
    try {
      zones = Intl.supportedValuesOf("timeZone");
    } catch {
      zones = [browserTz];
    }
    return [
      { value: SERVER_TZ, label: t("statisticsTab.display.serverDefault") },
      ...zones.map((z) => ({
        value: z,
        label: z.replaceAll("_", " "),
        hint:
          z === browserTz ? t("statisticsTab.display.yourBrowser") : undefined,
      })),
    ];
  }, [browserTz, t]);

  const dfOptions = useMemo<SearchOption[]>(() => {
    let names: Intl.DisplayNames | null = null;
    try {
      names = new Intl.DisplayNames(uiLanguage, { type: "language" });
    } catch {
      names = null;
    }
    return [
      { value: "default", label: t("statisticsTab.display.likeBrowser") },
      ...DATE_FORMAT_CODES.map((c) => ({
        value: c,
        label: languageName(c, names),
        hint: c,
      })),
    ];
  }, [uiLanguage, t]);

  const tz = user.settings.timezone ?? SERVER_TZ;
  const df = user.settings.dateFormat || "default";
  const metric = user.settings.metricUsed;

  const run = async (fn: () => Promise<unknown>) => {
    setBusy(true);
    try {
      await fn();
    } finally {
      setBusy(false);
    }
  };

  return (
    <Panel title={t("statisticsTab.display.title")}>
      <SettingRow
        label={t("statisticsTab.display.timezone")}
        description={t("statisticsTab.display.timezoneDescription")}
      >
        <SearchSelect
          label={t("statisticsTab.display.timezone")}
          value={tz}
          options={tzOptions}
          placeholder={t("statisticsTab.display.timezonePlaceholder")}
          disabled={busy}
          onChange={(v) =>
            void run(async () => {
              const ok = await save(
                "timezone",
                v === SERVER_TZ ? null : v,
                t("statisticsTab.display.timezoneSaved"),
              );
              if (ok) void queryClient.invalidateQueries();
            })
          }
        />
      </SettingRow>
      <SettingRow
        label={t("statisticsTab.display.dateFormat")}
        description={
          <>
            {t("statisticsTab.display.dateFormatExample")}{" "}
            <span className="text-foreground tabular">{exampleDate(df)}</span>
          </>
        }
      >
        <SearchSelect
          label={t("statisticsTab.display.dateFormat")}
          value={df}
          options={dfOptions}
          placeholder={t("statisticsTab.display.dateFormatPlaceholder")}
          disabled={busy}
          onChange={(v) =>
            void run(() =>
              save("dateFormat", v, t("statisticsTab.display.dateFormatSaved")),
            )
          }
        />
      </SettingRow>
      <SettingRow
        label={t("statisticsTab.display.metric")}
        description={t("statisticsTab.display.metricDescription")}
      >
        <Segmented<MetricUsed>
          label={t("statisticsTab.display.metric")}
          value={metric}
          options={[
            { value: "number", label: t("statisticsTab.display.metricNumber") },
            {
              value: "duration",
              label: t("statisticsTab.display.metricDuration"),
            },
          ]}
          onChange={(v) => {
            if (v === metric || busy) return;
            void run(async () => {
              const ok = await save(
                "metricUsed",
                v,
                v === "number"
                  ? t("statisticsTab.display.metricNumberSaved")
                  : t("statisticsTab.display.metricDurationSaved"),
              );
              if (ok) void queryClient.invalidateQueries();
            });
          }}
        />
      </SettingRow>
    </Panel>
  );
}

function SkipTracker() {
  const { t } = useTranslation("settings");
  const user = useUser();
  const save = useSaveSetting();
  const [busy, setBusy] = useState(false);
  const id = useId();
  const enabled = user.settings.skipTracking !== false;
  const missingScope = (user.missingScopes ?? []).includes(
    "user-read-playback-state",
  );

  return (
    <Panel title={t("statisticsTab.skipTracker.title")}>
      <SettingRow
        label={t("statisticsTab.skipTracker.label")}
        htmlFor={id}
        description={
          <Trans
            t={t}
            i18nKey="statisticsTab.skipTracker.description"
            components={{
              link: (
                <Link
                  to="/skips"
                  className="text-foreground underline underline-offset-4"
                />
              ),
            }}
          />
        }
      >
        <Switch
          id={id}
          checked={enabled}
          disabled={busy}
          onCheckedChange={(v) => {
            setBusy(true);
            void save(
              "skipTracking",
              v,
              v
                ? t("statisticsTab.skipTracker.enabled")
                : t("statisticsTab.skipTracker.disabled"),
            ).finally(() => setBusy(false));
          }}
        />
      </SettingRow>
      {enabled && missingScope && (
        <p className="bg-signal-soft text-signal mt-3 rounded-lg px-3 py-2 text-sm">
          {t("statisticsTab.skipTracker.missingScope")}
        </p>
      )}
    </Panel>
  );
}

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useId, useState } from "react";
import { Loader2 } from "lucide-react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import { ApiError } from "@/api/client";
import { api } from "@/api/endpoints";
import type { DarkMode } from "@/api/types";
import { Panel } from "@/components/Panel";
import { ErrorState, Spinner, errorText } from "@/components/States";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { useApp, useUser } from "@/context/app-context";
import { currentLanguage, setLanguage, type Language } from "@/i18n";
import { spotifyLoginUrl } from "@/lib/auth";
import Importer from "./Importer";
import {
  ConfirmDialog,
  CopyField,
  Segmented,
  SettingRow,
  SettingsColumns,
  ValueRow,
} from "./parts";

// Spotify scope → key under accountTab.reconnect.scopes.
const SCOPE_KEYS: Record<string, string> = {
  "user-read-playback-state": "readPlaybackState",
  "user-read-currently-playing": "readCurrentlyPlaying",
  "user-library-read": "libraryRead",
  "user-library-modify": "libraryModify",
  "user-modify-playback-state": "modifyPlaybackState",
  "playlist-modify-private": "playlistModifyPrivate",
  "playlist-modify-public": "playlistModifyPublic",
  "playlist-read-private": "playlistReadPrivate",
  "user-read-recently-played": "readRecentlyPlayed",
};

export default function AccountTab() {
  return (
    <SettingsColumns>
      <AccountInfo />
      <SpotifyAccount />
      <Appearance />
      <Reconnect />
      <PublicLink />
      <Importer />
    </SettingsColumns>
  );
}

function AccountInfo() {
  const { t } = useTranslation("settings");
  const user = useUser();
  const { prefs, refreshUser } = useApp();
  const queryClient = useQueryClient();
  const [name, setName] = useState("");
  const inputId = useId();
  const trimmed = name.trim();
  const valid = trimmed.length >= 2 && trimmed.length <= 64;

  const rename = useMutation({
    mutationFn: (newName: string) => api.rename(newName),
    onSuccess: async (_d, newName) => {
      toast.success(t("accountTab.accountInfo.renamed", { name: newName }));
      setName("");
      await refreshUser();
      void queryClient.invalidateQueries({ queryKey: ["accounts"] });
    },
    onError: (err) =>
      toast.error(
        t("accountTab.accountInfo.renameFailed", { error: errorText(err) }),
      ),
  });

  return (
    <Panel title={t("accountTab.accountInfo.title")}>
      <dl>
        <ValueRow
          label={t("accountTab.accountInfo.accountId")}
          value={user._id}
        />
        <ValueRow
          label={t("accountTab.accountInfo.name")}
          value={user.username}
        />
        <ValueRow
          label={t("accountTab.accountInfo.registrations")}
          value={
            prefs
              ? prefs.allowRegistrations
                ? t("accountTab.accountInfo.allowed")
                : t("accountTab.accountInfo.notAllowed")
              : "–"
          }
        />
      </dl>
      <form
        className="mt-4 grid gap-1.5 border-t pt-4"
        onSubmit={(e) => {
          e.preventDefault();
          if (valid) rename.mutate(trimmed);
        }}
      >
        <label htmlFor={inputId} className="text-sm font-medium">
          {t("accountTab.accountInfo.renameLabel")}
        </label>
        <div className="flex gap-2">
          <Input
            id={inputId}
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder={t("accountTab.accountInfo.renamePlaceholder")}
            maxLength={64}
          />
          <Button type="submit" disabled={!valid || rename.isPending}>
            {rename.isPending && (
              <Loader2 className="mr-2 size-4 animate-spin" aria-hidden />
            )}
            {t("accountTab.accountInfo.renameButton")}
          </Button>
        </div>
        {trimmed.length === 1 && (
          <p className="text-muted-foreground text-xs">
            {t("accountTab.accountInfo.nameTooShort")}
          </p>
        )}
      </form>
    </Panel>
  );
}

function SpotifyAccount() {
  const { t } = useTranslation("settings");
  const me = useQuery({
    queryKey: ["spotify-me"],
    queryFn: api.spotifyMe,
    staleTime: 5 * 60_000,
  });
  const relogin =
    me.error instanceof ApiError && me.error.code === "SPOTIFY_RELOGIN";
  return (
    <Panel title={t("accountTab.spotifyAccount.title")}>
      {me.isLoading && <Spinner />}
      {relogin && (
        <div className="grid gap-3 text-sm">
          <p className="text-muted-foreground">
            {t("accountTab.spotifyAccount.expired")}
          </p>
          <div>
            <Button
              size="sm"
              onClick={() =>
                window.location.assign(spotifyLoginUrl("/settings/account"))
              }
            >
              {t("accountTab.spotifyAccount.reconnect")}
            </Button>
          </div>
        </div>
      )}
      {me.isError && !relogin && (
        <ErrorState error={me.error} retry={() => void me.refetch()} />
      )}
      {me.data && (
        <dl>
          <ValueRow
            label={t("accountTab.spotifyAccount.spotifyId")}
            value={me.data.id}
          />
          {me.data.display_name && (
            <ValueRow
              label={t("accountTab.spotifyAccount.displayName")}
              value={me.data.display_name}
            />
          )}
          <ValueRow
            label={t("accountTab.spotifyAccount.email")}
            value={me.data.email ?? "–"}
          />
          <ValueRow
            label={t("accountTab.spotifyAccount.product")}
            value={me.data.product ? productLabel(me.data.product) : "–"}
          />
        </dl>
      )}
    </Panel>
  );
}

function productLabel(p: string): string {
  if (p === "premium") return "Premium";
  if (p === "free" || p === "open") return "Free";
  return p;
}

function Appearance() {
  const { t } = useTranslation("settings");
  const { darkMode, setDarkMode } = useApp();
  return (
    <Panel title={t("accountTab.appearance.title")}>
      <SettingRow
        label={t("accountTab.appearance.colorScheme")}
        description={t("accountTab.appearance.colorSchemeDescription")}
      >
        <Segmented<DarkMode>
          label={t("accountTab.appearance.colorScheme")}
          value={darkMode}
          onChange={setDarkMode}
          options={[
            { value: "follow", label: t("accountTab.appearance.system") },
            { value: "light", label: t("accountTab.appearance.light") },
            { value: "dark", label: t("accountTab.appearance.dark") },
          ]}
        />
      </SettingRow>
      <SettingRow
        label={t("common:language.label")}
        description={t("accountTab.appearance.languageDescription")}
      >
        <Segmented<Language>
          label={t("common:language.label")}
          value={currentLanguage()}
          onChange={(lang) => void setLanguage(lang)}
          options={[
            // Each language name is shown in its own language.
            { value: "de", label: t("common:language.de", { lng: "de" }) },
            { value: "en", label: t("common:language.en", { lng: "en" }) },
          ]}
        />
      </SettingRow>
    </Panel>
  );
}

function Reconnect() {
  const { t } = useTranslation("settings");
  const user = useUser();
  const missing = user.missingScopes ?? [];
  return (
    <Panel title={t("accountTab.reconnect.title")}>
      <SettingRow
        label={t("accountTab.reconnect.label")}
        description={
          user.hasSpotifyToken === false
            ? t("accountTab.reconnect.noToken")
            : missing.length > 0
              ? t("accountTab.reconnect.missingScopes")
              : t("accountTab.reconnect.default")
        }
      >
        <Button
          variant={missing.length > 0 ? "default" : "outline"}
          onClick={() =>
            window.location.assign(spotifyLoginUrl("/settings/account"))
          }
        >
          {t("accountTab.reconnect.button")}
        </Button>
      </SettingRow>
      {missing.length > 0 && (
        <div className="mt-3 border-t pt-3">
          <p className="text-muted-foreground text-sm">
            {t("accountTab.reconnect.missingList")}
          </p>
          <ul className="text-muted-foreground mt-1 list-disc pl-5 text-sm">
            {missing.map((s) => (
              <li key={s}>
                {SCOPE_KEYS[s]
                  ? t(`accountTab.reconnect.scopes.${SCOPE_KEYS[s]}`)
                  : s}{" "}
                <span className="opacity-70">({s})</span>
              </li>
            ))}
          </ul>
        </div>
      )}
    </Panel>
  );
}

function PublicLink() {
  const { t } = useTranslation("settings");
  const user = useUser();
  const { refreshUser } = useApp();
  const [confirmDelete, setConfirmDelete] = useState(false);
  const link = user.publicToken
    ? `${window.location.origin}/?token=${user.publicToken}`
    : null;

  const generate = useMutation({
    mutationFn: api.generatePublicToken,
    onSuccess: async () => {
      toast.success(
        link
          ? t("accountTab.publicLink.regenerated")
          : t("accountTab.publicLink.generated"),
      );
      await refreshUser();
    },
    onError: (err) =>
      toast.error(
        t("accountTab.publicLink.generateFailed", { error: errorText(err) }),
      ),
  });

  return (
    <Panel title={t("accountTab.publicLink.title")}>
      <p className="text-muted-foreground text-sm leading-relaxed">
        {t("accountTab.publicLink.intro")}
      </p>
      <div className="mt-4 grid gap-3">
        {link ? (
          <CopyField
            value={link}
            label={t("accountTab.publicLink.fieldLabel")}
          />
        ) : (
          <p className="text-sm">{t("accountTab.publicLink.none")}</p>
        )}
        <div className="flex flex-wrap gap-2">
          <Button
            variant={link ? "outline" : "default"}
            onClick={() => generate.mutate()}
            disabled={generate.isPending}
          >
            {generate.isPending && (
              <Loader2 className="mr-2 size-4 animate-spin" aria-hidden />
            )}
            {link
              ? t("accountTab.publicLink.regenerate")
              : t("accountTab.publicLink.generate")}
          </Button>
          {link && (
            <Button
              variant="ghost"
              className="text-destructive-foreground"
              onClick={() => setConfirmDelete(true)}
            >
              {t("accountTab.publicLink.delete")}
            </Button>
          )}
        </div>
      </div>
      <ConfirmDialog
        open={confirmDelete}
        title={t("accountTab.publicLink.confirmTitle")}
        description={t("accountTab.publicLink.confirmDescription")}
        confirmLabel={t("accountTab.publicLink.delete")}
        destructive
        onClose={() => setConfirmDelete(false)}
        onConfirm={async () => {
          try {
            await api.deletePublicToken();
            toast.success(t("accountTab.publicLink.deleted"));
            await refreshUser();
          } catch (err) {
            toast.error(
              t("accountTab.publicLink.deleteFailed", {
                error: errorText(err),
              }),
            );
          }
        }}
      />
    </Panel>
  );
}

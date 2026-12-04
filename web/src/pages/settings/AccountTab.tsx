import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useId, useState } from "react";
import { Loader2 } from "lucide-react";
import { toast } from "sonner";
import { ApiError } from "@/api/client";
import { api } from "@/api/endpoints";
import type { DarkMode } from "@/api/types";
import { Panel } from "@/components/Panel";
import { ErrorState, Spinner, errorText } from "@/components/States";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { useApp, useUser } from "@/context/app-context";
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

const SCOPE_LABELS: Record<string, string> = {
  "user-read-playback-state": "Wiedergabestatus lesen (Skip-Tracker)",
  "user-read-currently-playing": "Aktuellen Song lesen",
  "user-library-read": "Lieblingssongs lesen",
  "user-library-modify": "Lieblingssongs ändern",
  "user-modify-playback-state": "Wiedergabe steuern",
  "playlist-modify-private": "Private Playlists ändern",
  "playlist-modify-public": "Öffentliche Playlists ändern",
  "playlist-read-private": "Private Playlists lesen",
  "user-read-recently-played": "Zuletzt gehörte Songs lesen",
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
      toast.success(`Konto in „${newName}“ umbenannt`);
      setName("");
      await refreshUser();
      void queryClient.invalidateQueries({ queryKey: ["accounts"] });
    },
    onError: (err) =>
      toast.error(`Umbenennen fehlgeschlagen: ${errorText(err)}`),
  });

  return (
    <Panel title="Konto">
      <dl>
        <ValueRow label="Konto-ID" value={user._id} />
        <ValueRow label="Name" value={user.username} />
        <ValueRow
          label="Neue Registrierungen"
          value={
            prefs
              ? prefs.allowRegistrations
                ? "Erlaubt"
                : "Nicht erlaubt"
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
          Konto umbenennen
        </label>
        <div className="flex gap-2">
          <Input
            id={inputId}
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder="Neuer Name (2 bis 64 Zeichen)"
            maxLength={64}
          />
          <Button type="submit" disabled={!valid || rename.isPending}>
            {rename.isPending && (
              <Loader2 className="mr-2 size-4 animate-spin" aria-hidden />
            )}
            Umbenennen
          </Button>
        </div>
        {trimmed.length === 1 && (
          <p className="text-muted-foreground text-xs">
            Der Name braucht mindestens zwei Zeichen.
          </p>
        )}
      </form>
    </Panel>
  );
}

function SpotifyAccount() {
  const me = useQuery({
    queryKey: ["spotify-me"],
    queryFn: api.spotifyMe,
    staleTime: 5 * 60_000,
  });
  const relogin =
    me.error instanceof ApiError && me.error.code === "SPOTIFY_RELOGIN";
  return (
    <Panel title="Verknüpftes Spotify-Konto">
      {me.isLoading && <Spinner />}
      {relogin && (
        <div className="grid gap-3 text-sm">
          <p className="text-muted-foreground">
            Die Verbindung zu Spotify ist abgelaufen oder wurde widerrufen.
            Verbinde dein Konto neu, damit weiter aufgezeichnet wird.
          </p>
          <div>
            <Button
              size="sm"
              onClick={() =>
                window.location.assign(spotifyLoginUrl("/settings/account"))
              }
            >
              Spotify neu verbinden
            </Button>
          </div>
        </div>
      )}
      {me.isError && !relogin && (
        <ErrorState error={me.error} retry={() => void me.refetch()} />
      )}
      {me.data && (
        <dl>
          <ValueRow label="Spotify-ID" value={me.data.id} />
          {me.data.display_name && (
            <ValueRow label="Anzeigename" value={me.data.display_name} />
          )}
          <ValueRow label="E-Mail" value={me.data.email ?? "–"} />
          <ValueRow
            label="Produkt"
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
  const { darkMode, setDarkMode } = useApp();
  return (
    <Panel title="Darstellung">
      <SettingRow
        label="Farbschema"
        description="Hell, dunkel oder wie im Betriebssystem eingestellt."
      >
        <Segmented<DarkMode>
          label="Farbschema"
          value={darkMode}
          onChange={setDarkMode}
          options={[
            { value: "follow", label: "System" },
            { value: "light", label: "Hell" },
            { value: "dark", label: "Dunkel" },
          ]}
        />
      </SettingRow>
    </Panel>
  );
}

function Reconnect() {
  const user = useUser();
  const missing = user.missingScopes ?? [];
  return (
    <Panel title="Spotify neu verbinden">
      <SettingRow
        label="Erneut bei Spotify anmelden"
        description={
          user.hasSpotifyToken === false
            ? "Die Verbindung zu Spotify fehlt. Ohne sie werden keine neuen Songs aufgezeichnet."
            : missing.length > 0
              ? "Für neue Funktionen fehlen Berechtigungen. Nach dem erneuten Anmelden sind sie freigegeben."
              : "Hilft, wenn die Aufzeichnung hängt oder Spotify die Verbindung getrennt hat."
        }
      >
        <Button
          variant={missing.length > 0 ? "default" : "outline"}
          onClick={() =>
            window.location.assign(spotifyLoginUrl("/settings/account"))
          }
        >
          Neu verbinden
        </Button>
      </SettingRow>
      {missing.length > 0 && (
        <div className="mt-3 border-t pt-3">
          <p className="text-muted-foreground text-sm">
            Fehlende Berechtigungen:
          </p>
          <ul className="text-muted-foreground mt-1 list-disc pl-5 text-sm">
            {missing.map((s) => (
              <li key={s}>
                {SCOPE_LABELS[s] ?? s} <span className="opacity-70">({s})</span>
              </li>
            ))}
          </ul>
        </div>
      )}
    </Panel>
  );
}

function PublicLink() {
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
          ? "Neuer Link erzeugt. Der alte Link funktioniert nicht mehr."
          : "Öffentlicher Link erzeugt",
      );
      await refreshUser();
    },
    onError: (err) =>
      toast.error(`Link konnte nicht erzeugt werden: ${errorText(err)}`),
  });

  return (
    <Panel title="Öffentlicher Link">
      <p className="text-muted-foreground text-sm leading-relaxed">
        Wer diesen Link hat, sieht deine Statistiken, kann aber nichts ändern.
        Erzeugst du einen neuen Link, funktioniert der alte sofort nicht mehr.
        Einzelne Seiten mit dem gewählten Zeitraum teilst du über „Seite teilen“
        in der Seitenleiste.
      </p>
      <div className="mt-4 grid gap-3">
        {link ? (
          <CopyField value={link} label="Öffentlicher Link" />
        ) : (
          <p className="text-sm">Es gibt noch keinen öffentlichen Link.</p>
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
            {link ? "Neu erzeugen" : "Link erzeugen"}
          </Button>
          {link && (
            <Button
              variant="ghost"
              className="text-destructive-foreground"
              onClick={() => setConfirmDelete(true)}
            >
              Link löschen
            </Button>
          )}
        </div>
      </div>
      <ConfirmDialog
        open={confirmDelete}
        title="Öffentlichen Link löschen?"
        description="Alle, die den Link haben, verlieren den Zugriff auf deine Statistiken."
        confirmLabel="Link löschen"
        destructive
        onClose={() => setConfirmDelete(false)}
        onConfirm={async () => {
          try {
            await api.deletePublicToken();
            toast.success("Öffentlicher Link gelöscht");
            await refreshUser();
          } catch (err) {
            toast.error(`Löschen fehlgeschlagen: ${errorText(err)}`);
          }
        }}
      />
    </Panel>
  );
}

import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { Eye, Trash2 } from "lucide-react";
import { toast } from "sonner";
import { ApiError } from "@/api/client";
import { api } from "@/api/endpoints";
import type { Account, GlobalPreferences } from "@/api/types";
import { Panel } from "@/components/Panel";
import { Spinner, errorText } from "@/components/States";
import { Button } from "@/components/ui/button";
import { Switch } from "@/components/ui/switch";
import { useApp, useUser } from "@/context/app-context";
import { DateFormatter } from "@/lib/date";
import { ConfirmDialog, SettingRow, SettingsColumns } from "./parts";

export default function AdminTab() {
  return (
    <SettingsColumns>
      <Accounts />
      <ServerPreferences />
    </SettingsColumns>
  );
}

function Accounts() {
  const me = useUser();
  const { accounts, startViewAs } = useApp();
  const queryClient = useQueryClient();
  const [pending, setPending] = useState<string | null>(null);
  const [toDelete, setToDelete] = useState<Account | null>(null);
  const isMe = (id: string) => id === me.id || id === me._id;
  const sorted = [...accounts].sort((a, b) =>
    a.username.localeCompare(b.username, "de"),
  );

  const setAdmin = async (a: Account, status: boolean) => {
    setPending(a.id);
    try {
      await api.setAdmin(a.id, status);
      toast.success(
        status
          ? `${a.username} ist jetzt Admin`
          : `${a.username} ist kein Admin mehr`,
      );
    } catch (err) {
      if (err instanceof ApiError && err.code === "CANNOT_HAVE_ZERO_ADMIN")
        toast.error("Es muss mindestens einen Admin geben");
      else toast.error(`Ändern fehlgeschlagen: ${errorText(err)}`);
    } finally {
      setPending(null);
      void queryClient.invalidateQueries({ queryKey: ["accounts"] });
      if (isMe(a.id)) void queryClient.invalidateQueries({ queryKey: ["me"] });
    }
  };

  return (
    <Panel
      title="Konten"
      description="Alle Konten auf diesem Server. Admins dürfen Einstellungen des Servers ändern. „Ansehen“ zeigt die Statistiken eines Kontos, ohne etwas ändern zu können."
    >
      {accounts.length === 0 && <Spinner />}
      <ul className="grid">
        {sorted.map((a) => {
          const self = isMe(a.id);
          return (
            <li
              key={a.id}
              className="flex flex-wrap items-center gap-x-4 gap-y-2 border-t py-3 first:border-t-0 first:pt-0"
            >
              <div className="min-w-0 flex-1 basis-40">
                <p className="truncate text-sm font-medium">
                  {a.username}
                  {self && (
                    <span className="text-muted-foreground font-normal">
                      {" "}
                      (du)
                    </span>
                  )}
                </p>
                <p className="text-muted-foreground text-xs">
                  {a.firstListenedAt
                    ? `Erster Song am ${DateFormatter.dayMonthYear(new Date(a.firstListenedAt))}`
                    : "Noch keine Songs aufgezeichnet"}
                </p>
              </div>
              <label className="flex items-center gap-2 text-sm">
                <Switch
                  checked={a.admin}
                  disabled={pending === a.id}
                  onCheckedChange={(v) => void setAdmin(a, v)}
                  aria-label={`${a.username} ist Admin`}
                />
                Admin
              </label>
              {!self && (
                <Button
                  variant="outline"
                  size="sm"
                  className="h-8"
                  aria-label={`Account von ${a.username} ansehen`}
                  onClick={() => startViewAs(a.id)}
                >
                  <Eye className="size-4" aria-hidden />
                  Ansehen
                </Button>
              )}
              <Button
                variant="ghost"
                size="icon"
                className="text-destructive-foreground size-8"
                aria-label={`Konto ${a.username} löschen`}
                onClick={() => setToDelete(a)}
              >
                <Trash2 className="size-4" />
              </Button>
            </li>
          );
        })}
      </ul>

      <ConfirmDialog
        open={toDelete !== null}
        title={`Konto ${toDelete?.username ?? ""} löschen?`}
        description="Das Konto und seine gesamte Hörgeschichte werden endgültig gelöscht. Das lässt sich nicht rückgängig machen."
        confirmLabel="Endgültig löschen"
        destructive
        requireText={toDelete?.username}
        onClose={() => setToDelete(null)}
        onConfirm={async () => {
          if (!toDelete) return;
          try {
            await api.deleteUser(toDelete.id);
            toast.success(`Konto ${toDelete.username} gelöscht`);
            if (isMe(toDelete.id)) {
              window.location.assign("/login");
              return;
            }
            void queryClient.invalidateQueries({ queryKey: ["accounts"] });
          } catch (err) {
            if (
              err instanceof ApiError &&
              err.code === "CANNOT_HAVE_ZERO_ADMIN"
            )
              toast.error("Es muss mindestens einen Admin geben");
            else toast.error(`Löschen fehlgeschlagen: ${errorText(err)}`);
          }
        }}
      >
        {toDelete !== null && isMe(toDelete.id) && (
          <p className="bg-signal-soft text-signal rounded-lg px-3 py-2 text-sm">
            Das ist dein eigenes Konto. Du wirst danach abgemeldet.
          </p>
        )}
      </ConfirmDialog>
    </Panel>
  );
}

function ServerPreferences() {
  const { prefs } = useApp();
  const queryClient = useQueryClient();
  const [busy, setBusy] = useState<keyof GlobalPreferences | null>(null);

  const update = async (
    key: keyof GlobalPreferences,
    value: boolean,
    success: string,
  ) => {
    setBusy(key);
    try {
      await api.setGlobalPreferences({ [key]: value });
      toast.success(success);
    } catch (err) {
      toast.error(`Speichern fehlgeschlagen: ${errorText(err)}`);
    } finally {
      setBusy(null);
      void queryClient.invalidateQueries({ queryKey: ["global-preferences"] });
    }
  };

  return (
    <Panel title="Server">
      {!prefs && <Spinner />}
      {prefs && (
        <>
          <SettingRow
            label="Registrierungen erlauben"
            htmlFor="pref-registrations"
            description="Neue Personen können sich mit ihrem Spotify-Konto anmelden und ein Konto anlegen."
          >
            <Switch
              id="pref-registrations"
              checked={prefs.allowRegistrations}
              disabled={busy !== null}
              onCheckedChange={(v) =>
                void update(
                  "allowRegistrations",
                  v,
                  v
                    ? "Registrierungen sind erlaubt"
                    : "Registrierungen sind gesperrt",
                )
              }
            />
          </SettingRow>
          <SettingRow
            label="Affinität erlauben"
            htmlFor="pref-affinity"
            description="Alle Konten können die Seite „Affinität“ öffnen und ihren Musikgeschmack mit anderen Konten vergleichen."
          >
            <Switch
              id="pref-affinity"
              checked={prefs.allowAffinity}
              disabled={busy !== null}
              onCheckedChange={(v) =>
                void update(
                  "allowAffinity",
                  v,
                  v ? "Affinität ist erlaubt" : "Affinität ist ausgeschaltet",
                )
              }
            />
          </SettingRow>
        </>
      )}
    </Panel>
  );
}

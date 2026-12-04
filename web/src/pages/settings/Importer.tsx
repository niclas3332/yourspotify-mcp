import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useId, useRef, useState } from "react";
import {
  AlertTriangle,
  CheckCircle2,
  FileJson,
  Loader2,
  MoreHorizontal,
  Upload,
} from "lucide-react";
import { toast } from "sonner";
import { ApiError } from "@/api/client";
import { api } from "@/api/endpoints";
import type { ImporterState, ImportStatus, ImportType } from "@/api/types";
import { Panel } from "@/components/Panel";
import { ErrorState, Spinner, errorText } from "@/components/States";
import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { DateFormatter } from "@/lib/date";
import { formatNumber } from "@/lib/format";
import { cn } from "@/lib/utils";

const TYPES: Record<
  ImportType,
  { label: string; prefix: string; text: string }
> = {
  privacy: {
    label: "Kontodaten (StreamingHistory*.json)",
    prefix: "StreamingHistory",
    text: "Die normalen Kontodaten von Spotify. Spotify braucht meist einige Tage bis eine Woche, bis die Daten kommen. Lade danach alle Dateien hoch, die mit StreamingHistory beginnen.",
  },
  "full-privacy": {
    label: "Erweiterter Streaming-Verlauf (Streaming_History_Audio*.json)",
    prefix: "Streaming_History_Audio",
    text: "Der erweiterte Streaming-Verlauf enthält deine gesamte Hörgeschichte. Spotify braucht dafür oft einige Wochen. Lade danach alle Dateien hoch, die mit Streaming_History_Audio beginnen.",
  },
};

const STATUS: Record<ImportStatus, string> = {
  progress: "Läuft",
  success: "Erfolgreich",
  failure: "Fehlgeschlagen",
  "failure-removed": "Fehlgeschlagen, bereinigt",
};

function importErrorText(err: unknown): string {
  if (err instanceof ApiError) {
    if (err.code === "ALREADY_IMPORTING")
      return "Für dieses Konto läuft schon ein Import. Warte, bis er fertig ist.";
    if (err.code === "IMPORT_INIT_FAILED")
      return "Der Import konnte nicht starten. Wahrscheinlich haben die Dateien nicht das erwartete Format.";
  }
  return `Der Import ist fehlgeschlagen: ${errorText(err)}`;
}

/** Import of Spotify data exports, with progress polling every 2 s while one runs. */
export default function Importer() {
  const queryClient = useQueryClient();
  const imports = useQuery({
    queryKey: ["imports"],
    queryFn: api.imports,
    refetchInterval: (q) =>
      (q.state.data ?? []).some((i) => i.status === "progress") ? 2000 : false,
  });
  const [type, setType] = useState<ImportType>("privacy");
  const [files, setFiles] = useState<File[]>([]);
  const [busy, setBusy] = useState(false);
  const inputRef = useRef<HTMLInputElement>(null);
  const inputId = useId();

  const list = [...(imports.data ?? [])].sort(
    (a, b) => new Date(b.createdAt).getTime() - new Date(a.createdAt).getTime(),
  );
  const running = list.find((i) => i.status === "progress");
  const def = TYPES[type];
  const wrong = files.filter((f) => !f.name.startsWith(def.prefix));

  const refresh = () =>
    queryClient.invalidateQueries({ queryKey: ["imports"] });

  const start = async () => {
    if (files.length === 0) return;
    setBusy(true);
    try {
      if (type === "privacy") await api.importPrivacy(files);
      else await api.importFullPrivacy(files);
      toast.success("Import gestartet");
      setFiles([]);
      if (inputRef.current) inputRef.current.value = "";
      await refresh();
    } catch (err) {
      toast.error(importErrorText(err));
    } finally {
      setBusy(false);
    }
  };

  const retry = async (st: ImporterState) => {
    try {
      await api.retryImport(st._id);
      toast.success("Import wird erneut versucht");
      await refresh();
    } catch (err) {
      toast.error(importErrorText(err));
    }
  };

  const clean = async (st: ImporterState) => {
    try {
      await api.cleanImport(st._id);
      toast.success("Import bereinigt");
      await refresh();
    } catch (err) {
      toast.error(`Bereinigen fehlgeschlagen: ${errorText(err)}`);
    }
  };

  return (
    <Panel
      title="Daten importieren"
      description="Ältere Hörgeschichte aus deinem Spotify-Datenexport übernehmen."
    >
      {imports.isLoading && <Spinner />}
      {imports.isError && (
        <ErrorState
          error={imports.error}
          retry={() => void imports.refetch()}
        />
      )}

      {running && (
        <div className="grid gap-2" role="status" aria-live="polite">
          <div className="flex items-baseline justify-between gap-3 text-sm">
            <span className="font-medium">Import läuft</span>
            <span className="tabular text-muted-foreground">
              {formatNumber(running.current)} von {formatNumber(running.total)}
            </span>
          </div>
          <div
            className="bg-muted h-2 overflow-hidden rounded-full"
            role="progressbar"
            aria-label="Fortschritt des Imports"
            aria-valuemin={0}
            aria-valuemax={running.total}
            aria-valuenow={running.current}
          >
            <div
              className="bg-primary h-full rounded-full transition-[width] duration-500"
              style={{
                width: `${running.total > 0 ? Math.min(100, (running.current / running.total) * 100) : 0}%`,
              }}
            />
          </div>
          <p className="text-muted-foreground text-xs">
            Der Stand wird alle 2 Sekunden aktualisiert.
          </p>
        </div>
      )}

      {imports.data && !running && (
        <div className="grid gap-4">
          <div className="grid gap-1.5">
            <span className="text-sm font-medium" id={`${inputId}-type`}>
              Art des Exports
            </span>
            <Select
              value={type}
              onValueChange={(v) => {
                setType(v as ImportType);
              }}
            >
              <SelectTrigger aria-labelledby={`${inputId}-type`}>
                <SelectValue />
              </SelectTrigger>
              <SelectContent position="popper">
                {(Object.keys(TYPES) as ImportType[]).map((k) => (
                  <SelectItem key={k} value={k}>
                    {TYPES[k].label}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
          <p className="text-muted-foreground text-sm leading-relaxed">
            {def.text} Den Export forderst du in den{" "}
            <a
              href="https://www.spotify.com/account/privacy/"
              target="_blank"
              rel="noreferrer"
              className="text-foreground underline underline-offset-4"
            >
              Datenschutzeinstellungen von Spotify
            </a>{" "}
            an.
          </p>

          <div className="grid gap-2">
            <input
              ref={inputRef}
              id={inputId}
              type="file"
              accept=".json,application/json"
              multiple
              className="sr-only"
              onChange={(e) => setFiles(Array.from(e.target.files ?? []))}
            />
            <label
              htmlFor={inputId}
              className="hover:bg-accent/50 flex cursor-pointer items-center gap-3 rounded-lg border border-dashed px-4 py-4 text-sm transition-colors"
            >
              <Upload
                className="text-muted-foreground size-5 shrink-0"
                aria-hidden
              />
              <span>
                <span className="font-medium">
                  {files.length > 0
                    ? `${files.length} Dateien ausgewählt`
                    : "Dateien auswählen"}
                </span>
                <span className="text-muted-foreground block">
                  {def.prefix}*.json, mehrere Dateien möglich
                </span>
              </span>
            </label>
            {files.length > 0 && (
              <ul className="grid gap-1 text-sm">
                {files.map((f) => (
                  <li key={f.name} className="flex items-center gap-2">
                    <FileJson
                      className="text-muted-foreground size-4 shrink-0"
                      aria-hidden
                    />
                    <span
                      className={cn(
                        "truncate",
                        !f.name.startsWith(def.prefix) && "text-bad",
                      )}
                    >
                      {f.name}
                    </span>
                  </li>
                ))}
              </ul>
            )}
            {files.length > 0 && wrong.length > 0 && (
              <p className="text-bad flex items-start gap-2 text-sm">
                <AlertTriangle className="mt-0.5 size-4 shrink-0" aria-hidden />
                {wrong.length === 1
                  ? "Eine Datei beginnt"
                  : `${wrong.length} Dateien beginnen`}{" "}
                nicht mit {def.prefix}. Der Import funktioniert dann
                wahrscheinlich nicht.
              </p>
            )}
            {files.length > 0 && wrong.length === 0 && (
              <p className="text-good flex items-center gap-2 text-sm">
                <CheckCircle2 className="size-4 shrink-0" aria-hidden />
                Die Dateinamen passen zum gewählten Export.
              </p>
            )}
          </div>
          <div>
            <Button
              onClick={() => void start()}
              disabled={files.length === 0 || busy}
            >
              {busy && (
                <Loader2 className="mr-2 size-4 animate-spin" aria-hidden />
              )}
              Import starten
            </Button>
          </div>
        </div>
      )}

      {list.length > 0 && (
        <div className="mt-5 border-t pt-4">
          <h3 className="mb-2 text-sm font-semibold">Bisherige Importe</h3>
          <ul className="grid">
            {list.map((st) => (
              <li
                key={st._id}
                className="flex items-center justify-between gap-3 border-t py-2.5 first:border-t-0"
              >
                <div className="min-w-0 text-sm">
                  <p className="font-medium">
                    {DateFormatter.listenedAt(new Date(st.createdAt))}
                  </p>
                  <p className="text-muted-foreground truncate">
                    {TYPES[st.type]?.label ?? st.type}
                  </p>
                </div>
                <div className="flex shrink-0 items-center gap-2 text-sm">
                  <span
                    className={cn(
                      st.status === "failure" && "text-bad",
                      st.status === "success" && "text-good",
                    )}
                  >
                    {STATUS[st.status] ?? st.status}
                  </span>
                  <span className="tabular text-muted-foreground">
                    {formatNumber(st.current)}/{formatNumber(st.total)}
                  </span>
                  {st.status === "failure" && (
                    <DropdownMenu>
                      <DropdownMenuTrigger asChild>
                        <Button
                          variant="ghost"
                          size="icon"
                          className="size-8"
                          aria-label="Aktionen für diesen Import"
                        >
                          <MoreHorizontal className="size-4" />
                        </Button>
                      </DropdownMenuTrigger>
                      <DropdownMenuContent align="end">
                        <DropdownMenuItem onSelect={() => void retry(st)}>
                          Erneut versuchen
                        </DropdownMenuItem>
                        <DropdownMenuItem
                          variant="destructive"
                          onSelect={() => void clean(st)}
                        >
                          Bereinigen
                        </DropdownMenuItem>
                      </DropdownMenuContent>
                    </DropdownMenu>
                  )}
                </div>
              </li>
            ))}
          </ul>
        </div>
      )}
    </Panel>
  );
}

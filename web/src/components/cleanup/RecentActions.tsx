import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { Loader2, Undo2 } from "lucide-react";
import { api } from "@/api/endpoints";
import type { CleanupAction } from "@/api/types";
import { Cover } from "@/components/Cover";
import { Panel } from "@/components/Panel";
import { EmptyState, ErrorState, Spinner } from "@/components/States";
import { Button } from "@/components/ui/button";
import { DateFormatter, relativeTime } from "@/lib/date";
import { imageFromUrl, joinNames } from "@/lib/format";

/** "Letzte Aktionen" with undo (GET /api/cleanup/actions, newest first, max. 50). */
export function RecentActions({
  onUndo,
}: {
  onUndo: (actionId: number) => Promise<void>;
}) {
  const actions = useQuery({
    queryKey: ["cleanup-actions"],
    queryFn: api.cleanupActions,
  });
  const [busy, setBusy] = useState<number | null>(null);

  const undo = async (id: number) => {
    setBusy(id);
    try {
      await onUndo(id);
    } finally {
      setBusy(null);
    }
  };

  return (
    <Panel
      id="cleanup-actions"
      title="Letzte Aktionen"
      description="Rückgängig fügt die Songs wieder an ihrem alten Platz in die Quelle ein und nimmt sie aus der Ablage. Bei Lieblingssongs setzt Spotify das Hinzufüge-Datum neu – die Songs stehen danach oben in der Liste."
    >
      {actions.isLoading && <Spinner className="py-4" />}
      {actions.isError && (
        <ErrorState
          error={actions.error}
          retry={() => void actions.refetch()}
        />
      )}
      {actions.data && actions.data.length === 0 && (
        <EmptyState title="Noch keine Aktionen">
          Hier erscheinen deine Aufräum-Aktionen, sobald du Songs verschiebst.
        </EmptyState>
      )}
      {actions.data && actions.data.length > 0 && (
        <ul className="grid grid-cols-[minmax(0,1fr)]">
          {actions.data.map((a) => (
            <ActionRow
              key={a.id}
              action={a}
              busy={busy === a.id}
              disabled={busy !== null}
              onUndo={() => void undo(a.id)}
            />
          ))}
        </ul>
      )}
    </Panel>
  );
}

function ActionRow({
  action: a,
  busy,
  disabled,
  onUndo,
}: {
  action: CleanupAction;
  busy: boolean;
  disabled: boolean;
  onUndo: () => void;
}) {
  const created = new Date(a.createdAt);
  const n = a.tracks.length;
  const names = a.tracks
    .slice(0, 3)
    .map((t) => `„${t.name}“ (${joinNames(t.artists)})`);
  const rest = n - names.length;
  return (
    <li className="flex flex-wrap items-center gap-x-4 gap-y-2 border-t py-3 first:border-t-0 first:pt-0">
      <div className="flex shrink-0 -space-x-3" aria-hidden>
        {a.tracks.slice(0, 3).map((t, i) => (
          <Cover
            key={`${t.id}-${i}`}
            images={imageFromUrl(t.album.image)}
            size={36}
            className="ring-card ring-2"
          />
        ))}
      </div>
      <div className="min-w-0 flex-1 basis-64">
        <p className="text-sm">
          <strong className="font-semibold">
            {n} {n === 1 ? "Song" : "Songs"}
          </strong>{" "}
          aus „{a.source.name}“{" "}
          {a.archive ? (
            <>nach „{a.archive.name}“ verschoben</>
          ) : (
            <>entfernt (ohne Ablage)</>
          )}
        </p>
        <p
          className="text-muted-foreground truncate text-sm"
          title={a.tracks.map((t) => t.name).join(", ")}
        >
          {names.join(", ")}
          {rest > 0 && ` und ${rest} weitere`}
        </p>
        <p className="text-muted-foreground text-xs">
          <time dateTime={a.createdAt} title={DateFormatter.dateTime(created)}>
            {relativeTime(created)}
          </time>
          {a.undoneAt && (
            <> · rückgängig gemacht {relativeTime(new Date(a.undoneAt))}</>
          )}
        </p>
      </div>
      {!a.undoneAt && (
        <Button
          size="sm"
          variant="outline"
          onClick={onUndo}
          disabled={disabled}
        >
          {busy ? (
            <Loader2 className="mr-1.5 size-4 animate-spin" aria-hidden />
          ) : (
            <Undo2 className="mr-1.5 size-4" aria-hidden />
          )}
          Rückgängig
        </Button>
      )}
    </li>
  );
}

import { useQuery } from "@tanstack/react-query";
import { useId, useState } from "react";
import { ArrowRightLeft, Loader2, Trash2 } from "lucide-react";
import { api } from "@/api/endpoints";
import type { PlaylistRef } from "@/api/types";
import { Cover } from "@/components/Cover";
import { ErrorState, Spinner } from "@/components/States";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import {
  LIKED_ELSEWHERE_HINT,
  loadArchiveChoice,
  suggestedArchiveName,
  type StoredArchive,
} from "@/lib/cleanup";

interface Props {
  source: PlaylistRef;
  count: number;
  /** selected songs that are liked elsewhere (hint only, nothing preselected) */
  likedElsewhere?: number;
  onClose: () => void;
  /** Moves the songs; rejects on error (dialog stays open). */
  onMove: (choice: StoredArchive) => Promise<void>;
  /** "Nur entfernen (ohne Ablage)": the page asks for confirmation. */
  onRemoveOnly: () => void;
}

/** "In Ablage verschieben": existing own playlist or a new one; remembers the last choice per source. */
export function ArchiveDialog({
  source,
  count,
  likedElsewhere = 0,
  onClose,
  onMove,
  onRemoveOnly,
}: Props) {
  const playlists = useQuery({
    queryKey: ["playlists"],
    queryFn: api.playlists,
    staleTime: 60_000,
  });
  const suggested = suggestedArchiveName(source.name);
  const [stored] = useState(() => loadArchiveChoice(source.id));
  // null = not chosen yet: "existing" when a fitting playlist exists, else "create"
  const [tab, setTab] = useState<"existing" | "create" | null>(
    stored ? ("playlistId" in stored ? "existing" : "create") : null,
  );
  const [name, setName] = useState(
    stored && "createName" in stored ? stored.createName : suggested,
  );
  const [picked, setPicked] = useState(
    stored && "playlistId" in stored ? stored.playlistId : "",
  );
  const [saving, setSaving] = useState(false);
  const nameId = useId();

  const options = (playlists.data ?? []).filter((p) => p.id !== source.id);
  // No remembered choice, but a playlist with the suggested name exists: offer it.
  const byName = !stored
    ? options.find((p) => p.name === suggested)
    : undefined;
  const playlistId = picked || byName?.id || "";
  const activeTab = tab ?? (byName ? "existing" : "create");
  const songs = `${count} ${count === 1 ? "Song" : "Songs"}`;
  const canSubmit =
    !saving &&
    (activeTab === "create" ? name.trim().length > 0 : playlistId !== "");

  const submit = async () => {
    if (!canSubmit) return;
    setSaving(true);
    try {
      if (activeTab === "create") await onMove({ createName: name.trim() });
      else
        await onMove({
          playlistId,
          name: options.find((p) => p.id === playlistId)?.name,
        });
      onClose();
    } catch {
      setSaving(false);
    }
  };

  return (
    <Dialog open onOpenChange={(open) => !open && !saving && onClose()}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>In Ablage verschieben</DialogTitle>
          <DialogDescription>
            {songs} kommen in eine Ablage-Playlist und werden danach aus „
            {source.name}“ entfernt. Du kannst das unter „Letzte Aktionen“
            rückgängig machen.
          </DialogDescription>
        </DialogHeader>
        {likedElsewhere > 0 && (
          <p className="bg-muted flex items-start gap-2 rounded-lg px-3 py-2 text-sm">
            <ArrowRightLeft
              className="text-muted-foreground mt-0.5 size-4 shrink-0"
              aria-hidden
            />
            <span>
              {likedElsewhere === 1
                ? "Ein ausgewählter Song wird"
                : `${likedElsewhere} ausgewählte Songs werden`}{" "}
              woanders gern gehört. {LIKED_ELSEWHERE_HINT}, zum Beispiel in eine
              passende Mood-Playlist statt in die Ablage.
            </span>
          </p>
        )}
        <form
          onSubmit={(e) => {
            e.preventDefault();
            void submit();
          }}
          className="grid gap-4"
        >
          <Tabs
            value={activeTab}
            onValueChange={(v) => setTab(v as "existing" | "create")}
          >
            <TabsList className="w-full">
              <TabsTrigger value="existing">Bestehende Playlist</TabsTrigger>
              <TabsTrigger value="create">Neue Playlist</TabsTrigger>
            </TabsList>
            <TabsContent value="existing" className="grid gap-2 pt-3">
              <Label>Ablage</Label>
              {playlists.isLoading && (
                <Spinner label="Playlists werden geladen …" />
              )}
              {playlists.isError && (
                <ErrorState
                  error={playlists.error}
                  retry={() => void playlists.refetch()}
                />
              )}
              {playlists.data && options.length === 0 && (
                <p className="text-muted-foreground text-sm">
                  Du hast noch keine andere eigene Playlist. Lege eine neue an.
                </p>
              )}
              {options.length > 0 && (
                <Select value={playlistId} onValueChange={setPicked}>
                  <SelectTrigger aria-label="Ablage-Playlist auswählen">
                    <SelectValue placeholder="Playlist auswählen" />
                  </SelectTrigger>
                  <SelectContent position="popper" className="max-h-72">
                    {options.map((p) => (
                      <SelectItem key={p.id} value={p.id}>
                        <span className="flex items-center gap-2">
                          <Cover images={p.images} size={24} />
                          <span className="truncate">{p.name}</span>
                        </span>
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              )}
            </TabsContent>
            <TabsContent value="create" className="grid gap-2 pt-3">
              <Label htmlFor={nameId}>Name der neuen Playlist</Label>
              <Input
                id={nameId}
                value={name}
                onChange={(e) => setName(e.target.value)}
                maxLength={100}
              />
              <p className="text-muted-foreground text-xs">
                Neue Ablagen sind privat.
              </p>
            </TabsContent>
          </Tabs>

          <DialogFooter>
            <Button
              type="button"
              variant="ghost"
              onClick={onClose}
              disabled={saving}
            >
              Abbrechen
            </Button>
            <Button type="submit" disabled={!canSubmit}>
              {saving && (
                <Loader2 className="mr-2 size-4 animate-spin" aria-hidden />
              )}
              Verschieben
            </Button>
          </DialogFooter>
          <div className="flex flex-wrap items-center gap-x-2 border-t pt-3 text-sm">
            <span className="text-muted-foreground">Ohne Ablage?</span>
            <Button
              type="button"
              variant="ghost"
              size="sm"
              className="text-bad hover:text-bad -ml-2 h-8"
              disabled={saving}
              onClick={() => {
                onClose();
                onRemoveOnly();
              }}
            >
              <Trash2 className="mr-1.5 size-4" aria-hidden />
              Nur entfernen …
            </Button>
          </div>
        </form>
      </DialogContent>
    </Dialog>
  );
}

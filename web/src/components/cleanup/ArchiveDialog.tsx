import { useQuery } from "@tanstack/react-query";
import { useId, useState } from "react";
import { useTranslation } from "react-i18next";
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
  likedElsewhereHint,
  loadArchiveChoice,
  suggestedArchiveName,
  type StoredArchive,
} from "@/lib/cleanup";
import { playlistName } from "@/lib/backups";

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
  const { t } = useTranslation("cleanup");
  const playlists = useQuery({
    queryKey: ["playlists"],
    queryFn: api.playlists,
    staleTime: 60_000,
  });
  const suggested = suggestedArchiveName(playlistName(source));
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
          <DialogTitle>{t("archiveDialog.title")}</DialogTitle>
          <DialogDescription>
            {t("archiveDialog.description", {
              count,
              source: playlistName(source),
            })}
          </DialogDescription>
        </DialogHeader>
        {likedElsewhere > 0 && (
          <p className="bg-muted flex items-start gap-2 rounded-lg px-3 py-2 text-sm">
            <ArrowRightLeft
              className="text-muted-foreground mt-0.5 size-4 shrink-0"
              aria-hidden
            />
            <span>
              {t("archiveDialog.likedElsewhere", {
                count: likedElsewhere,
                hint: likedElsewhereHint(),
              })}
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
              <TabsTrigger value="existing">
                {t("archiveDialog.existingTab")}
              </TabsTrigger>
              <TabsTrigger value="create">
                {t("archiveDialog.newTab")}
              </TabsTrigger>
            </TabsList>
            <TabsContent value="existing" className="grid gap-2 pt-3">
              <Label>{t("archiveDialog.archiveLabel")}</Label>
              {playlists.isLoading && (
                <Spinner label={t("archiveDialog.loadingPlaylists")} />
              )}
              {playlists.isError && (
                <ErrorState
                  error={playlists.error}
                  retry={() => void playlists.refetch()}
                />
              )}
              {playlists.data && options.length === 0 && (
                <p className="text-muted-foreground text-sm">
                  {t("archiveDialog.noOtherPlaylist")}
                </p>
              )}
              {options.length > 0 && (
                <Select value={playlistId} onValueChange={setPicked}>
                  <SelectTrigger
                    aria-label={t("archiveDialog.pickPlaylistAria")}
                  >
                    <SelectValue
                      placeholder={t("archiveDialog.pickPlaylist")}
                    />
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
              <Label htmlFor={nameId}>{t("archiveDialog.newName")}</Label>
              <Input
                id={nameId}
                value={name}
                onChange={(e) => setName(e.target.value)}
                maxLength={100}
              />
              <p className="text-muted-foreground text-xs">
                {t("archiveDialog.newPrivate")}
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
              {t("common:actions.cancel")}
            </Button>
            <Button type="submit" disabled={!canSubmit}>
              {saving && (
                <Loader2 className="mr-2 size-4 animate-spin" aria-hidden />
              )}
              {t("archiveDialog.move")}
            </Button>
          </DialogFooter>
          <div className="flex flex-wrap items-center gap-x-2 border-t pt-3 text-sm">
            <span className="text-muted-foreground">
              {t("archiveDialog.withoutArchive")}
            </span>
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
              {t("archiveDialog.removeOnly")}
            </Button>
          </div>
        </form>
      </DialogContent>
    </Dialog>
  );
}

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useId, useState } from "react";
import { useTranslation } from "react-i18next";
import { Loader2 } from "lucide-react";
import { toast } from "sonner";
import { api } from "@/api/endpoints";
import type { PlaylistContext } from "@/api/types";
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
import { Cover } from "./Cover";
import { spotifyErrorMessage } from "@/hooks/use-play";
import { ErrorState, Spinner } from "./States";

const COUNT_CHOICES = [10, 25, 50, 100];

interface Props {
  initialContext: PlaylistContext;
  suggestedName?: string;
  onClose: () => void;
}

/** "Zur Playlist hinzufügen": new playlist by name or add to one of the user's playlists. */
export function PlaylistDialog({
  initialContext,
  suggestedName,
  onClose,
}: Props) {
  const { t } = useTranslation("components");
  const queryClient = useQueryClient();
  const [context, setContext] = useState(initialContext);
  const [tab, setTab] = useState<"create" | "existing">("create");
  const [name, setName] = useState(suggestedName ?? "");
  const [playlistId, setPlaylistId] = useState("");
  const [saving, setSaving] = useState(false);
  const nameId = useId();

  const playlists = useQuery({
    queryKey: ["playlists"],
    queryFn: api.playlists,
    staleTime: 60_000,
  });

  const hasCount = context.type !== "specific";
  const songCount = context.type === "specific" ? context.songIds.length : null;
  const canSubmit =
    !saving &&
    (tab === "create" ? name.trim().length > 0 : playlistId !== "") &&
    (!hasCount || context.nb > 0);

  const submit = async () => {
    if (!canSubmit) return;
    setSaving(true);
    try {
      if (tab === "create") {
        await api.addToPlaylist(undefined, name.trim(), context);
        toast.success(t("playlistDialog.created", { name: name.trim() }));
      } else {
        await api.addToPlaylist(playlistId, undefined, context);
        const target = playlists.data?.find((p) => p.id === playlistId);
        toast.success(
          target
            ? t("playlistDialog.addedTo", { name: target.name })
            : t("playlistDialog.addedToPlaylist"),
        );
      }
      void queryClient.invalidateQueries({ queryKey: ["playlists"] });
      onClose();
    } catch (err) {
      const msg = spotifyErrorMessage(err, t("playlistDialog.saveFailed"));
      toast.error(msg.text);
      setSaving(false);
    }
  };

  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>{t("playlistDialog.title")}</DialogTitle>
          <DialogDescription>
            {songCount !== null
              ? t("playlistDialog.descriptionSongs", { count: songCount })
              : t("playlistDialog.description")}
          </DialogDescription>
        </DialogHeader>
        <form
          onSubmit={(e) => {
            e.preventDefault();
            void submit();
          }}
          className="grid gap-4"
        >
          <Tabs
            value={tab}
            onValueChange={(v) => setTab(v as "create" | "existing")}
          >
            <TabsList className="w-full">
              <TabsTrigger value="create">
                {t("playlistDialog.newTab")}
              </TabsTrigger>
              <TabsTrigger value="existing">
                {t("playlistDialog.existingTab")}
              </TabsTrigger>
            </TabsList>
            <TabsContent value="create" className="grid gap-2 pt-3">
              <Label htmlFor={nameId}>{t("playlistDialog.name")}</Label>
              <Input
                id={nameId}
                value={name}
                onChange={(e) => setName(e.target.value)}
                placeholder={t("playlistDialog.namePlaceholder")}
                autoFocus
                maxLength={100}
              />
            </TabsContent>
            <TabsContent value="existing" className="grid gap-2 pt-3">
              <Label>{t("playlistDialog.playlist")}</Label>
              {playlists.isLoading && (
                <Spinner label={t("playlistDialog.loading")} />
              )}
              {playlists.isError && (
                <ErrorState
                  error={playlists.error}
                  retry={() => void playlists.refetch()}
                />
              )}
              {playlists.data && playlists.data.length === 0 && (
                <p className="text-muted-foreground text-sm">
                  {t("playlistDialog.noPlaylists")}
                </p>
              )}
              {playlists.data && playlists.data.length > 0 && (
                <Select value={playlistId} onValueChange={setPlaylistId}>
                  <SelectTrigger
                    aria-label={t("playlistDialog.choosePlaylist")}
                  >
                    <SelectValue
                      placeholder={t("playlistDialog.choosePlaylist")}
                    />
                  </SelectTrigger>
                  <SelectContent position="popper" className="max-h-72">
                    {playlists.data.map((p) => (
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
          </Tabs>

          {hasCount && (
            <CountChooser
              value={context.nb}
              onChange={(nb) => setContext({ ...context, nb })}
            />
          )}

          <DialogFooter>
            <Button type="button" variant="ghost" onClick={onClose}>
              {t("common:actions.cancel")}
            </Button>
            <Button type="submit" disabled={!canSubmit}>
              {saving && (
                <Loader2 className="mr-2 size-4 animate-spin" aria-hidden />
              )}
              {tab === "create"
                ? t("playlistDialog.create")
                : t("common:actions.add")}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

function CountChooser({
  value,
  onChange,
}: {
  value: number;
  onChange: (n: number) => void;
}) {
  const { t } = useTranslation("components");
  const [custom, setCustom] = useState(!COUNT_CHOICES.includes(value));
  const inputId = useId();
  return (
    <fieldset className="grid gap-2">
      <legend className="mb-2 text-sm font-medium">
        {t("playlistDialog.count.label")}
      </legend>
      <div
        className="flex flex-wrap gap-1.5"
        role="radiogroup"
        aria-label={t("playlistDialog.count.label")}
      >
        {COUNT_CHOICES.map((n) => {
          const active = !custom && value === n;
          return (
            <button
              key={n}
              type="button"
              role="radio"
              aria-checked={active}
              onClick={() => {
                setCustom(false);
                onChange(n);
              }}
              className={
                "tabular h-9 min-w-12 rounded-md border px-3 text-sm transition-colors " +
                (active
                  ? "border-primary bg-primary text-primary-foreground font-semibold"
                  : "hover:bg-accent")
              }
            >
              {n}
            </button>
          );
        })}
        <button
          type="button"
          role="radio"
          aria-checked={custom}
          onClick={() => setCustom(true)}
          className={
            "h-9 rounded-md border px-3 text-sm transition-colors " +
            (custom
              ? "border-primary bg-primary text-primary-foreground font-semibold"
              : "hover:bg-accent")
          }
        >
          {t("playlistDialog.count.custom")}
        </button>
      </div>
      {custom && (
        <div className="flex items-center gap-2">
          <Label htmlFor={inputId} className="sr-only">
            {t("playlistDialog.count.customLabel")}
          </Label>
          <Input
            id={inputId}
            type="number"
            inputMode="numeric"
            min={1}
            max={10000}
            value={value || ""}
            onChange={(e) =>
              onChange(
                Math.max(
                  0,
                  Math.min(10000, Math.floor(Number(e.target.value) || 0)),
                ),
              )
            }
            className="w-32"
            autoFocus
          />
          <span className="text-muted-foreground text-sm">
            {t("playlistDialog.count.songs")}
          </span>
        </div>
      )}
    </fieldset>
  );
}

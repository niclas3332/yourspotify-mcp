import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { Link, useNavigate, useParams } from "react-router";
import { ArrowLeft, Maximize2, Share2, Trash2 } from "lucide-react";
import { toast } from "sonner";
import { api } from "@/api/endpoints";
import type { WrappedDetail, WrappedEntry } from "@/api/types";
import { PageHeader } from "@/components/PageHeader";
import { Panel } from "@/components/Panel";
import { ErrorState, Spinner, errorText } from "@/components/States";
import { Button } from "@/components/ui/button";
import { Switch } from "@/components/ui/switch";
import { UploadZipButton } from "@/components/wrapped/UploadZipButton";
import { relativeTime } from "@/lib/date";
import {
  WRAPPED_ALLOW,
  formatBytes,
  formatWrappedPeriod,
  wrappedSandbox,
} from "@/lib/wrapped";
import { ConfirmDialog, CopyField } from "@/pages/settings/parts";

export default function WrappedView() {
  const { t } = useTranslation("wrapped");
  const { id = "" } = useParams();
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  // Set after a delete: stops the detail query from loading it again.
  const [deleted, setDeleted] = useState(false);
  // The view URL carries a signed token; a refetch would reload the iframe,
  // so the detail is only refetched after own changes.
  const q = useQuery({
    queryKey: ["wrapped", id],
    queryFn: () => api.wrapped(id),
    enabled: !deleted,
    staleTime: Infinity,
    refetchOnWindowFocus: false,
  });
  const frame = useRef<HTMLIFrameElement>(null);
  const [confirmDelete, setConfirmDelete] = useState(false);
  const w = q.data;

  /** Takes over changed fields without a new view URL (iframe stays). */
  const merge = (entry: WrappedEntry) => {
    queryClient.setQueryData<WrappedDetail>(["wrapped", id], (old) =>
      old ? { ...old, ...entry } : old,
    );
    void queryClient.invalidateQueries({
      queryKey: ["wrapped"],
      exact: true,
    });
  };

  if (deleted) return null;
  if (q.isLoading) return <Spinner className="py-10" />;
  if (q.isError || !w)
    return <ErrorState error={q.error} retry={() => void q.refetch()} />;

  const period = formatWrappedPeriod(w.periodFrom, w.periodTo);
  return (
    <>
      <PageHeader
        title={w.title}
        showInterval={false}
        leading={
          <Link
            to="/wrapped"
            className="text-muted-foreground hover:text-foreground rounded-md"
            aria-label={t("view.backLabel")}
            title={t("view.backTitle")}
          >
            <ArrowLeft className="size-6" aria-hidden />
          </Link>
        }
        subtitle={[
          period,
          w.createdBy ? t("byline.by", { name: w.createdBy }) : null,
          t("byline.updated", { time: relativeTime(new Date(w.updatedAt)) }),
        ]
          .filter(Boolean)
          .join(" · ")}
        actions={
          <Button
            variant="outline"
            onClick={() => void frame.current?.requestFullscreen?.()}
          >
            <Maximize2 className="mr-2 size-4" aria-hidden />
            {t("view.fullscreen")}
          </Button>
        }
      />

      <div className="grid gap-5">
        {w.summary && (
          <p className="max-w-prose text-[15px] leading-relaxed">{w.summary}</p>
        )}

        <div className="overflow-hidden rounded-xl border bg-black">
          <iframe
            ref={frame}
            key={w.viewUrl}
            src={w.viewUrl}
            title={w.title}
            sandbox={wrappedSandbox(w.viewUrl)}
            allow={WRAPPED_ALLOW}
            allowFullScreen
            className="block h-[min(85dvh,920px)] w-full border-0"
          />
        </div>

        <div className="grid gap-4 lg:grid-cols-2 lg:gap-5">
          <SharePanel entry={w} onChange={merge} />
          <Panel
            title={t("view.files")}
            description={t("view.filesDescription", {
              count: w.fileCount,
              size: formatBytes(w.sizeBytes),
            })}
          >
            <ul className="text-muted-foreground grid max-h-48 gap-0.5 overflow-y-auto text-sm">
              {w.files.map((f) => (
                <li key={f.path} className="flex justify-between gap-3">
                  <span className="text-foreground truncate font-mono text-xs leading-5">
                    {f.path}
                  </span>
                  <span className="tabular shrink-0 text-xs leading-5">
                    {formatBytes(f.size)}
                  </span>
                </li>
              ))}
            </ul>
            <div className="mt-4 flex flex-wrap gap-2">
              <UploadZipButton
                id={w.id}
                label={t("view.replaceZip")}
                onDone={() => {
                  void queryClient.invalidateQueries({ queryKey: ["wrapped"] });
                }}
              />
              <Button
                variant="outline"
                className="text-destructive-foreground"
                onClick={() => setConfirmDelete(true)}
              >
                <Trash2 className="mr-2 size-4" aria-hidden />
                {t("common:actions.delete")}
              </Button>
            </div>
          </Panel>
        </div>
      </div>

      <ConfirmDialog
        open={confirmDelete}
        title={t("view.confirmDeleteTitle")}
        description={t("view.confirmDeleteDescription", { title: w.title })}
        confirmLabel={t("common:actions.delete")}
        destructive
        onClose={() => setConfirmDelete(false)}
        onConfirm={async () => {
          try {
            await api.deleteWrapped(w.id);
            toast.success(t("view.deleted"));
            setDeleted(true);
            navigate("/wrapped");
            queryClient.removeQueries({ queryKey: ["wrapped", id] });
            void queryClient.invalidateQueries({
              queryKey: ["wrapped"],
              exact: true,
            });
          } catch (err) {
            toast.error(t("view.deleteFailed", { error: errorText(err) }));
          }
        }}
      />
    </>
  );
}

function SharePanel({
  entry,
  onChange,
}: {
  entry: WrappedEntry;
  onChange: (entry: WrappedEntry) => void;
}) {
  const { t } = useTranslation("wrapped");
  const [busy, setBusy] = useState(false);
  const canShare = typeof navigator !== "undefined" && "share" in navigator;

  const toggle = async (enabled: boolean) => {
    setBusy(true);
    try {
      const res = await api.setWrappedShared(entry.id, enabled);
      onChange(res);
      toast.success(enabled ? t("share.linkOn") : t("share.linkOff"));
    } catch (err) {
      toast.error(t("share.changeFailed", { error: errorText(err) }));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Panel title={t("share.title")} description={t("share.description")}>
      <div className="grid gap-4">
        <label className="flex items-center justify-between gap-4 text-sm font-medium">
          {t("share.publicLink")}
          <Switch
            checked={entry.shared}
            disabled={busy}
            onCheckedChange={(v) => void toggle(v)}
          />
        </label>
        {entry.shared && entry.shareUrl && (
          <>
            <CopyField value={entry.shareUrl} label={t("share.linkLabel")} />
            {canShare && (
              <Button
                variant="secondary"
                className="justify-self-start"
                onClick={() =>
                  void navigator
                    .share({ title: entry.title, url: entry.shareUrl })
                    .catch(() => undefined)
                }
              >
                <Share2 className="mr-2 size-4" aria-hidden />
                {t("share.shareButton")}
              </Button>
            )}
            <p className="text-muted-foreground text-xs">{t("share.hint")}</p>
          </>
        )}
      </div>
    </Panel>
  );
}

// Overlay with the release notes (src/changelog/CHANGELOG*.md, bundled into
// the app). Opened by clicking the version at the bottom of the sidebar.
import Markdown, { type Components } from "react-markdown";
import { useTranslation } from "react-i18next";
import changelogDe from "@/changelog/CHANGELOG.de.md?raw";
import changelogEn from "@/changelog/CHANGELOG.md?raw";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { currentLanguage } from "@/i18n";
import { formatVersion } from "@/lib/format";

const components: Components = {
  // The dialog title replaces the "# Release notes" heading of the file.
  h1: () => null,
  h2: ({ node: _node, ...props }) => (
    <h2
      className="border-t pt-5 text-base font-semibold first:border-t-0 first:pt-0"
      {...props}
    />
  ),
  h3: ({ node: _node, ...props }) => (
    <h3 className="mt-1 text-sm font-semibold" {...props} />
  ),
  p: ({ node: _node, ...props }) => (
    <p className="text-muted-foreground text-sm" {...props} />
  ),
  ul: ({ node: _node, ...props }) => (
    <ul className="grid list-disc gap-1 pl-5 text-sm" {...props} />
  ),
  a: ({ node: _node, ...props }) => (
    <a
      className="text-foreground underline underline-offset-2"
      target="_blank"
      rel="noreferrer"
      {...props}
    />
  ),
  code: ({ node: _node, ...props }) => (
    <code
      className="bg-muted rounded px-1 py-0.5 text-[0.85em] break-words"
      {...props}
    />
  ),
  hr: () => null,
};

export function ReleaseNotesDialog({
  open,
  onOpenChange,
  version,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** Installed version as returned by /api/version. */
  version: string;
}) {
  const { t } = useTranslation("layout");
  const changelog = currentLanguage() === "de" ? changelogDe : changelogEn;
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-h-[85vh] overflow-y-auto sm:max-w-2xl">
        <DialogHeader>
          <DialogTitle>{t("releaseNotes.title")}</DialogTitle>
          <DialogDescription>
            {t("releaseNotes.installed", { version: formatVersion(version) })}
          </DialogDescription>
        </DialogHeader>
        <div className="grid gap-3">
          <Markdown components={components}>{changelog}</Markdown>
        </div>
      </DialogContent>
    </Dialog>
  );
}

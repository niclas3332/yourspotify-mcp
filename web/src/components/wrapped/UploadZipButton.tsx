import { useRef, useState } from "react";
import { Loader2, Upload } from "lucide-react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import { api } from "@/api/endpoints";
import type { WrappedEntry } from "@/api/types";
import { errorText } from "@/components/States";
import { Button, type ButtonProps } from "@/components/ui/button";

/**
 * Uploads a ZIP file (index.html plus assets) as a new Wrapped, or replaces
 * the files of the Wrapped `id`.
 */
export function UploadZipButton({
  id,
  label,
  onDone,
  variant = "outline",
}: {
  id?: string;
  label: string;
  onDone: (entry: WrappedEntry) => void;
  variant?: ButtonProps["variant"];
}) {
  const { t } = useTranslation("wrapped");
  const input = useRef<HTMLInputElement>(null);
  const [busy, setBusy] = useState(false);

  const upload = async (file: File) => {
    setBusy(true);
    try {
      const entry = await api.uploadWrapped(file, id);
      toast.success(id ? t("upload.replaced") : t("upload.uploaded"), {
        description: entry.title,
      });
      onDone(entry);
    } catch (err) {
      toast.error(t("upload.failed"), { description: errorText(err) });
    } finally {
      setBusy(false);
      if (input.current) input.current.value = "";
    }
  };

  return (
    <>
      <input
        ref={input}
        type="file"
        accept=".zip,application/zip"
        className="hidden"
        onChange={(e) => {
          const file = e.target.files?.[0];
          if (file) void upload(file);
        }}
      />
      <Button
        variant={variant}
        disabled={busy}
        onClick={() => input.current?.click()}
        title={t("upload.title")}
      >
        {busy ? (
          <Loader2 className="mr-2 size-4 animate-spin" aria-hidden />
        ) : (
          <Upload className="mr-2 size-4" aria-hidden />
        )}
        {label}
      </Button>
    </>
  );
}

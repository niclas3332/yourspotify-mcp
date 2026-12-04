import { useRef, useState } from "react";
import { Loader2, Upload } from "lucide-react";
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
  const input = useRef<HTMLInputElement>(null);
  const [busy, setBusy] = useState(false);

  const upload = async (file: File) => {
    setBusy(true);
    try {
      const entry = await api.uploadWrapped(file, id);
      toast.success(id ? "Dateien ersetzt" : "Wrapped hochgeladen", {
        description: entry.title,
      });
      onDone(entry);
    } catch (err) {
      toast.error("Upload fehlgeschlagen", { description: errorText(err) });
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
        title="ZIP-Datei mit index.html und weiteren Dateien (max. 30 MB)"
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

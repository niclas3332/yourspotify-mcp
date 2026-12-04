import type { ReactNode } from "react";
import { AlertCircle, Loader2 } from "lucide-react";
import { ApiError } from "@/api/client";
import { cn } from "@/lib/utils";

export function Spinner({
  className,
  label = "Lädt …",
}: {
  className?: string;
  label?: string;
}) {
  return (
    <span
      role="status"
      className={cn(
        "text-muted-foreground inline-flex items-center gap-2 text-sm",
        className,
      )}
    >
      <Loader2 className="size-4 animate-spin" aria-hidden />
      <span>{label}</span>
    </span>
  );
}

export function EmptyState({
  title,
  children,
  icon,
  action,
  className,
}: {
  title: ReactNode;
  children?: ReactNode;
  icon?: ReactNode;
  action?: ReactNode;
  className?: string;
}) {
  return (
    <div className={cn("flex flex-col items-start gap-2 py-6", className)}>
      {icon && <div className="text-muted-foreground">{icon}</div>}
      <p className="font-medium">{title}</p>
      {children && (
        <div className="text-muted-foreground max-w-prose text-sm leading-relaxed">
          {children}
        </div>
      )}
      {action && <div className="mt-2">{action}</div>}
    </div>
  );
}

/** Error text for an API error (German). */
export function errorText(err: unknown): string {
  if (err instanceof ApiError) {
    if (err.status === 403) return "Dafür fehlen dir die Rechte.";
    if (err.status === 404) return "Nicht gefunden.";
    if (err.status >= 500)
      return `Der Server hat einen Fehler gemeldet (${err.status}${err.code ? `, ${err.code}` : ""}).`;
    return err.message || err.code || `Fehler ${err.status}`;
  }
  if (err instanceof TypeError) return "Der Server ist nicht erreichbar.";
  return "Unbekannter Fehler.";
}

export function ErrorState({
  error,
  retry,
  className,
}: {
  error: unknown;
  retry?: () => void;
  className?: string;
}) {
  return (
    <div
      role="alert"
      className={cn(
        "text-bad flex flex-wrap items-center gap-2 py-4 text-sm",
        className,
      )}
    >
      <AlertCircle className="size-4 shrink-0" aria-hidden />
      <span>Konnte nicht geladen werden: {errorText(error)}</span>
      {retry && (
        <button
          type="button"
          onClick={retry}
          className="text-foreground underline underline-offset-4"
        >
          Erneut versuchen
        </button>
      )}
    </div>
  );
}

// Small building blocks of the settings page.
import {
  useId,
  useRef,
  useState,
  type KeyboardEvent,
  type ReactNode,
} from "react";
import { Check, ChevronsUpDown, Copy, Loader2 } from "lucide-react";
import { Trans, useTranslation } from "react-i18next";
import { toast } from "sonner";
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
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/components/ui/popover";
import { cn } from "@/lib/utils";

/** One setting: label and description left, control right (stacks on narrow cards). */
export function SettingRow({
  label,
  description,
  children,
  htmlFor,
  className,
}: {
  label: ReactNode;
  description?: ReactNode;
  children?: ReactNode;
  htmlFor?: string;
  className?: string;
}) {
  return (
    <div
      className={cn(
        "flex flex-wrap items-center justify-between gap-x-6 gap-y-2 border-t py-3 first:border-t-0 first:pt-0 last:pb-0",
        className,
      )}
    >
      <div className="min-w-0 flex-1 basis-56">
        {htmlFor ? (
          <label htmlFor={htmlFor} className="text-sm font-medium">
            {label}
          </label>
        ) : (
          <p className="text-sm font-medium">{label}</p>
        )}
        {description && (
          <div className="text-muted-foreground mt-0.5 text-sm leading-relaxed">
            {description}
          </div>
        )}
      </div>
      {children !== undefined && (
        <div className="flex max-w-full min-w-0 items-center gap-2">
          {children}
        </div>
      )}
    </div>
  );
}

/** Read-only value row (ids, mail …). */
export function ValueRow({
  label,
  value,
}: {
  label: string;
  value: ReactNode;
}) {
  return (
    <div className="flex flex-wrap items-baseline justify-between gap-x-6 gap-y-1 border-t py-2.5 first:border-t-0 first:pt-0">
      <dt className="text-muted-foreground text-sm">{label}</dt>
      <dd className="min-w-0 text-sm font-medium break-all">{value}</dd>
    </div>
  );
}

/** Segmented control (radiogroup). */
export function Segmented<T extends string>({
  value,
  options,
  onChange,
  label,
}: {
  value: T;
  options: { value: T; label: string }[];
  onChange: (v: T) => void;
  label: string;
}) {
  return (
    <div
      role="radiogroup"
      aria-label={label}
      className="bg-muted inline-flex rounded-lg p-1"
    >
      {options.map((o) => {
        const active = o.value === value;
        return (
          <button
            key={o.value}
            type="button"
            role="radio"
            aria-checked={active}
            onClick={() => onChange(o.value)}
            className={cn(
              "h-8 rounded-md px-3 text-sm whitespace-nowrap transition-colors",
              active
                ? "bg-card text-foreground font-semibold shadow-[0_1px_0_0_var(--border)]"
                : "text-muted-foreground hover:text-foreground",
            )}
          >
            {o.label}
          </button>
        );
      })}
    </div>
  );
}

/** Monospace-free code field with copy button. */
export function CopyField({ value, label }: { value: string; label: string }) {
  const { t } = useTranslation("settings");
  const [copied, setCopied] = useState(false);
  const id = useId();
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(value);
      setCopied(true);
      toast.success(t("copyField.copied"));
      setTimeout(() => setCopied(false), 2000);
    } catch {
      toast.error(t("copyField.copyFailed"));
    }
  };
  return (
    <div className="flex w-full min-w-0 items-center gap-2">
      <label htmlFor={id} className="sr-only">
        {label}
      </label>
      <input
        id={id}
        readOnly
        value={value}
        onFocus={(e) => e.currentTarget.select()}
        className="bg-muted h-10 min-w-0 flex-1 rounded-md border px-3 text-sm"
      />
      <Button
        type="button"
        variant="outline"
        size="icon"
        onClick={() => void copy()}
        aria-label={t("copyField.copyLabel", { label })}
      >
        {copied ? <Check className="size-4" /> : <Copy className="size-4" />}
      </Button>
    </div>
  );
}

/** Confirmation dialog; optional text the user must type to enable the action. */
export function ConfirmDialog({
  open,
  title,
  description,
  confirmLabel,
  destructive,
  requireText,
  onConfirm,
  onClose,
  children,
}: {
  open: boolean;
  title: string;
  description?: ReactNode;
  confirmLabel: string;
  destructive?: boolean;
  requireText?: string;
  onConfirm: () => Promise<void> | void;
  onClose: () => void;
  children?: ReactNode;
}) {
  const { t } = useTranslation("settings");
  const [typed, setTyped] = useState("");
  const [busy, setBusy] = useState(false);
  const id = useId();
  const blocked = requireText !== undefined && typed.trim() !== requireText;

  const run = async () => {
    setBusy(true);
    try {
      await onConfirm();
      setTyped("");
      onClose();
    } finally {
      setBusy(false);
    }
  };

  return (
    <Dialog
      open={open}
      onOpenChange={(o) => {
        if (!o) {
          setTyped("");
          onClose();
        }
      }}
    >
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
          {description && <DialogDescription>{description}</DialogDescription>}
        </DialogHeader>
        {children}
        {requireText !== undefined && (
          <div className="grid gap-1.5">
            <Label htmlFor={id}>
              <Trans
                t={t}
                i18nKey="confirmDialog.typeToConfirm"
                values={{ text: requireText }}
                components={{ strong: <strong /> }}
              />
            </Label>
            <Input
              id={id}
              value={typed}
              onChange={(e) => setTyped(e.target.value)}
              autoComplete="off"
              autoFocus
            />
          </div>
        )}
        <DialogFooter>
          <Button variant="ghost" onClick={onClose}>
            {t("common:actions.cancel")}
          </Button>
          <Button
            variant={destructive ? "destructive" : "default"}
            disabled={busy || blocked}
            onClick={() => void run()}
          >
            {busy && (
              <Loader2 className="mr-2 size-4 animate-spin" aria-hidden />
            )}
            {confirmLabel}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

/** Masonry-like two columns of panels. */
export function SettingsColumns({ children }: { children: ReactNode }) {
  return (
    <div className="columns-1 gap-5 xl:columns-2 [&>*]:mb-5 [&>*]:break-inside-avoid">
      {children}
    </div>
  );
}

export interface SearchOption {
  value: string;
  label: string;
  /** Extra text that the filter also matches (e.g. the code). */
  hint?: string;
}

/** Select with a filter field, for long lists (time zones, locales). */
export function SearchSelect({
  value,
  options,
  onChange,
  label,
  placeholder,
  disabled,
}: {
  value: string;
  options: SearchOption[];
  onChange: (value: string) => void;
  label: string;
  placeholder?: string;
  disabled?: boolean;
}) {
  const { t } = useTranslation("settings");
  const [open, setOpen] = useState(false);
  const [filter, setFilter] = useState("");
  const [active, setActive] = useState(0);
  const listRef = useRef<HTMLDivElement>(null);
  const listId = useId();
  const current = options.find((o) => o.value === value);
  const q = filter.trim().toLowerCase();
  const shown = q
    ? options.filter(
        (o) =>
          o.label.toLowerCase().includes(q) ||
          o.value.toLowerCase().includes(q) ||
          o.hint?.toLowerCase().includes(q),
      )
    : options;

  const pick = (v: string) => {
    onChange(v);
    setOpen(false);
    setFilter("");
  };

  const move = (to: number) => {
    const next = Math.max(0, Math.min(shown.length - 1, to));
    setActive(next);
    listRef.current
      ?.querySelector<HTMLElement>(`[data-index="${next}"]`)
      ?.scrollIntoView({ block: "nearest" });
  };

  const onKeyDown = (e: KeyboardEvent<HTMLInputElement>) => {
    if (e.key === "ArrowDown") {
      e.preventDefault();
      move(active + 1);
    } else if (e.key === "ArrowUp") {
      e.preventDefault();
      move(active - 1);
    } else if (e.key === "Enter") {
      e.preventDefault();
      const o = shown[active];
      if (o) pick(o.value);
    }
  };

  return (
    <Popover
      open={open}
      onOpenChange={(o) => {
        setOpen(o);
        if (o) {
          const i = shown.findIndex((x) => x.value === value);
          setActive(i < 0 ? 0 : i);
          requestAnimationFrame(() =>
            listRef.current
              ?.querySelector<HTMLElement>('[aria-selected="true"]')
              ?.scrollIntoView({ block: "center" }),
          );
        } else setFilter("");
      }}
    >
      <PopoverTrigger asChild>
        <Button
          variant="outline"
          role="combobox"
          aria-expanded={open}
          aria-label={`${label}: ${current?.label ?? value}`}
          disabled={disabled}
          className="w-72 max-w-full justify-between font-normal"
        >
          <span className="truncate">{current?.label ?? value}</span>
          <ChevronsUpDown
            className="text-muted-foreground ml-2 size-4 shrink-0"
            aria-hidden
          />
        </Button>
      </PopoverTrigger>
      <PopoverContent align="end" className="w-80 max-w-[calc(100vw-2rem)] p-0">
        <div className="border-b p-2">
          <Input
            value={filter}
            onChange={(e) => {
              setFilter(e.target.value);
              setActive(0);
            }}
            onKeyDown={onKeyDown}
            placeholder={placeholder ?? t("searchSelect.placeholder")}
            aria-label={t("searchSelect.filterLabel", { label })}
            aria-controls={listId}
            aria-activedescendant={
              shown[active] ? `${listId}-${active}` : undefined
            }
            className="h-9"
            autoFocus
          />
        </div>
        <div
          ref={listRef}
          id={listId}
          role="listbox"
          aria-label={label}
          className="max-h-72 overflow-y-auto p-1"
        >
          {shown.length === 0 && (
            <p className="text-muted-foreground px-2 py-3 text-sm">
              {t("searchSelect.noResults")}
            </p>
          )}
          {shown.map((o, i) => (
            <div
              key={o.value}
              id={`${listId}-${i}`}
              data-index={i}
              role="option"
              aria-selected={o.value === value}
              onClick={() => pick(o.value)}
              onMouseMove={() => setActive(i)}
              className={cn(
                "flex cursor-pointer items-center justify-between gap-3 rounded-sm px-2 py-1.5 text-sm",
                i === active && "bg-accent text-accent-foreground",
              )}
            >
              <span className="min-w-0 truncate">{o.label}</span>
              <span className="flex shrink-0 items-center gap-2">
                {o.hint && (
                  <span className="text-muted-foreground text-xs">
                    {o.hint}
                  </span>
                )}
                {o.value === value && <Check className="size-4" aria-hidden />}
              </span>
            </div>
          ))}
        </div>
      </PopoverContent>
    </Popover>
  );
}

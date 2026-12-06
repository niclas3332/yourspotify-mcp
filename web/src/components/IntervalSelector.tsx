import { useId, useState } from "react";
import { CalendarRange, Check } from "lucide-react";
import { useTranslation } from "react-i18next";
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
import {
  endOfDay,
  fromInputDate,
  intervalToDisplay,
  startOfDay,
  toInputDate,
} from "@/lib/date";
import {
  INTERVAL_OPTIONS,
  customRangePresets,
  detailFromName,
  detailKey,
  presetLabel,
  type IntervalDetail,
} from "@/lib/intervals";
import { cn } from "@/lib/utils";

interface Props {
  value: IntervalDetail;
  onChange: (detail: IntervalDetail) => void;
  /** Always the compact select (narrow places). */
  compact?: boolean;
  className?: string;
}

/**
 * Interval presets (Heute, Diese Woche, Dieser Monat, Dieses Jahr, Gesamt)
 * plus "Eigener Zeitraum". Segmented control on wide screens, select on narrow.
 */
export function IntervalSelector({
  value,
  onChange,
  compact,
  className,
}: Props) {
  const { t } = useTranslation("components");
  const [customOpen, setCustomOpen] = useState(false);
  const key = detailKey(value);
  const customLabel =
    value.type === "custom"
      ? intervalToDisplay(value.start, value.end)
      : t("common:intervals.custom");

  const select = (
    <Select
      value={key}
      onValueChange={(v) => {
        if (v === "custom") setCustomOpen(true);
        else
          onChange(
            detailFromName(v as (typeof INTERVAL_OPTIONS)[number]["name"]),
          );
      }}
    >
      <SelectTrigger
        className="h-9 w-full min-w-44"
        aria-label={t("intervalSelector.label")}
      >
        <SelectValue />
      </SelectTrigger>
      <SelectContent position="popper">
        {INTERVAL_OPTIONS.map((o) => (
          <SelectItem key={o.name} value={o.name}>
            {presetLabel(o.name)}
          </SelectItem>
        ))}
        <SelectItem value="custom">{customLabel}</SelectItem>
      </SelectContent>
    </Select>
  );

  return (
    <div className={className}>
      {compact ? (
        select
      ) : (
        <>
          <div className="xl:hidden">{select}</div>
          <div
            role="radiogroup"
            aria-label={t("intervalSelector.label")}
            className="bg-muted hidden items-center gap-0.5 rounded-lg p-1 xl:inline-flex"
          >
            {INTERVAL_OPTIONS.map((o) => {
              const active = key === o.name;
              return (
                <button
                  key={o.name}
                  type="button"
                  role="radio"
                  aria-checked={active}
                  onClick={() => onChange(detailFromName(o.name))}
                  className={cn(
                    "h-8 rounded-md px-3 text-sm whitespace-nowrap transition-colors",
                    active
                      ? "bg-card text-foreground font-semibold shadow-[0_1px_0_0_var(--border)]"
                      : "text-muted-foreground hover:text-foreground",
                  )}
                >
                  {presetLabel(o.name)}
                </button>
              );
            })}
            <button
              type="button"
              role="radio"
              aria-checked={key === "custom"}
              onClick={() => setCustomOpen(true)}
              className={cn(
                "inline-flex h-8 items-center gap-1.5 rounded-md px-3 text-sm whitespace-nowrap transition-colors",
                key === "custom"
                  ? "bg-card text-foreground font-semibold shadow-[0_1px_0_0_var(--border)]"
                  : "text-muted-foreground hover:text-foreground",
              )}
            >
              <CalendarRange className="size-4" aria-hidden />
              {customLabel}
            </button>
          </div>
        </>
      )}
      {customOpen && (
        <CustomRangeDialog
          initial={value.type === "custom" ? value : undefined}
          onClose={() => setCustomOpen(false)}
          onApply={(start, end) => {
            onChange({ type: "custom", start, end });
            setCustomOpen(false);
          }}
        />
      )}
    </div>
  );
}

function CustomRangeDialog({
  initial,
  onClose,
  onApply,
}: {
  initial?: { start: Date; end: Date };
  onClose: () => void;
  onApply: (start: Date, end: Date) => void;
}) {
  const { t } = useTranslation("components");
  const presets = customRangePresets();
  const [start, setStart] = useState(initial ? toInputDate(initial.start) : "");
  const [end, setEnd] = useState(() =>
    toInputDate(initial ? initial.end : new Date()),
  );
  const [preset, setPreset] = useState<{
    start: Date;
    end: Date;
    label: string;
  } | null>(null);
  const startId = useId();
  const endId = useId();

  const s = fromInputDate(start);
  const e = fromInputDate(end);
  const invalid = !preset && (!s || !e || s.getTime() > e.getTime());

  const apply = () => {
    if (preset) onApply(preset.start, preset.end);
    else if (s && e && s.getTime() <= e.getTime())
      onApply(startOfDay(s), endOfDay(e));
  };

  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent className="sm:max-w-xl">
        <DialogHeader>
          <DialogTitle>{t("common:intervals.custom")}</DialogTitle>
          <DialogDescription>
            {t("intervalSelector.description")}
          </DialogDescription>
        </DialogHeader>
        <div className="grid gap-5 sm:grid-cols-[minmax(0,13rem)_1fr]">
          <ul
            className="-mx-1 grid max-h-72 content-start gap-0.5 overflow-y-auto"
            aria-label={t("intervalSelector.presets")}
          >
            {presets.map((p) => {
              const active = preset?.label === p.label;
              return (
                <li key={p.label}>
                  <button
                    type="button"
                    aria-pressed={active}
                    onClick={() => {
                      setPreset(p);
                      setStart(toInputDate(p.start));
                      setEnd(toInputDate(p.end));
                    }}
                    className={cn(
                      "flex w-full items-center justify-between rounded-md px-2.5 py-1.5 text-left text-sm",
                      active ? "bg-accent font-semibold" : "hover:bg-accent/60",
                    )}
                  >
                    {p.label}
                    {active && (
                      <Check className="size-4" strokeWidth={3} aria-hidden />
                    )}
                  </button>
                </li>
              );
            })}
          </ul>
          <div className="grid content-start gap-4 border-t pt-4 sm:border-t-0 sm:border-l sm:pt-0 sm:pl-5">
            <div className="grid gap-1.5">
              <Label htmlFor={startId}>{t("intervalSelector.from")}</Label>
              <Input
                id={startId}
                type="date"
                value={start}
                max={end || undefined}
                onChange={(ev) => {
                  setPreset(null);
                  setStart(ev.target.value);
                }}
              />
            </div>
            <div className="grid gap-1.5">
              <Label htmlFor={endId}>{t("intervalSelector.to")}</Label>
              <Input
                id={endId}
                type="date"
                value={end}
                min={start || undefined}
                onChange={(ev) => {
                  setPreset(null);
                  setEnd(ev.target.value);
                }}
              />
            </div>
            {!preset && s && e && s.getTime() > e.getTime() && (
              <p className="text-bad text-sm">
                {t("intervalSelector.startAfterEnd")}
              </p>
            )}
          </div>
        </div>
        <DialogFooter>
          <Button variant="ghost" onClick={onClose}>
            {t("common:actions.cancel")}
          </Button>
          <Button onClick={apply} disabled={invalid}>
            {t("intervalSelector.apply")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

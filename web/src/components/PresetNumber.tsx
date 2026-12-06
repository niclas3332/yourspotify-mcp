import { useId } from "react";
import { useTranslation } from "react-i18next";
import { Input } from "@/components/ui/input";
import { cn } from "@/lib/utils";

/** Preset buttons plus a number field (e.g. 90 / 180 / 365 Tage). */
export function PresetNumber({
  value,
  presets,
  onChange,
  label,
  unit,
  min,
  max,
  disabled,
}: {
  value: number;
  presets: number[];
  onChange: (n: number) => void;
  label: string;
  unit: string;
  min: number;
  max: number;
  disabled?: boolean;
}) {
  const { t } = useTranslation("components");
  const id = useId();
  return (
    <div
      className={cn(
        "flex flex-wrap items-center gap-1.5",
        disabled && "opacity-50",
      )}
    >
      <div
        role="radiogroup"
        aria-label={label}
        className="flex flex-wrap gap-1"
      >
        {presets.map((p) => {
          const active = value === p;
          return (
            <button
              key={p}
              type="button"
              role="radio"
              aria-checked={active}
              disabled={disabled}
              onClick={() => onChange(p)}
              className={cn(
                "tabular h-8 min-w-10 rounded-md border px-2.5 text-sm transition-colors",
                active
                  ? "border-primary bg-primary text-primary-foreground font-semibold"
                  : "hover:bg-accent",
              )}
            >
              {p}
            </button>
          );
        })}
      </div>
      <label htmlFor={id} className="sr-only">
        {t("presetNumber.customValue", { label })}
      </label>
      {/* <Input> wraps itself in a full-width div: size it from outside. */}
      <div className="w-20 shrink-0">
        <Input
          id={id}
          type="number"
          inputMode="numeric"
          min={min}
          max={max}
          value={value}
          disabled={disabled}
          onChange={(e) => {
            const n = Math.floor(Number(e.target.value));
            if (Number.isFinite(n)) onChange(Math.max(min, Math.min(max, n)));
          }}
          className="tabular h-8"
        />
      </div>
      <span className="text-muted-foreground text-sm">{unit}</span>
    </div>
  );
}

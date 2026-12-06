import {
  useRef,
  useState,
  type CSSProperties,
  type KeyboardEvent,
} from "react";
import { useTranslation } from "react-i18next";
import { TooltipBox } from "@/components/charts/chart-kit";
import {
  addDay,
  dayToLocalDate,
  minutesLabel,
  monthShort,
  weekdaysShort,
  type HeatCell,
  type Level,
  type YearGrid,
} from "@/lib/calendar";
import i18n from "@/i18n";
import { DateFormatter } from "@/lib/date";
import { formatNumber } from "@/lib/format";
import { cn } from "@/lib/utils";

/** Sequential scale: one hue (--series-1) mixed into the card surface, light → dark. */
function levelColor(level: Level): string {
  if (level === 0) return "var(--muted)";
  const pct = [0, 28, 52, 76, 100][level];
  return `color-mix(in oklab, var(--series-1) ${pct}%, var(--card))`;
}

function cellLabel(c: HeatCell): string {
  const date = DateFormatter.longDate(dayToLocalDate(c.date));
  if (c.count === 0) return i18n.t("calendar:heatmap.cellEmpty", { date });
  return i18n.t("calendar:heatmap.cell", {
    date,
    count: c.count,
    n: formatNumber(c.count),
    minutes: minutesLabel(c.durationMs),
  });
}

interface Props {
  grid: YearGrid;
  selected: string | null;
  onSelect: (date: string) => void;
  /** "YYYY-MM-DD" in the user's time zone; later days are drawn as future. */
  today: string;
}

/**
 * GitHub-style year heatmap: weeks as columns (Monday first), days as rows.
 * ARIA grid with one tab stop; arrow keys move by day (↑↓) and week (←→),
 * Enter/Space opens the day.
 */
export function Heatmap({ grid, selected, onSelect, today }: Props) {
  const { t } = useTranslation("calendar");
  const cells = grid.weeks.flat().filter((c): c is HeatCell => c !== null);
  const byDate = new Map(cells.map((c) => [c.date, c]));
  const first = cells[0]?.date;
  const fallbackFocus =
    selected && byDate.has(selected)
      ? selected
      : byDate.has(today)
        ? today
        : first;
  const [focus, setFocus] = useState<string | undefined>(undefined);
  const focusDate = focus && byDate.has(focus) ? focus : fallbackFocus;
  const [hover, setHover] = useState<{
    cell: HeatCell;
    x: number;
    y: number;
  } | null>(null);
  const wrapRef = useRef<HTMLDivElement>(null);
  const columns = grid.weeks.length;
  const cols: CSSProperties = {
    gridTemplateColumns: `1.75rem repeat(${columns}, minmax(0, 1fr))`,
  };

  const show = (cell: HeatCell, el: HTMLElement) => {
    const wrap = wrapRef.current;
    if (!wrap) return;
    const a = wrap.getBoundingClientRect();
    const b = el.getBoundingClientRect();
    setHover({ cell, x: b.left - a.left + b.width / 2, y: b.top - a.top });
  };

  const move = (from: string, delta: number) => {
    const next = addDay(from, delta);
    if (!byDate.has(next)) return;
    setFocus(next);
    const el = wrapRef.current?.querySelector<HTMLElement>(
      `[data-date="${next}"]`,
    );
    el?.focus();
  };

  const onKeyDown = (e: KeyboardEvent<HTMLDivElement>, cell: HeatCell) => {
    const deltas: Record<string, number> = {
      ArrowUp: -1,
      ArrowDown: 1,
      ArrowLeft: -7,
      ArrowRight: 7,
    };
    const d = deltas[e.key];
    if (d !== undefined) {
      e.preventDefault();
      move(cell.date, d);
    } else if (e.key === "Enter" || e.key === " ") {
      e.preventDefault();
      onSelect(cell.date);
    } else if (e.key === "Escape") {
      setHover(null);
    }
  };

  return (
    // The tooltip sits outside the scroll box, so overflow-x-auto does not clip it.
    <div ref={wrapRef} className="relative">
      <div className="-mx-1 overflow-x-auto px-1 pb-1">
        <div className="grid min-w-[44rem] gap-y-1.5">
          <div
            className="text-muted-foreground grid text-xs"
            style={cols}
            aria-hidden
          >
            {grid.months.map((m) => (
              <span
                key={m.month}
                style={{ gridColumn: `${m.week + 2} / span 4`, gridRow: 1 }}
              >
                {monthShort(m.month)}
              </span>
            ))}
          </div>
          <div
            role="grid"
            aria-label={t("heatmap.label")}
            className="grid grid-rows-7 gap-[3px]"
            style={cols}
            onMouseLeave={() => setHover(null)}
          >
            {weekdaysShort().map((w, row) => (
              <div key={w} role="row" className="contents">
                <span
                  aria-hidden
                  className="text-muted-foreground flex items-center text-xs leading-none"
                  style={{ gridColumn: 1, gridRow: row + 1 }}
                >
                  {row % 2 === 0 ? w : ""}
                </span>
                {grid.weeks.map((week, col) => {
                  const c = week[row];
                  if (!c)
                    return (
                      <span
                        key={col}
                        role="presentation"
                        style={{ gridColumn: col + 2, gridRow: row + 1 }}
                      />
                    );
                  const future = c.date > today;
                  const isSelected = c.date === selected;
                  return (
                    <div
                      key={c.date}
                      role="gridcell"
                      data-date={c.date}
                      tabIndex={c.date === focusDate ? 0 : -1}
                      aria-selected={isSelected}
                      aria-label={
                        future
                          ? t("heatmap.future", { label: cellLabel(c) })
                          : cellLabel(c)
                      }
                      onClick={() => {
                        setFocus(c.date);
                        onSelect(c.date);
                      }}
                      onKeyDown={(e) => onKeyDown(e, c)}
                      onMouseEnter={(e) => show(c, e.currentTarget)}
                      onFocus={(e) => show(c, e.currentTarget)}
                      onBlur={() => setHover(null)}
                      className={cn(
                        "aspect-square min-h-2.5 cursor-pointer rounded-[3px] outline-none focus-visible:ring-2 focus-visible:ring-ring",
                        future && "opacity-40",
                        isSelected &&
                          "ring-foreground ring-2 ring-offset-1 ring-offset-card",
                      )}
                      style={{
                        gridColumn: col + 2,
                        gridRow: row + 1,
                        background: levelColor(c.level),
                      }}
                    />
                  );
                })}
              </div>
            ))}
          </div>
        </div>
      </div>
      {hover && (
        <div
          className="pointer-events-none absolute z-20"
          style={{
            left: hover.x,
            top: hover.y - 6,
            transform: "translate(-50%, -100%)",
          }}
          role="presentation"
        >
          <TooltipBox
            title={DateFormatter.longDate(dayToLocalDate(hover.cell.date))}
            rows={[
              {
                label: t("heatmap.plays", { count: hover.cell.count }),
                value: formatNumber(hover.cell.count),
              },
              {
                label: t("heatmap.listened"),
                value: minutesLabel(hover.cell.durationMs),
              },
            ]}
          />
        </div>
      )}
    </div>
  );
}

/** "Weniger ▢▢▢▢▢ Mehr" */
export function HeatmapLegend() {
  const { t } = useTranslation("calendar");
  return (
    <div
      className="text-muted-foreground flex items-center gap-1.5 text-xs"
      aria-label={t("legend.label")}
    >
      <span>{t("legend.less")}</span>
      {([0, 1, 2, 3, 4] as Level[]).map((l) => (
        <span
          key={l}
          className="size-3 rounded-[3px]"
          style={{ background: levelColor(l) }}
          aria-hidden
        />
      ))}
      <span>{t("legend.more")}</span>
    </div>
  );
}

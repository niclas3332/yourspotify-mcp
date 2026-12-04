import type { ReactNode } from "react";
import {
  Bar,
  BarChart,
  CartesianGrid,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
  type TooltipContentProps,
} from "recharts";
import { DateFormatter } from "@/lib/date";
import { axisProps, useChartColors } from "./chart-kit";

export interface HourDatum {
  hour: number;
  /** Share in percent (0–100). */
  value: number;
}

interface Props<T extends HourDatum> {
  data: T[];
  renderTooltip: (d: T, color: string) => ReactNode;
  slot?: number;
}

/** 24 columns (hour of day), value in percent. */
export function HourBarChart<T extends HourDatum>({
  data,
  renderTooltip,
  slot = 1,
}: Props<T>) {
  const colors = useChartColors();
  const color = colors.series[slot - 1] ?? colors.series[0]!;
  const ax = axisProps(colors);

  const content = ({ active, payload }: TooltipContentProps) => {
    const d = payload?.[0]?.payload as T | undefined;
    if (!active || !d) return null;
    return renderTooltip(d, color);
  };

  return (
    <ResponsiveContainer width="100%" height="100%">
      <BarChart
        data={data}
        margin={{ top: 8, right: 8, bottom: 0, left: 0 }}
        barCategoryGap={2}
        accessibilityLayer
      >
        <CartesianGrid vertical={false} stroke={colors.grid} />
        <XAxis
          dataKey="hour"
          {...ax}
          interval="preserveStartEnd"
          minTickGap={12}
          tickFormatter={(h: number) =>
            DateFormatter.hourOfDay(h).replace(/:00$/, "")
          }
        />
        <YAxis
          {...ax}
          axisLine={false}
          width={44}
          tickFormatter={(v: number) => `${v} %`}
          allowDecimals={false}
        />
        <Tooltip
          content={content}
          cursor={{ fill: colors.grid, opacity: 0.6 }}
          isAnimationActive={false}
        />
        <Bar
          dataKey="value"
          fill={color}
          radius={[4, 4, 0, 0]}
          maxBarSize={24}
          isAnimationActive={false}
        />
      </BarChart>
    </ResponsiveContainer>
  );
}

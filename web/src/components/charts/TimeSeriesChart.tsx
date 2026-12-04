import {
  Area,
  AreaChart,
  CartesianGrid,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
  type TooltipContentProps,
} from "recharts";
import {
  formatBucketLong,
  formatBucketShort,
  type SeriesPoint,
} from "@/lib/stats";
import { formatCompact } from "@/lib/format";
import { TooltipBox, axisProps, useChartColors } from "./chart-kit";

interface Props {
  data: (SeriesPoint & { y: number })[];
  /** Y axis tick text. */
  yFormat?: (v: number) => string;
  /** Tooltip value text. */
  valueFormat: (v: number) => string;
  /** Tooltip row label, e.g. "Songs". */
  valueLabel: string;
  /** Y domain (default from 0). */
  domain?: [number | "auto" | "dataMin", number | "auto" | "dataMax"];
  /** Series color slot (1-based, default 1). */
  slot?: number;
}

/** One series over time: 2px line, 10 % area wash, crosshair tooltip. */
export function TimeSeriesChart({
  data,
  yFormat = formatCompact,
  valueFormat,
  valueLabel,
  domain = [0, "auto"],
  slot = 1,
}: Props) {
  const colors = useChartColors();
  const color = colors.series[slot - 1] ?? colors.series[0]!;
  const gradientId = `ts-${slot}`;
  const ax = axisProps(colors);

  const renderTooltip = ({ active, payload }: TooltipContentProps) => {
    const p = payload?.[0]?.payload as
      (SeriesPoint & { y: number }) | undefined;
    if (!active || !p) return null;
    return (
      <TooltipBox
        title={formatBucketLong(p.date, p.precision)}
        rows={[{ color, value: valueFormat(p.y), label: valueLabel }]}
      />
    );
  };

  return (
    <ResponsiveContainer width="100%" height="100%">
      <AreaChart
        data={data}
        margin={{ top: 8, right: 12, bottom: 0, left: 0 }}
        accessibilityLayer
      >
        <defs>
          <linearGradient id={gradientId} x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor={color} stopOpacity={0.16} />
            <stop offset="100%" stopColor={color} stopOpacity={0.02} />
          </linearGradient>
        </defs>
        <CartesianGrid vertical={false} stroke={colors.grid} />
        <XAxis
          dataKey="x"
          {...ax}
          minTickGap={24}
          tickFormatter={(x: number) => {
            const p = data.find((d) => d.x === x);
            return p ? formatBucketShort(p.date, p.precision) : "";
          }}
        />
        <YAxis
          {...ax}
          axisLine={false}
          width={52}
          tickFormatter={yFormat}
          domain={domain}
          allowDecimals={false}
        />
        <Tooltip
          content={renderTooltip}
          cursor={{ stroke: colors.axis, strokeWidth: 1 }}
          isAnimationActive={false}
        />
        <Area
          type="monotone"
          dataKey="y"
          stroke={color}
          strokeWidth={2}
          strokeLinejoin="round"
          strokeLinecap="round"
          fill={`url(#${gradientId})`}
          dot={false}
          activeDot={{
            r: 4.5,
            fill: color,
            stroke: colors.surface,
            strokeWidth: 2,
          }}
          isAnimationActive={false}
        />
      </AreaChart>
    </ResponsiveContainer>
  );
}

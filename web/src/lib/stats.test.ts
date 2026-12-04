import { describe, expect, it } from "vitest";
import {
  buildXYData,
  fillBuckets,
  formatFractionalYear,
  getPercentMore,
  hourShares,
  percentOf,
} from "./stats";
import { setDateLocale } from "./date";

describe("getPercentMore (your_spotify rounding)", () => {
  it.each([
    [10, 10, 0],
    [0, 5, 100],
    [5, 0, -100],
    [100, 150, 50],
    [3, 10, 233],
    [100, 75, -25],
    [3, 2, -33],
    [0, 0, 0],
  ])("old %s, now %s → %s", (old, now, expected) => {
    expect(getPercentMore(old, now)).toBe(expected);
  });
});

describe("fillBuckets / buildXYData", () => {
  it("fills missing days with 0 up to the end", () => {
    const start = new Date(2026, 11, 1, 0, 0);
    const end = new Date(2026, 11, 5, 13, 0);
    const data = buildXYData(
      [
        { _id: { year: 2026, month: 12, day: 2 }, value: 4 },
        { _id: { year: 2026, month: 12, day: 4 }, value: 7 },
      ],
      start,
      end,
    );
    expect(data.map((d) => d.y)).toEqual([0, 4, 0, 7, 0]);
    expect(data.map((d) => d.x)).toEqual([0, 1, 2, 3, 4]);
    expect(data[1]!.date).toEqual(new Date(2026, 11, 2));
    expect(data[0]!.precision).toBe("day");
  });

  it("fills hours of today", () => {
    const start = new Date(2026, 11, 3, 0, 0);
    const end = new Date(2026, 11, 3, 3, 40);
    const data = buildXYData(
      [{ _id: { year: 2026, month: 12, day: 3, hour: 2 }, value: 9 }],
      start,
      end,
    );
    expect(data.map((d) => d.y)).toEqual([0, 0, 9, 0]);
    expect(data[0]!.precision).toBe("hour");
  });

  it("months of a year", () => {
    const data = buildXYData(
      [{ _id: { year: 2026, month: 3 }, value: 1 }],
      new Date(2026, 0, 1),
      new Date(2026, 4, 10),
    );
    expect(data.map((d) => d.y)).toEqual([0, 0, 1, 0, 0]);
  });

  it("doNotFill keeps only existing buckets but with their real index", () => {
    const data = buildXYData(
      [
        { _id: { year: 2026, month: 12, day: 2 }, value: 4 },
        { _id: { year: 2026, month: 12, day: 4 }, value: 7 },
      ],
      new Date(2026, 11, 1),
      new Date(2026, 11, 5),
      true,
    );
    expect(data.map((d) => [d.x, d.y])).toEqual([
      [1, 4],
      [3, 7],
    ]);
  });

  it('drops rows outside the interval and timeSplit "all" rows (_id null)', () => {
    expect(
      buildXYData(
        [{ _id: null, value: 5 }],
        new Date(2026, 0, 1),
        new Date(2026, 0, 2),
      ),
    ).toEqual([]);
    const data = buildXYData(
      [
        { _id: { year: 2025, month: 12, day: 31 }, value: 1 },
        { _id: { year: 2026, month: 1, day: 2 }, value: 2 },
        { _id: { year: 2026, month: 1, day: 9 }, value: 3 },
      ],
      new Date(2026, 0, 1),
      new Date(2026, 0, 3, 12),
    );
    expect(data.map((d) => d.y)).toEqual([0, 2, 0]);
  });

  it("spreads several values with defaults", () => {
    const rows = fillBuckets(
      [{ _id: { year: 2026, month: 1, day: 2 }, values: { a: 1, b: 2 } }],
      new Date(2026, 0, 1),
      new Date(2026, 0, 2, 5),
      { a: 0, b: 0 },
    );
    expect(rows.map((r) => [r.a, r.b])).toEqual([
      [0, 0],
      [1, 2],
    ]);
  });
});

describe("hourShares", () => {
  it("24 hours, floored percent with one decimal", () => {
    const rows = hourShares([
      { _id: 8, count: 1 },
      { _id: 20, count: 2 },
    ]);
    expect(rows).toHaveLength(24);
    expect(rows[8]).toEqual({ hour: 8, count: 1, value: 33.3 });
    expect(rows[20]!.value).toBe(66.6);
    expect(rows[0]!.value).toBe(0);
  });
  it("no data → all zero", () => {
    expect(hourShares([]).every((r) => r.value === 0)).toBe(true);
  });
});

describe("percentOf / formatFractionalYear", () => {
  it("floors to two decimals, 0 for empty totals", () => {
    expect(percentOf(1, 3)).toBe(33.33);
    expect(percentOf(5, 0)).toBe(0);
  });
  it("fractional year → month and year", () => {
    setDateLocale("de-DE");
    expect(formatFractionalYear(2004.5)).toBe("Juli 2004");
    setDateLocale("default");
  });
});

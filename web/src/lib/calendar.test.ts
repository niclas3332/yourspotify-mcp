import { afterEach, describe, expect, it } from "vitest";
import {
  addDay,
  buildYearGrid,
  currentStreakHint,
  dayCountLabel,
  daysSoFar,
  formatDayRange,
  levelOf,
  levelThresholds,
  streakDisplay,
  todayIn,
  zonedDayRange,
} from "./calendar";
import { setDateLocale } from "./date";

describe("heatmap layout", () => {
  it("2026 starts on a Thursday: first column has 3 empty cells (Mo–Mi)", () => {
    const grid = buildYearGrid(2026, []);
    const first = grid.weeks[0]!;
    expect(first.slice(0, 3)).toEqual([null, null, null]);
    expect(first[3]).toMatchObject({
      date: "2026-01-01",
      weekday: 3,
      week: 0,
      level: 0,
    });
    // Dec 31, 2026 is a Thursday → last column ends with Fr–So empty
    const last = grid.weeks.at(-1)!;
    expect(last[3]?.date).toBe("2026-12-31");
    expect(last.slice(4)).toEqual([null, null, null]);
    expect(grid.weeks).toHaveLength(53);
    const cells = grid.weeks.flat().filter(Boolean);
    expect(cells).toHaveLength(365);
  });

  it("every column has 7 rows, Monday first", () => {
    const grid = buildYearGrid(2024, []); // leap year, starts on Monday
    expect(grid.weeks.every((w) => w.length === 7)).toBe(true);
    expect(grid.weeks[0]![0]?.date).toBe("2024-01-01");
    expect(grid.weeks.flat().filter(Boolean)).toHaveLength(366);
  });

  it("month labels point at the column of the 1st", () => {
    const grid = buildYearGrid(2026, []);
    expect(grid.months[0]).toEqual({ week: 0, month: 0 });
    // Feb 1, 2026 = Sunday of the 5th column (index 4)
    expect(grid.months[1]).toEqual({ week: 4, month: 1 });
    const febFirst = grid.weeks[4]![6];
    expect(febFirst?.date).toBe("2026-02-01");
  });

  it("puts the day data into the cells", () => {
    const grid = buildYearGrid(2026, [
      { date: "2026-03-02", count: 4, durationMs: 600000 },
      { date: "2026-03-03", count: 40, durationMs: 6000000 },
    ]);
    const cells = grid.weeks.flat().filter((c) => c && c.count > 0);
    expect(cells.map((c) => [c!.date, c!.weekday, c!.level])).toEqual([
      ["2026-03-02", 0, 1],
      ["2026-03-03", 1, 4],
    ]);
  });
});

describe("levels", () => {
  it("quartile thresholds of non-zero counts", () => {
    expect(levelThresholds([0, 1, 2, 3, 4, 5, 6, 7, 8, 9])).toEqual([3, 5, 7]);
    expect(levelThresholds([])).toEqual([0, 0, 0]);
  });

  it("maps counts to levels; the maximum is always 4", () => {
    const t = levelThresholds([1, 2, 3, 4, 5, 6, 7, 8, 9]);
    expect([0, 1, 3, 5, 7, 8, 9].map((c) => levelOf(c, t, 9))).toEqual([
      0, 1, 1, 2, 3, 4, 4,
    ]);
    // all days equal: all at full colour
    expect(levelOf(5, levelThresholds([5, 5, 5]), 5)).toBe(4);
  });
});

describe("day ranges in the user time zone", () => {
  it("Berlin winter day: 23:00 UTC to 22:59:59.999 UTC", () => {
    const r = zonedDayRange("2026-01-15", "Europe/Berlin");
    expect(r.start.toISOString()).toBe("2026-01-14T23:00:00.000Z");
    expect(r.end.toISOString()).toBe("2026-01-15T22:59:59.999Z");
  });

  it("DST start (23 hours)", () => {
    const r = zonedDayRange("2026-03-29", "Europe/Berlin");
    expect(r.start.toISOString()).toBe("2026-03-28T23:00:00.000Z");
    expect(r.end.toISOString()).toBe("2026-03-29T21:59:59.999Z");
  });

  it("other zones and UTC", () => {
    expect(
      zonedDayRange("2026-07-01", "America/New_York").start.toISOString(),
    ).toBe("2026-07-01T04:00:00.000Z");
    expect(zonedDayRange("2026-07-01", "UTC").end.toISOString()).toBe(
      "2026-07-01T23:59:59.999Z",
    );
  });

  it("today in a time zone", () => {
    const now = new Date("2026-12-04T23:30:00Z");
    expect(todayIn("Europe/Berlin", now)).toBe("2026-12-05");
    expect(todayIn("America/New_York", now)).toBe("2026-12-04");
  });

  it("day arithmetic across month ends", () => {
    expect(addDay("2026-02-28", 1)).toBe("2026-03-01");
    expect(addDay("2026-01-01", -1)).toBe("2025-12-31");
  });

  it("days so far in the year", () => {
    expect(daysSoFar(2025, "2026-12-04")).toBe(365);
    expect(daysSoFar(2026, "2026-01-01")).toBe(1);
    expect(daysSoFar(2026, "2026-12-04")).toBe(338);
    expect(daysSoFar(2027, "2026-12-04")).toBe(0);
  });
});

describe("streak display", () => {
  afterEach(() => setDateLocale("default"));

  it("labels days and ranges", () => {
    setDateLocale("de-DE");
    expect(dayCountLabel(1)).toBe("1 Tag");
    expect(dayCountLabel(1234)).toBe("1.234 Tage");
    expect(formatDayRange("2026-03-03", "2026-03-14")).toBe(
      "03.03. – 14.03.2026",
    );
    expect(formatDayRange("2025-12-28", "2026-01-04")).toBe(
      "28.12.2025 – 04.01.2026",
    );
    expect(formatDayRange("2026-03-03", "2026-03-03")).toBe("03.03.2026");
    expect(
      streakDisplay({ start: "2026-03-03", end: "2026-03-14", days: 12 }),
    ).toEqual({
      value: "12 Tage",
      detail: "03.03. – 14.03.2026",
    });
    expect(streakDisplay(null)).toEqual({ value: "–", detail: "Keine Serie" });
  });

  it("hint for the current streak", () => {
    setDateLocale("de-DE");
    expect(
      currentStreakHint(
        { start: "2026-12-01", end: "2026-12-04", days: 4 },
        "2026-12-04",
      ),
    ).toBe("Seit 01.12.2026, heute schon dabei.");
    expect(
      currentStreakHint(
        { start: "2026-12-01", end: "2026-12-03", days: 3 },
        "2026-12-04",
      ),
    ).toContain("Heute noch nichts");
    expect(currentStreakHint(null, "2026-12-04")).toContain("neue Serie");
  });
});

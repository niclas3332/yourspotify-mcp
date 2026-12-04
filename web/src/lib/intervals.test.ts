import { describe, expect, it } from "vitest";
import { getAppropriateTimesplitFromRange } from "./date";
import {
  allTimeStart,
  customRangePresets,
  detailToQuery,
  getLastPeriod,
  queryToDetail,
  resolveInterval,
  stripIntervalParams,
} from "./intervals";

const DAY = 24 * 60 * 60 * 1000;

describe("getAppropriateTimesplitFromRange (same thresholds as your_spotify)", () => {
  const start = new Date(2026, 0, 1);
  const after = (days: number) => new Date(start.getTime() + days * DAY);
  it.each([
    [1, "hour"],
    [2, "hour"],
    [2.01, "day"],
    [60, "day"],
    [61, "month"],
    [800, "month"],
    [801, "year"],
  ])("%s days → %s", (days, split) => {
    expect(getAppropriateTimesplitFromRange(start, after(days))).toBe(split);
  });
});

describe("resolveInterval", () => {
  // Thursday, 2026-12-03 15:30 local time
  const now = new Date(2026, 11, 3, 15, 30);

  it("today: start of day, hour split", () => {
    const i = resolveInterval({ type: "preset", name: "today" }, null, now);
    expect(i.start).toEqual(new Date(2026, 11, 3));
    expect(i.end).toBe(now);
    expect(i.timesplit).toBe("hour");
  });

  it("this week starts on Monday, day split", () => {
    const i = resolveInterval({ type: "preset", name: "week" }, null, now);
    expect(i.start).toEqual(new Date(2026, 10, 30));
    expect(i.start.getDay()).toBe(1);
    expect(i.timesplit).toBe("day");
  });

  it("this week on a Sunday goes back to Monday", () => {
    const sunday = new Date(2026, 11, 6, 10);
    expect(
      resolveInterval({ type: "preset", name: "week" }, null, sunday).start,
    ).toEqual(new Date(2026, 10, 30));
  });

  it("this month: day split; this year: month split", () => {
    expect(
      resolveInterval({ type: "preset", name: "month" }, null, now),
    ).toMatchObject({
      start: new Date(2026, 11, 1),
      timesplit: "day",
    });
    expect(
      resolveInterval({ type: "preset", name: "year" }, null, now),
    ).toMatchObject({
      start: new Date(2026, 0, 1),
      timesplit: "month",
    });
  });

  it("all: from firstListenedAt minus one day, split from the range", () => {
    const first = new Date(2020, 5, 10, 12).toISOString();
    const i = resolveInterval({ type: "userbased", name: "all" }, first, now);
    expect(i.start).toEqual(new Date(2020, 5, 9, 12));
    expect(i.timesplit).toBe("year");
  });

  it("all without firstListenedAt falls back to the start of the year", () => {
    expect(allTimeStart(null, now)).toEqual(new Date(2026, 0, 1));
  });

  it("custom: split from range", () => {
    const start = new Date(2026, 10, 1);
    const end = new Date(2026, 10, 20);
    expect(resolveInterval({ type: "custom", start, end }, null, now)).toEqual({
      start,
      end,
      timesplit: "day",
    });
  });
});

describe("URL params", () => {
  it("presets use the original English names", () => {
    expect(detailToQuery({ type: "preset", name: "week" }, "g")).toEqual({
      gname: "This week",
    });
    expect(detailToQuery({ type: "userbased", name: "all" }, "g")).toEqual({
      gname: "All",
    });
  });

  it("round-trips presets and custom ranges", () => {
    const custom = {
      type: "custom" as const,
      start: new Date(2026, 1, 1),
      end: new Date(2026, 2, 1),
    };
    for (const d of [
      { type: "preset" as const, name: "year" as const },
      { type: "userbased" as const, name: "all" as const },
      custom,
    ]) {
      expect(
        queryToDetail(new URLSearchParams(detailToQuery(d, "g")), "g"),
      ).toEqual(d);
    }
  });

  it("reads links of the original client (encoded names, Date.toString())", () => {
    expect(
      queryToDetail(new URLSearchParams("gname=This%2520month"), "g"),
    ).toEqual({ type: "preset", name: "month" });
    const start = new Date(2026, 0, 1);
    const end = new Date(2026, 0, 31);
    const p = new URLSearchParams({
      gtype: "custom",
      gstart: start.toString(),
      gend: end.toString(),
    });
    const d = queryToDetail(p, "g");
    expect(d?.type).toBe("custom");
    if (d?.type === "custom")
      expect(d.start.getTime()).toBe(Math.floor(start.getTime() / 1000) * 1000);
  });

  it("unknown names and broken ranges → null", () => {
    expect(
      queryToDetail(new URLSearchParams("gname=Yesterday"), "g"),
    ).toBeNull();
    expect(
      queryToDetail(new URLSearchParams("gtype=custom&gstart=x&gend=y"), "g"),
    ).toBeNull();
    expect(queryToDetail(new URLSearchParams(""), "g")).toBeNull();
  });

  it('uses the prefix (affinity uses "c")', () => {
    expect(
      queryToDetail(new URLSearchParams("cname=Today&gname=All"), "c"),
    ).toEqual({ type: "preset", name: "today" });
  });

  it("strips only the interval params", () => {
    const p = stripIntervalParams(
      new URLSearchParams("gname=All&ids=1,2&gtype=custom"),
      "g",
    );
    expect(p.toString()).toBe("ids=1%2C2");
  });
});

describe("getLastPeriod", () => {
  it("returns the same-length period right before", () => {
    const start = new Date(2026, 11, 3);
    const end = new Date(2026, 11, 3, 14);
    const last = getLastPeriod(start, end);
    expect(last.end).toEqual(start);
    expect(last.start).toEqual(new Date(2026, 11, 2, 10));
  });
});

describe("customRangePresets", () => {
  it("previous week is Monday to Sunday", () => {
    const now = new Date(2026, 11, 3, 12);
    const lastWeek = customRangePresets(now).find(
      (p) => p.label === "Letzte Woche",
    )!;
    expect(lastWeek.start).toEqual(new Date(2026, 10, 23));
    expect(lastWeek.end).toEqual(
      new Date(new Date(2026, 10, 30).getTime() - 1),
    );
  });
});

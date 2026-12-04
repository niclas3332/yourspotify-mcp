import { describe, expect, it } from "vitest";
import {
  coversIntervalPartially,
  formatListened,
  formatRate,
  measuredState,
  overallRate,
  rateLevel,
  trackedSinceLabel,
} from "./skips";
import { setDateLocale } from "./date";

const nbsp = (s: string) => s.replace(/ /g, " ");

describe("skips formatting", () => {
  it("formats rates (0–1) as German percent", () => {
    expect(nbsp(formatRate(0.4321))).toBe("43 %");
    expect(nbsp(formatRate(0.054))).toBe("5,4 %");
    expect(nbsp(formatRate(0))).toBe("0 %");
    expect(nbsp(formatRate(Number.NaN))).toBe("0 %");
    expect(nbsp(formatRate(1.2))).toBe("100 %");
  });

  it("formats the average listened time", () => {
    expect(nbsp(formatListened(72000, 210000, 0.342))).toBe(
      "Ø 1:12 von 3:30 (34 %)",
    );
  });

  it("measured state", () => {
    expect(
      measuredState(
        { trackedSince: null, totals: { events: 0, skips: 0 } },
        true,
      ),
    ).toBe("waiting");
    expect(
      measuredState(
        { trackedSince: null, totals: { events: 0, skips: 0 } },
        false,
      ),
    ).toBe("disabled");
    expect(
      measuredState(
        {
          trackedSince: "2026-12-01T10:00:00Z",
          totals: { events: 0, skips: 0 },
        },
        true,
      ),
    ).toBe("empty");
    expect(
      measuredState(
        {
          trackedSince: "2026-12-01T10:00:00Z",
          totals: { events: 4, skips: 1 },
        },
        true,
      ),
    ).toBe("data");
    expect(
      measuredState(
        {
          trackedSince: "2026-12-01T10:00:00Z",
          totals: { events: 4, skips: 1 },
        },
        false,
      ),
    ).toBe("data");
  });

  it("tracked since label", () => {
    setDateLocale("de-DE");
    expect(trackedSinceLabel("2026-12-03T10:00:00")).toBe(
      "seit Donnerstag, 3. Dezember 2026",
    );
    expect(trackedSinceLabel(null)).toBeNull();
    expect(trackedSinceLabel("kaputt")).toBeNull();
    setDateLocale("default");
  });

  it("partial coverage when the tracker started inside the interval", () => {
    expect(
      coversIntervalPartially(
        "2026-12-02T00:00:00Z",
        new Date("2026-12-01T00:00:00Z"),
      ),
    ).toBe(true);
    expect(
      coversIntervalPartially(
        "2026-11-02T00:00:00Z",
        new Date("2026-12-01T00:00:00Z"),
      ),
    ).toBe(false);
    expect(coversIntervalPartially(null, new Date())).toBe(false);
  });

  it("overall rate and level", () => {
    expect(overallRate({ events: 0, skips: 0 })).toBe(0);
    expect(overallRate({ events: 8, skips: 2 })).toBe(0.25);
    expect(rateLevel(0.1)).toBe("low");
    expect(rateLevel(0.25)).toBe("mid");
    expect(rateLevel(0.5)).toBe("high");
  });
});

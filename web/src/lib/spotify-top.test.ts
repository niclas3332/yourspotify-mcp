import { describe, expect, it } from "vitest";
import {
  changeSummary,
  parseKind,
  parseRange,
  parseSnapshot,
  rankChange,
  rankChangeLabel,
  rankChangeText,
} from "./spotify-top";

describe("rank change", () => {
  it("up, down, same and new against the previous snapshot", () => {
    expect(rankChange({ rank: 2, previousRank: 5 }, true)).toEqual({
      type: "up",
      by: 3,
    });
    expect(rankChange({ rank: 7, previousRank: 5 }, true)).toEqual({
      type: "down",
      by: 2,
    });
    expect(rankChange({ rank: 4, previousRank: 4 }, true)).toEqual({
      type: "same",
    });
    expect(rankChange({ rank: 1, previousRank: null }, true)).toEqual({
      type: "new",
    });
  });

  it("compares nothing in the first snapshot", () => {
    expect(rankChange({ rank: 1, previousRank: null }, false)).toEqual({
      type: "none",
    });
    expect(rankChangeText({ type: "none" })).toBe("");
  });

  it("texts and labels", () => {
    expect(rankChangeText({ type: "up", by: 3 })).toBe("▲3");
    expect(rankChangeText({ type: "down", by: 1 })).toBe("▼1");
    expect(rankChangeText({ type: "new" })).toBe("neu");
    expect(rankChangeText({ type: "same" })).toBe("=");
    expect(rankChangeLabel({ type: "up", by: 1 })).toBe("1 Platz gestiegen");
    expect(rankChangeLabel({ type: "down", by: 4 })).toBe("4 Plätze gefallen");
  });

  it("summary counts", () => {
    const entries = [
      { rank: 1, previousRank: 2 },
      { rank: 2, previousRank: 1 },
      { rank: 3, previousRank: null },
      { rank: 4, previousRank: 4 },
    ];
    expect(changeSummary(entries, true)).toEqual({
      up: 1,
      down: 1,
      new: 1,
      same: 1,
    });
    expect(changeSummary(entries, false)).toEqual({
      up: 0,
      down: 0,
      new: 0,
      same: 0,
    });
  });
});

describe("URL params", () => {
  it("falls back to defaults", () => {
    expect(parseKind("artists")).toBe("artists");
    expect(parseKind("x")).toBe("tracks");
    expect(parseRange("long_term")).toBe("long_term");
    expect(parseRange(null)).toBe("short_term");
    expect(parseSnapshot("12")).toBe(12);
    expect(parseSnapshot("abc")).toBeUndefined();
    expect(parseSnapshot(null)).toBeUndefined();
  });
});

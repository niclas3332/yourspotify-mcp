import { describe, expect, it } from "vitest";
import type { BackupVersion, SourcesResponse } from "@/api/types";
import i18n from "@/i18n";
import {
  metaChanges,
  onlyDetailsChanged,
  otherItemType,
  readdBlockedReason,
} from "./backups";
import {
  defaultSplit,
  fillTimeline,
  nextPeriod,
  formatSourceSkips,
  historyLines,
  presentTypes,
  skipRateText,
  sourceLink,
  sourceName,
  timelineRows,
  typeLabel,
  typeShare,
  typeSlot,
} from "./sources";

const nbsp = (s: string | null) => (s ?? "").replace(/[  ]/g, " ");
const d = (iso: string) => new Date(iso);

describe("source labels and links", () => {
  it("German type labels and fixed colour slots", () => {
    expect(typeLabel("collection")).toBe("Lieblingssongs");
    expect(typeLabel("none")).toBe("Suche/Einzeltitel/Radio");
    expect(typeLabel("xyz")).toBe("Sonstige");
    expect(typeSlot("collection")).toBe(0);
    expect(typeSlot("none")).toBe(5);
    expect(typeSlot("xyz")).toBe(-1);
  });

  it("falls back to readable names", () => {
    expect(sourceName({ type: "playlist", name: null })).toBe(
      "Unbekannte Playlist",
    );
    expect(sourceName({ type: "playlist", name: "Mood" })).toBe("Mood");
    expect(sourceName({ type: "collection", name: null })).toBe(
      "Lieblingssongs",
    );
    expect(sourceName({ type: "none", name: null })).toBe(
      "Suche/Einzeltitel/Radio",
    );
  });

  it("names liked songs in the UI language, whatever the server sends", async () => {
    expect(sourceName({ type: "collection", name: "Liked Songs" })).toBe(
      "Lieblingssongs",
    );
    await i18n.changeLanguage("en");
    try {
      expect(sourceName({ type: "collection", name: "Lieblingssongs" })).toBe(
        "Liked Songs",
      );
    } finally {
      await i18n.changeLanguage("de");
    }
  });

  it("links playlists to Spotify and albums/artists to their pages", () => {
    expect(sourceLink({ type: "playlist", id: "abc" })).toEqual({
      href: "https://open.spotify.com/playlist/abc",
      external: true,
    });
    expect(sourceLink({ type: "album", id: "al" })).toEqual({
      href: "/album/al",
      external: false,
    });
    expect(sourceLink({ type: "collection", id: null })).toBeNull();
    expect(sourceLink({ type: "show", id: "x" })).toBeNull();
  });
});

describe("sources calculations", () => {
  it("default split from the interval length", () => {
    expect(defaultSplit(d("2026-12-01"), d("2026-12-04"))).toBe("day");
    expect(defaultSplit(d("2026-09-01"), d("2026-12-04"))).toBe("week");
    expect(defaultSplit(d("2026-01-01"), d("2026-12-04"))).toBe("month");
    expect(defaultSplit(d("2020-01-01"), d("2026-12-04"))).toBe("year");
  });

  it("type share of the known plays", () => {
    const data = {
      totals: { plays: 120, known: 100, unknown: 20 },
      byType: [{ type: "collection", count: 60, durationMs: 0 }],
    };
    expect(typeShare(data, "collection")).toBe(0.6);
    expect(typeShare(data, "playlist")).toBe(0);
    expect(
      typeShare(
        { ...data, totals: { plays: 0, known: 0, unknown: 0 } },
        "collection",
      ),
    ).toBe(0);
  });

  it("types in fixed order and filled timeline rows", () => {
    const data: Pick<SourcesResponse, "byType" | "timeline"> = {
      byType: [
        { type: "none", count: 3, durationMs: 0 },
        { type: "collection", count: 9, durationMs: 0 },
      ],
      timeline: [
        { date: "2026-11-01", counts: { collection: 5, playlist: 2 } },
        { date: "2026-12-01", counts: { none: 3, collection: 4 } },
      ],
    };
    const types = presentTypes(data);
    expect(types).toEqual(["collection", "playlist", "none"]);
    expect(timelineRows(data.timeline, types)).toEqual([
      { date: "2026-11-01", total: 7, collection: 5, playlist: 2, none: 0 },
      { date: "2026-12-01", total: 7, collection: 4, playlist: 0, none: 3 },
    ]);
  });

  it("steps periods and fills gaps in the timeline", () => {
    expect(nextPeriod("2026-12-31", "day")).toBe("2027-01-01");
    expect(nextPeriod("2026-11-30", "week")).toBe("2026-12-07");
    expect(nextPeriod("2026-12-01", "month")).toBe("2027-01-01");
    expect(nextPeriod("2025-01-01", "year")).toBe("2026-01-01");
    expect(
      fillTimeline(
        [
          { date: "2026-12-01", counts: { none: 1 } },
          { date: "2026-10-01", counts: { collection: 2 } },
        ],
        "month",
      ),
    ).toEqual([
      { date: "2026-10-01", counts: { collection: 2 } },
      { date: "2026-11-01", counts: {} },
      { date: "2026-12-01", counts: { none: 1 } },
    ]);
    expect(fillTimeline([], "day")).toEqual([]);
  });

  it("skip texts per source", () => {
    expect(nbsp(skipRateText(3, 7))).toBe("43 % übersprungen (3 von 7)");
    expect(skipRateText(0, 0)).toBeNull();
    expect(
      formatSourceSkips([
        { type: "collection", name: "Lieblingssongs", events: 5, skips: 4 },
        { type: "playlist", name: "Mood", events: 3, skips: 0 },
        { type: "album", name: "X", events: 0, skips: 0 },
      ]),
    ).toBe("Lieblingssongs 4/5 · Mood 0/3");
  });

  it("history lines leave out parts without data", () => {
    expect(historyLines(null)).toEqual([]);
    expect(
      historyLines({
        entries: 0,
        skips: 0,
        chosen: 0,
        chosenSkips: 0,
        passive: 0,
        passiveSkips: 0,
      }),
    ).toEqual([]);
    expect(
      historyLines({
        entries: 12,
        skips: 5,
        chosen: 4,
        chosenSkips: 0,
        passive: 0,
        passiveSkips: 0,
      }),
    ).toEqual([
      { label: "Im Datenexport", value: "12, davon 5 übersprungen" },
      { label: "Bewusst gestartet", value: "4, davon 0 übersprungen" },
    ]);
  });
});

describe("backup helpers", () => {
  const v = (p: Partial<BackupVersion>): BackupVersion => ({
    id: 1,
    takenAt: "2026-12-01T00:00:00Z",
    name: "Mood",
    trackCount: 10,
    durationMs: 0,
    added: 0,
    removed: 0,
    first: false,
    meta: {},
    ...p,
  });

  it("detects versions with only detail changes", () => {
    expect(onlyDetailsChanged(v({}))).toBe(true);
    expect(onlyDetailsChanged(v({ first: true }))).toBe(false);
    expect(onlyDetailsChanged(v({ added: 1 }))).toBe(false);
  });

  it("lists metadata changes against the previous version", () => {
    const prev = v({
      name: "Mood",
      meta: {
        description: "a",
        image: "x",
        public: true,
        collaborative: false,
      },
    });
    const cur = v({
      name: "Mood 2",
      meta: {
        description: "b",
        image: "y",
        public: false,
        collaborative: true,
      },
    });
    expect(metaChanges(cur, prev)).toEqual([
      "Name: „Mood“ → „Mood 2“",
      "Beschreibung geändert",
      "Bild geändert",
      "Jetzt privat",
      "Jetzt gemeinsam",
    ]);
    expect(metaChanges(cur, undefined)).toEqual([]);
    // old version without meta: nothing compared but the name
    expect(
      metaChanges(v({ meta: { description: "b" } }), v({ meta: {} })),
    ).toEqual([]);
    expect(
      metaChanges(
        v({ meta: { description: "" } }),
        v({ meta: { description: "a" } }),
      ),
    ).toEqual(["Beschreibung entfernt"]);
  });

  it("readd blocked reasons", () => {
    expect(readdBlockedReason({ deleted: true, writable: true }, 3)).toContain(
      "gelöscht",
    );
    expect(
      readdBlockedReason({ deleted: false, writable: false }, 3),
    ).toContain("nicht ändern");
    expect(readdBlockedReason({ deleted: false, writable: true }, 0)).toContain(
      "nichts entfernt",
    );
    expect(
      readdBlockedReason({ deleted: false, writable: true }, 2),
    ).toBeUndefined();
  });

  it("labels non-song entries", () => {
    expect(otherItemType("local")).toBe("Lokale Datei");
    expect(otherItemType("episode")).toBe("Podcast-Folge");
    expect(otherItemType(undefined)).toBe("Sonstiges");
  });
});

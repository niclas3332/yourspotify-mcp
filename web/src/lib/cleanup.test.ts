import { beforeEach, describe, expect, it } from "vitest";
import type { CleanupTrack } from "@/api/types";
import { ApiError } from "@/api/client";
import { needsSpotifyReconnect } from "./auth";
import {
  DEFAULT_FILTERS,
  agoLabel,
  archiveBody,
  countLikedElsewhere,
  likedElsewhereLabel,
  skipNumbers,
  duplicateIds,
  estimateBytes,
  evaluateTracks,
  formatBytes,
  isProtected,
  loadArchiveChoice,
  saveArchiveChoice,
  skipDataState,
  sortTracks,
  summarize,
  trackReasons,
  type CleanupFilters,
} from "./cleanup";

const nbsp = (s: string) => s.replace(/[\u00a0\u202f]/g, " ");
const NOW = new Date("2026-12-04T12:00:00Z");
const daysAgo = (n: number) =>
  new Date(NOW.getTime() - n * 86400000).toISOString();

let pos = 0;
function track(
  p: Partial<CleanupTrack> & { id?: string; durationMs?: number } = {},
): CleanupTrack {
  const id = p.id ?? `t${pos}`;
  const position = p.position ?? pos++;
  return {
    position,
    addedAt: daysAgo(400),
    plays: 10,
    playsSinceAdded: 5,
    playable: true,
    lastPlayedAt: daysAgo(1),
    skips: 0,
    skipEvents: 0,
    contextSkips: 0,
    contextEvents: 0,
    duplicateOf: null,
    sourcePlays: 0,
    otherPlays: 0,
    otherEvents: 0,
    otherSkips: 0,
    historyEvents: 0,
    historySkips: 0,
    likedElsewhere: false,
    ...p,
    track: {
      id,
      uri: `spotify:track:${id}`,
      name: id,
      artists: [],
      album: { id: "a", name: "A", image: null },
      duration_ms: p.durationMs ?? 200_000,
    },
  };
}

const only = (over: Partial<CleanupFilters>): CleanupFilters => ({
  ...DEFAULT_FILTERS,
  notPlayed: false,
  protectNew: false,
  ...over,
});

describe("cleanup reasons", () => {
  it('"Lange nicht gehört" uses the last play and the day limit', () => {
    const f = only({ notPlayed: true, notPlayedDays: 180 });
    expect(
      trackReasons(track({ lastPlayedAt: daysAgo(10) }), f, NOW, false),
    ).toEqual([]);
    expect(
      trackReasons(track({ lastPlayedAt: daysAgo(250) }), f, NOW, false),
    ).toEqual([{ kind: "notPlayed", label: "Seit 8 Monaten nicht gehört" }]);
    expect(
      trackReasons(track({ lastPlayedAt: null }), f, NOW, false)[0]?.label,
    ).toBe("Nie gehört");
  });

  it('"Nie gehört seit Hinzufügen" needs playsSinceAdded = 0', () => {
    const f = only({ neverSinceAdded: true });
    expect(
      trackReasons(track({ playsSinceAdded: 0 }), f, NOW, false).map(
        (r) => r.kind,
      ),
    ).toEqual(["neverSinceAdded"]);
    expect(trackReasons(track({ playsSinceAdded: 1 }), f, NOW, false)).toEqual(
      [],
    );
  });

  it('"Oft übersprungen" checks rate and minimum plays in the chosen scope', () => {
    const f = only({
      skipped: true,
      skipRate: 50,
      skipMinPlays: 3,
      skipOnlySource: true,
    });
    const t = track({
      contextSkips: 2,
      contextEvents: 3,
      skips: 0,
      skipEvents: 10,
    });
    expect(nbsp(trackReasons(t, f, NOW, false)[0]!.label)).toBe(
      "67 % übersprungen (2 von 3)",
    );
    // all skips: 0 of 10
    expect(
      trackReasons(t, { ...f, skipOnlySource: false }, NOW, false),
    ).toEqual([]);
    // too few measured plays
    expect(
      trackReasons(track({ contextSkips: 2, contextEvents: 2 }), f, NOW, false),
    ).toEqual([]);
    // no measured plays at all, even with minPlays 0
    expect(
      trackReasons(track(), { ...f, skipMinPlays: 0 }, NOW, false),
    ).toEqual([]);
  });

  it('"Oft übersprungen" can add the data export entries', () => {
    const f = only({
      skipped: true,
      skipRate: 50,
      skipMinPlays: 3,
      skipOnlySource: true,
    });
    const t = track({
      contextSkips: 1,
      contextEvents: 1,
      historySkips: 3,
      historyEvents: 4,
    });
    expect(skipNumbers(t, true, false)).toEqual({ skips: 1, events: 1 });
    expect(skipNumbers(t, true, true)).toEqual({ skips: 4, events: 5 });
    expect(trackReasons(t, f, NOW, false)).toEqual([]);
    expect(
      nbsp(
        trackReasons(t, { ...f, skipIncludeHistory: true }, NOW, false)[0]!
          .label,
      ),
    ).toBe("80 % übersprungen (4 von 5)");
  });

  it('"Woanders gern gehört" uses the server flag', () => {
    const f = only({ likedElsewhere: true });
    expect(
      trackReasons(
        track({ likedElsewhere: true, otherPlays: 6 }),
        f,
        NOW,
        false,
      ),
    ).toEqual([
      { kind: "likedElsewhere", label: "Woanders gern gehört (6× woanders)" },
    ]);
    expect(
      trackReasons(track({ likedElsewhere: false }), f, NOW, false),
    ).toEqual([]);
    expect(likedElsewhereLabel(track({ likedElsewhere: true }))).toBe(
      "Woanders gern gehört",
    );
    const rows = evaluateTracks(
      [track({ likedElsewhere: true }), track({})],
      f,
      NOW,
      false,
    );
    expect(countLikedElsewhere(rows.filter((r) => r.match))).toBe(1);
    expect(rows[0]!.elsewhereNote).toBe(false);
  });

  it("a skip match that is liked elsewhere always carries the note", () => {
    const t = track({
      contextSkips: 4,
      contextEvents: 5,
      likedElsewhere: true,
      otherPlays: 3,
    });
    const [row] = evaluateTracks(
      [t],
      only({
        skipped: true,
        skipRate: 50,
        skipMinPlays: 3,
        skipOnlySource: true,
      }),
      NOW,
      false,
    );
    expect(row!.match).toBe(true);
    expect(row!.reasons.map((r) => r.kind)).toEqual(["skipped"]);
    expect(row!.elsewhereNote).toBe(true);
  });

  it('"Doppelt" only for playlists', () => {
    const f = only({ duplicates: true });
    const t = track({ duplicateOf: 4 });
    expect(trackReasons(t, f, NOW, true)).toEqual([
      { kind: "duplicate", label: "Doppelt (wie Nr. 5)" },
    ]);
    expect(trackReasons(t, f, NOW, false)).toEqual([]);
  });

  it("formats the time since the last play", () => {
    expect(agoLabel(1)).toBe("seit 1 Tag");
    expect(agoLabel(45)).toBe("seit 45 Tagen");
    expect(agoLabel(400)).toBe("seit 13 Monaten");
    expect(agoLabel(1000)).toBe("seit 2 Jahren");
  });
});

describe("cleanup matching", () => {
  it("protects recently added songs", () => {
    const f = { ...DEFAULT_FILTERS, protectDays: 30 };
    expect(isProtected(track({ addedAt: daysAgo(5) }), f, NOW)).toBe(true);
    expect(isProtected(track({ addedAt: daysAgo(40) }), f, NOW)).toBe(false);
    expect(isProtected(track({ addedAt: null }), f, NOW)).toBe(false);
    expect(
      isProtected(
        track({ addedAt: daysAgo(5) }),
        { ...f, protectNew: false },
        NOW,
      ),
    ).toBe(false);

    const [row] = evaluateTracks(
      [track({ addedAt: daysAgo(5), lastPlayedAt: null })],
      f,
      NOW,
      false,
    );
    expect(row!.reasons).toHaveLength(1);
    expect(row!.protected).toBe(true);
    expect(row!.match).toBe(false);
  });

  it('combines filters with "any" or "all"', () => {
    const a = track({ lastPlayedAt: daysAgo(300), playsSinceAdded: 0 });
    const b = track({ lastPlayedAt: daysAgo(300), playsSinceAdded: 2 });
    const c = track({ lastPlayedAt: daysAgo(2), playsSinceAdded: 2 });
    const f = only({ notPlayed: true, neverSinceAdded: true });
    expect(
      evaluateTracks([a, b, c], f, NOW, false).map((r) => r.match),
    ).toEqual([true, true, false]);
    expect(
      evaluateTracks([a, b, c], { ...f, mode: "all" }, NOW, false).map(
        (r) => r.match,
      ),
    ).toEqual([true, false, false]);
  });

  it("matches nothing without an active filter", () => {
    const rows = evaluateTracks(
      [track({ lastPlayedAt: null })],
      only({}),
      NOW,
      false,
    );
    expect(rows[0]!.match).toBe(false);
  });
});

describe("cleanup sorting", () => {
  const rows = [
    track({
      id: "x",
      position: 0,
      plays: 5,
      lastPlayedAt: daysAgo(3),
      addedAt: daysAgo(10),
    }),
    track({
      id: "y",
      position: 1,
      plays: 1,
      lastPlayedAt: null,
      addedAt: null,
    }),
    track({
      id: "z",
      position: 2,
      plays: 5,
      lastPlayedAt: daysAgo(100),
      addedAt: daysAgo(500),
    }),
  ].map((item) => ({ item }));
  const ids = (r: typeof rows) => r.map((x) => x.item.track.id);

  it("sorts by plays with position as tie-breaker", () => {
    expect(ids(sortTracks(rows, "plays", "asc"))).toEqual(["y", "x", "z"]);
    expect(ids(sortTracks(rows, "plays", "desc"))).toEqual(["x", "z", "y"]);
  });

  it("treats missing dates as oldest", () => {
    expect(ids(sortTracks(rows, "lastPlayed", "asc"))).toEqual(["y", "z", "x"]);
    expect(ids(sortTracks(rows, "added", "desc"))).toEqual(["x", "z", "y"]);
    expect(ids(sortTracks(rows, "position", "desc"))).toEqual(["z", "y", "x"]);
  });
});

describe("cleanup size estimate", () => {
  it("uses 40 kB per second (320 kbit/s)", () => {
    expect(estimateBytes(1000)).toBe(40_000);
    expect(estimateBytes(210_000)).toBe(8_400_000);
    // 1000 songs of 3:30 ≈ 8,4 GB
    expect(nbsp(formatBytes(estimateBytes(1000 * 210_000)))).toBe("8,4 GB");
    expect(nbsp(formatBytes(8_400_000))).toBe("8 MB");
    expect(nbsp(formatBytes(40_000))).toBe("40 kB");
  });

  it("summarizes before/after; a matched song leaves with all occurrences", () => {
    const f = only({ notPlayed: true });
    const rows = evaluateTracks(
      [
        track({ id: "a", lastPlayedAt: null, durationMs: 100_000 }),
        track({ id: "b", durationMs: 200_000 }),
        // second occurrence of "a", recently played itself – still removed with "a"
        track({ id: "a", durationMs: 100_000, duplicateOf: 0 }),
      ],
      f,
      NOW,
      true,
    );
    const s = summarize(rows);
    expect(s).toMatchObject({
      total: 3,
      matches: 1,
      durationBefore: 400_000,
      durationAfter: 200_000,
    });
    expect(s.bytesBefore).toBe(16_000_000);
    expect(s.bytesAfter).toBe(8_000_000);
  });

  it("lists duplicate ids once", () => {
    expect(
      duplicateIds([
        track({ id: "a" }),
        track({ id: "a", duplicateOf: 0 }),
        track({ id: "a", duplicateOf: 0 }),
      ]),
    ).toEqual(["a"]);
  });
});

describe("cleanup helpers", () => {
  beforeEach(() => localStorage.clear());

  it("skip data state", () => {
    expect(skipDataState(null, NOW)).toBe("none");
    expect(skipDataState(daysAgo(10), NOW)).toBe("recent");
    expect(skipDataState(daysAgo(200), NOW)).toBe("ok");
  });

  it("remembers the archive choice per source", () => {
    expect(loadArchiveChoice("liked")).toBeNull();
    saveArchiveChoice("liked", { playlistId: "p1", name: "Ablage" });
    saveArchiveChoice("pl2", { createName: "Neu" });
    expect(loadArchiveChoice("liked")).toEqual({
      playlistId: "p1",
      name: "Ablage",
    });
    expect(archiveBody(loadArchiveChoice("liked")!)).toEqual({
      playlistId: "p1",
    });
    expect(archiveBody(loadArchiveChoice("pl2")!)).toEqual({
      createName: "Neu",
    });
    localStorage.setItem("ys-cleanup-archive", "kaputt");
    expect(loadArchiveChoice("liked")).toBeNull();
  });

  it("detects Spotify reconnect errors", () => {
    expect(
      needsSpotifyReconnect(new ApiError(400, "SPOTIFY_RELOGIN", "")),
    ).toBe(true);
    expect(
      needsSpotifyReconnect(
        new ApiError(400, "MISSING_SCOPES", "user-library-modify"),
      ),
    ).toBe(true);
    expect(needsSpotifyReconnect(new ApiError(400, "MALFORMED", ""))).toBe(
      false,
    );
    expect(needsSpotifyReconnect(new Error("x"))).toBe(false);
  });
});

describe("unavailable songs", () => {
  it("is a reason with the country of the account", () => {
    const t = track({ playable: false, lastPlayedAt: daysAgo(1) });
    const f = { ...DEFAULT_FILTERS, notPlayed: false, unavailable: true };
    expect(trackReasons(t, f, NOW, false, "PH").map((r) => r.label)).toEqual([
      "In Philippinen nicht verfügbar",
    ]);
    expect(trackReasons(t, f, NOW, false, null).map((r) => r.label)).toEqual([
      "Im Land deines Accounts nicht verfügbar",
    ]);
    expect(
      trackReasons(track({ lastPlayedAt: daysAgo(1) }), f, NOW, false, "PH"),
    ).toEqual([]);
    expect(
      trackReasons(t, { ...f, unavailable: false }, NOW, false, "PH"),
    ).toEqual([]);
  });
});

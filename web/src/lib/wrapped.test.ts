import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { setDateLocale } from "./date";
import {
  WRAPPED_SANDBOX,
  formatBytes,
  formatWrappedPeriod,
  parseDay,
  wrappedSandbox,
} from "./wrapped";

describe("parseDay", () => {
  it("reads YYYY-MM-DD as local date", () => {
    const d = parseDay("2026-12-04");
    expect(d?.getFullYear()).toBe(2026);
    expect(d?.getMonth()).toBe(11);
    expect(d?.getDate()).toBe(4);
  });
  it("rejects other formats", () => {
    expect(parseDay("04.12.2026")).toBeNull();
  });
});

describe("formatWrappedPeriod", () => {
  beforeEach(() => setDateLocale("de-DE"));
  afterEach(() => setDateLocale("default"));
  it("formats both, one or no side", () => {
    expect(formatWrappedPeriod("2026-01-01", "2026-12-04")).toBe(
      "01.01.2026 – 04.12.2026",
    );
    expect(formatWrappedPeriod("2026-01-01", null)).toBe("ab 01.01.2026");
    expect(formatWrappedPeriod(null, "2026-12-04")).toBe("bis 04.12.2026");
    expect(formatWrappedPeriod(null, null)).toBe("");
  });
});

describe("formatBytes", () => {
  it("uses B, KB and MB", () => {
    expect(formatBytes(512)).toBe("512 B");
    expect(formatBytes(1536)).toBe("2 KB");
    expect(formatBytes(1.25 * 1024 * 1024)).toBe("1,3 MB");
  });
});

describe("wrappedSandbox", () => {
  const app = "https://music.example";
  it("keeps the opaque origin on the app origin", () => {
    expect(wrappedSandbox("/wrapped-view/t/index.html", app)).toBe(
      WRAPPED_SANDBOX,
    );
    expect(
      wrappedSandbox("https://music.example/wrapped-view/t/index.html", app),
    ).toBe(WRAPPED_SANDBOX);
  });
  it("allows the own origin on a separate Wrapped host", () => {
    expect(
      wrappedSandbox(
        "https://music-wrapped.example/wrapped-view/t/index.html",
        app,
      ),
    ).toBe(`${WRAPPED_SANDBOX} allow-same-origin`);
  });
});

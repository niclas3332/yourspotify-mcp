import { describe, expect, it } from "vitest";
import {
  formatDuration,
  formatSpan,
  formatTrackLength,
  formatVersion,
  pickImage,
} from "./format";

describe("format", () => {
  it("track length", () => {
    expect(formatTrackLength(225000)).toBe("3:45");
    expect(formatTrackLength(3725000)).toBe("1:02:05");
    expect(formatTrackLength(0)).toBe("0:00");
  });
  it("listening duration", () => {
    expect(formatDuration(0)).toBe("0 Min.");
    expect(formatDuration(45000)).toBe("45 Sek.");
    expect(formatDuration(3 * 3600000 + 12 * 60000)).toBe("3 Std. 12 Min.");
    expect(formatDuration(2 * 86400000 + 5 * 3600000 + 59 * 60000)).toBe(
      "2 T 5 Std.",
    );
  });
  it("span between dates", () => {
    expect(formatSpan(new Date(0), new Date(13 * 60000))).toBe("13 Min.");
    expect(formatSpan(new Date(0), new Date(2 * 3600000 + 13 * 60000))).toBe(
      "2 Std. 13 Min.",
    );
  });
  it("picks the smallest image that is big enough", () => {
    const images = [
      { url: "l", width: 640, height: 640 },
      { url: "m", width: 300, height: 300 },
      { url: "s", width: 64, height: 64 },
    ];
    expect(pickImage(images, 48)).toBe("s");
    expect(pickImage(images, 200)).toBe("m");
    expect(pickImage(images, 1000)).toBe("l");
    expect(pickImage([{ url: "x", width: null, height: null }], 48)).toBe("x");
    expect(pickImage([], 48)).toBeUndefined();
  });
});

describe("formatVersion", () => {
  it("shortens a commit hash", () => {
    expect(formatVersion("a7037fb859810b4cc00f6f39b58af4afd9c84349")).toBe(
      "Build a7037fb",
    );
  });
  it("shows builds after a release as release plus commits", () => {
    expect(formatVersion("1.2.0-2-g2c5296a")).toBe("v1.2.0+2");
    expect(formatVersion("1.10.3-15-gabcdef12")).toBe("v1.10.3+15");
  });
  it("keeps version numbers and dev", () => {
    expect(formatVersion("1.2.0")).toBe("v1.2.0");
    expect(formatVersion("dev")).toBe("dev");
  });
});

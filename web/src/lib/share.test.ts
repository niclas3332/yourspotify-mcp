import { describe, expect, it } from "vitest";
import { buildShareLink } from "./share";

describe("buildShareLink", () => {
  it("adds interval and token, keeps other params", () => {
    const link = buildShareLink(
      { pathname: "/top/songs", search: "?x=1" },
      { type: "preset", name: "month" },
      "tok",
      "https://s.example",
    );
    expect(link).toBe(
      "https://s.example/top/songs?x=1&gname=This+month&token=tok",
    );
  });
  it("custom range as ISO dates", () => {
    const start = new Date("2026-01-01T00:00:00.000Z");
    const end = new Date("2026-02-01T00:00:00.000Z");
    const link = new URL(
      buildShareLink(
        { pathname: "/", search: "" },
        { type: "custom", start, end },
        "t",
        "https://s.example",
      ),
    );
    expect(link.searchParams.get("gtype")).toBe("custom");
    expect(link.searchParams.get("gstart")).toBe(start.toISOString());
    expect(link.searchParams.get("gend")).toBe(end.toISOString());
  });
});

import { describe, expect, it } from "vitest";
import { applySelection, modeFromEvent, selectedIds } from "./selection";

describe("applySelection", () => {
  it("click replaces the selection", () => {
    expect(applySelection([1, 2], 5, "replace")).toEqual([5]);
  });
  it("ctrl/cmd click toggles", () => {
    expect(applySelection([1], 3, "add")).toEqual([1, 3]);
    expect(applySelection([1, 3], 3, "add")).toEqual([1]);
  });
  it("shift click selects the range from the last selected row", () => {
    expect(applySelection([2], 5, "range")).toEqual([2, 3, 4, 5]);
    expect(applySelection([5], 2, "range")).toEqual([5, 4, 3, 2]);
    expect(applySelection([], 4, "range")).toEqual([4]);
  });
  it("right click keeps an existing selection that contains the row", () => {
    expect(applySelection([1, 2], 2, "ifNotSelected")).toEqual([1, 2]);
    expect(applySelection([1, 2], 7, "ifNotSelected")).toEqual([7]);
  });
});

describe("modeFromEvent", () => {
  const e = (
    o: Partial<{ shiftKey: boolean; ctrlKey: boolean; metaKey: boolean }>,
  ) => ({
    shiftKey: false,
    ctrlKey: false,
    metaKey: false,
    ...o,
  });
  it("uses Cmd on macOS and Ctrl elsewhere", () => {
    expect(modeFromEvent(e({ metaKey: true }), true)).toBe("add");
    expect(modeFromEvent(e({ ctrlKey: true }), true)).toBe("replace");
    expect(modeFromEvent(e({ ctrlKey: true }), false)).toBe("add");
    expect(modeFromEvent(e({ shiftKey: true }), false)).toBe("range");
  });
  it("toggle mode: a plain click toggles, shift still selects a range", () => {
    expect(modeFromEvent(e({}), false, true)).toBe("add");
    expect(modeFromEvent(e({ ctrlKey: true }), false, true)).toBe("add");
    expect(modeFromEvent(e({ shiftKey: true }), false, true)).toBe("range");
    expect(modeFromEvent(e({}), false)).toBe("replace");
  });
});

describe("selectedIds", () => {
  it("unique ids in selection order", () => {
    const items = [{ id: "a" }, { id: "b" }, { id: "a" }, { id: "c" }];
    expect(selectedIds(items, [3, 0, 2, 9])).toEqual(["c", "a"]);
  });
});

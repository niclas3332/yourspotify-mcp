// Multi-selection of list rows (history, top songs), same rules as
// your_spotify's Selectable context: click = only this row, Ctrl/Cmd+click =
// toggle-add, Shift+click = range from the last selected row.
// Toggle mode (lists where you nearly always pick many rows, e.g. cleanup):
// click = toggle this row, Shift+click = range.

export type SelectMode = "replace" | "add" | "range" | "ifNotSelected";

export function isMacPlatform(): boolean {
  return (
    typeof navigator !== "undefined" &&
    /mac|iphone|ipad/i.test(navigator.platform || navigator.userAgent)
  );
}

export function modeFromEvent(
  e: { shiftKey: boolean; ctrlKey: boolean; metaKey: boolean },
  mac = isMacPlatform(),
  toggle = false,
): SelectMode {
  if (e.shiftKey) return "range";
  if (toggle || (mac ? e.metaKey : e.ctrlKey)) return "add";
  return "replace";
}

export function applySelection(
  selected: number[],
  index: number,
  mode: SelectMode,
): number[] {
  switch (mode) {
    case "replace":
      return [index];
    case "add":
      // Ctrl-click on a selected row removes it (the original only added).
      return selected.includes(index)
        ? selected.filter((i) => i !== index)
        : [...selected, index];
    case "ifNotSelected":
      return selected.includes(index) ? selected : [index];
    case "range": {
      const last = selected.at(-1);
      if (last === undefined) return [index];
      const step = Math.sign(index - last) || 1;
      const added: number[] = [];
      for (let i = last; step < 0 ? i >= index : i <= index; i += step)
        added.push(i);
      const result = [...selected];
      for (const i of added) if (!result.includes(i)) result.push(i);
      // Keep the clicked row last so the next Shift+click extends from it.
      return [...result.filter((i) => i !== index), index];
    }
  }
}

/** Unique ids of the selected rows, in selection order. */
export function selectedIds<T extends { id: string }>(
  items: T[],
  selected: number[],
): string[] {
  const out: string[] = [];
  for (const i of selected) {
    const id = items[i]?.id;
    if (id && !out.includes(id)) out.push(id);
  }
  return out;
}

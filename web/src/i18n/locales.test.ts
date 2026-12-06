import { describe, expect, it } from "vitest";

type Messages = Record<string, unknown>;

const files = import.meta.glob<{ default: Messages }>("./locales/*/*.json", {
  eager: true,
});

/** All keys of a namespace as "a.b.c" (leaves only). */
function keys(obj: Messages, prefix = ""): string[] {
  return Object.entries(obj).flatMap(([k, v]) =>
    v !== null && typeof v === "object"
      ? keys(v as Messages, `${prefix}${k}.`)
      : [`${prefix}${k}`],
  );
}

function byLanguage(lang: string): Map<string, Messages> {
  const out = new Map<string, Messages>();
  for (const [path, mod] of Object.entries(files)) {
    const [, l, ns] = /\/locales\/([^/]+)\/([^/]+)\.json$/.exec(path) ?? [];
    if (l === lang && ns) out.set(ns, mod.default);
  }
  return out;
}

describe("translations", () => {
  const de = byLanguage("de");
  const en = byLanguage("en");

  it("has the same namespaces in de and en", () => {
    expect([...en.keys()].sort()).toEqual([...de.keys()].sort());
  });

  for (const [ns, deMessages] of de) {
    it(`has the same keys in de and en: ${ns}`, () => {
      const enMessages = en.get(ns) ?? {};
      expect(keys(enMessages).sort()).toEqual(keys(deMessages).sort());
    });

    it(`has no empty texts: ${ns}`, () => {
      const empty = (m: Messages) =>
        keys(m).filter((k) => {
          const v = k
            .split(".")
            .reduce<unknown>((o, part) => (o as Messages)?.[part], m);
          return typeof v !== "string" || v.trim() === "";
        });
      expect(empty(deMessages)).toEqual([]);
      expect(empty(en.get(ns) ?? {})).toEqual([]);
    });
  }
});

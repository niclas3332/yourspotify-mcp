// Playlist backup helpers: what changed besides the songs, readd state.
import type { BackupMeta, BackupPlaylist, BackupVersion } from "@/api/types";

/** Version without song changes (only name/description/image/visibility). */
export function onlyDetailsChanged(
  v: Pick<BackupVersion, "first" | "added" | "removed">,
): boolean {
  return !v.first && v.added === 0 && v.removed === 0;
}

function has<K extends keyof BackupMeta>(m: BackupMeta, key: K): boolean {
  return Object.prototype.hasOwnProperty.call(m, key);
}

/**
 * Changes of the metadata compared to the previous version, as short German
 * texts. Keys missing in one of both (versions before migration 00003 have
 * meta = {}) are not compared.
 */
export function metaChanges(
  cur: Pick<BackupVersion, "name" | "meta">,
  prev: Pick<BackupVersion, "name" | "meta"> | undefined,
): string[] {
  if (!prev) return [];
  const out: string[] = [];
  const a = prev.meta ?? {};
  const b = cur.meta ?? {};
  if (cur.name !== prev.name) out.push(`Name: „${prev.name}“ → „${cur.name}“`);
  if (
    has(a, "description") &&
    has(b, "description") &&
    (a.description ?? "") !== (b.description ?? "")
  ) {
    out.push(b.description ? "Beschreibung geändert" : "Beschreibung entfernt");
  }
  if (
    has(a, "image") &&
    has(b, "image") &&
    (a.image ?? null) !== (b.image ?? null)
  ) {
    out.push(b.image ? "Bild geändert" : "Bild entfernt");
  }
  if (
    has(a, "public") &&
    has(b, "public") &&
    a.public !== b.public &&
    b.public !== null &&
    b.public !== undefined
  ) {
    out.push(b.public ? "Jetzt öffentlich" : "Jetzt privat");
  }
  if (
    has(a, "collaborative") &&
    has(b, "collaborative") &&
    Boolean(a.collaborative) !== Boolean(b.collaborative)
  ) {
    out.push(b.collaborative ? "Jetzt gemeinsam" : "Nicht mehr gemeinsam");
  }
  return out;
}

/** Why "Entfernte Songs wieder hinzufügen" is not possible (undefined = possible). */
export function readdBlockedReason(
  p: Pick<BackupPlaylist, "deleted" | "writable">,
  removed: number,
): string | undefined {
  if (p.deleted) return "Die Playlist wurde gelöscht.";
  if (!p.writable) return "Diese Playlist darfst du nicht ändern.";
  if (removed === 0) return "In dieser Version wurde nichts entfernt.";
  return undefined;
}

/** German label of a non-song playlist entry (meta.otherItems[].type). */
export function otherItemType(type: string | undefined): string {
  switch (type) {
    case "local":
      return "Lokale Datei";
    case "episode":
      return "Podcast-Folge";
    case "removed":
      return "Nicht mehr verfügbar";
    default:
      return type ? type : "Sonstiges";
  }
}

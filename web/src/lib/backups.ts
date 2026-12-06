// Playlist backup helpers: what changed besides the songs, readd state.
import type { BackupMeta, BackupPlaylist, BackupVersion } from "@/api/types";
import i18n from "@/i18n";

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
  if (cur.name !== prev.name)
    out.push(i18n.t("backups:meta.name", { from: prev.name, to: cur.name }));
  if (
    has(a, "description") &&
    has(b, "description") &&
    (a.description ?? "") !== (b.description ?? "")
  ) {
    out.push(
      i18n.t(
        b.description
          ? "backups:meta.descriptionChanged"
          : "backups:meta.descriptionRemoved",
      ),
    );
  }
  if (
    has(a, "image") &&
    has(b, "image") &&
    (a.image ?? null) !== (b.image ?? null)
  ) {
    out.push(
      i18n.t(
        b.image ? "backups:meta.imageChanged" : "backups:meta.imageRemoved",
      ),
    );
  }
  if (
    has(a, "public") &&
    has(b, "public") &&
    a.public !== b.public &&
    b.public !== null &&
    b.public !== undefined
  ) {
    out.push(i18n.t(b.public ? "backups:meta.public" : "backups:meta.private"));
  }
  if (
    has(a, "collaborative") &&
    has(b, "collaborative") &&
    Boolean(a.collaborative) !== Boolean(b.collaborative)
  ) {
    out.push(
      i18n.t(
        b.collaborative
          ? "backups:meta.collaborative"
          : "backups:meta.notCollaborative",
      ),
    );
  }
  return out;
}

/** Why "Entfernte Songs wieder hinzufügen" is not possible (undefined = possible). */
export function readdBlockedReason(
  p: Pick<BackupPlaylist, "deleted" | "writable">,
  removed: number,
): string | undefined {
  if (p.deleted) return i18n.t("backups:readdBlocked.deleted");
  if (!p.writable) return i18n.t("backups:readdBlocked.notWritable");
  if (removed === 0) return i18n.t("backups:readdBlocked.nothingRemoved");
  return undefined;
}

/** German label of a non-song playlist entry (meta.otherItems[].type). */
export function otherItemType(type: string | undefined): string {
  switch (type) {
    case "local":
      return i18n.t("backups:otherItem.local");
    case "episode":
      return i18n.t("backups:otherItem.episode");
    case "removed":
      return i18n.t("backups:otherItem.removed");
    default:
      return type ? type : i18n.t("backups:otherItem.other");
  }
}

/** Display name of a playlist; the liked songs get their name in the UI language. */
export function playlistName(p: { name: string; isLiked?: boolean }): string {
  return p.isLiked ? i18n.t("backups:likedSongs") : p.name;
}

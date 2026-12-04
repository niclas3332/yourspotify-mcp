import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { api } from "@/api/endpoints";
import type { Album, Artist } from "@/api/types";

function toMap<T extends { id: string }>(
  items: T[] | undefined,
): Record<string, T> {
  const out: Record<string, T> = {};
  for (const i of items ?? []) out[i.id] = i;
  return out;
}

/** Loads artists by id (GET /api/artist/:ids), like your_spotify useLoadArtists. */
export function useArtists(ids: string[]) {
  const unique = [...new Set(ids)].sort();
  const q = useQuery({
    queryKey: ["artists", unique],
    queryFn: () => api.artists(unique),
    enabled: unique.length > 0,
    staleTime: 10 * 60_000,
    // keep already loaded names/covers visible while more ids load
    placeholderData: keepPreviousData,
  });
  return {
    artists: toMap<Artist>(q.data),
    loaded: unique.length === 0 || q.isFetched,
    error: q.error,
  };
}

/** Loads albums by id (GET /api/album/:ids). */
export function useAlbums(ids: string[]) {
  const unique = [...new Set(ids)].sort();
  const q = useQuery({
    queryKey: ["albums", unique],
    queryFn: () => api.albums(unique),
    enabled: unique.length > 0,
    staleTime: 10 * 60_000,
    // keep already loaded names/covers visible while more ids load
    placeholderData: keepPreviousData,
  });
  return {
    albums: toMap<Album>(q.data),
    loaded: unique.length === 0 || q.isFetched,
    error: q.error,
  };
}

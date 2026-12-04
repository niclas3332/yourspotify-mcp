import { detailToQuery, type IntervalDetail } from "./intervals";

/** Prefix of the global interval URL params (gname / gtype, gstart, gend). */
export const GLOBAL_PREFIX = "g";

/** Share link of the current page: interval params + public token (your_spotify useShareLink). */
export function buildShareLink(
  location: { pathname: string; search: string },
  detail: IntervalDetail,
  token: string,
  origin: string = window.location.origin,
): string {
  const search = new URLSearchParams(location.search);
  for (const [k, v] of Object.entries(detailToQuery(detail, GLOBAL_PREFIX)))
    search.set(k, v);
  search.set("token", token);
  return `${origin}${location.pathname}?${search.toString()}`;
}

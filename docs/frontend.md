# Frontend (web/)

React single-page app. The Go binary embeds the build output (`web/embed.go`, `//go:embed all:dist`).

## Stack

- React 19, TypeScript, Vite, Tailwind v4 (`@tailwindcss/vite`), shadcn/ui on `radix-ui`
- TanStack Query for server state, react-router for routing, Recharts for charts
- lucide-react icons, sonner toasts, vitest + Testing Library

## Commands (in `web/`)

| Command | What it does |
|---|---|
| `npm run dev` | Vite dev server; proxies `/api`, `/mcp`, `/oauth`, `/.well-known` to `http://localhost:8080` |
| `npm run typecheck` | `tsc -b` |
| `npm run lint` | oxlint |
| `npm test` | vitest (unit tests for intervals, stats, selection, skips, format, API client, share link) |
| `npm run build` | `tsc -b && vite build` into `web/dist` (`emptyOutDir`; `dist/.gitkeep` comes back from `public/.gitkeep`) |

## Structure

```
web/src
  api/          client.ts (fetch, token, errors), endpoints.ts (all API calls), types.ts (response types)
  context/      app-context (user, guest, interval, dark mode), playlist-context (playlist dialog)
  hooks/        use-play, use-infinite-list, use-interval-query, use-entities, use-media-query
  lib/          date, intervals, stats, format, selection, skips, share, auth (pure functions, tested)
  components/   layout (AppShell, Sidebar, Logo), charts (chart-kit, TimeSeriesChart, HourBarChart, ...),
                ui (shadcn), shared pieces (Panel, States, Cover, Links, IntervalSelector, SearchDialog,
                PlaylistDialog, TrackSelection, InfiniteSentinel, PageHeader, StatTile)
  pages/        one file per route, settings/ for the settings tabs
```

## Conventions

- UI text is German, sentence case, no ALL-CAPS labels.
- Dates go through `DateFormatter` (`lib/date.ts`); the locale is `settings.dateFormat` (`default` = browser locale).
- Interval-bound data uses `useIntervalQuery` (query key contains the interval and the metric; previous data stays visible while loading).
- Paged lists use `useInfiniteList` with `PAGE_SIZE = 20`.
- Guest view: `?token=` is read once, kept in memory and `sessionStorage`, and added to every API request.
- API errors are `{code, message}`; `ApiError.code` is used for Spotify messages (`NO_ACTIVE_DEVICE`, `PREMIUM_REQUIRED`, `SPOTIFY_RELOGIN`).
- The global interval is read once from `gname` / `gtype` + `gstart` + `gend` and then removed from the URL. Affinity results use the prefix `c`.

## Design tokens

Defined in `web/src/index.css`:

- Surfaces in ink-indigo (light `#f3f2f7` / dark `#100f18`), one amber accent (`--primary`) for actions and the active state.
- Font: Bricolage Grotesque Variable for all text; `display` utility for large headings, `tabular` for number columns.
- Radius: cards `rounded-xl`, controls `rounded-md`/`rounded-lg`, album covers 6px, artist images round.
- Chart colors: `--series-1` … `--series-8` (validated categorical palette, own steps for dark mode), `--series-other` for the "Andere" group, `--grid`, `--axis`. Charts read them at runtime via `useChartColors()`.

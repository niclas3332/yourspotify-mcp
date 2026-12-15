# YourSpotify-extended – Projektregeln

Go-Nachbau von your_spotify (Postgres, React/Vite-SPA im Binary eingebettet, MCP mit OAuth).
Die globalen Regeln aus `~/AGENTS.md` gelten zusätzlich.

## Prüfen vor dem Abschluss

- Go: `go vet ./...` und `go test ./...` (Tests nutzen ein lokales Postgres im Docker, nie die Produktiv-DB).
- Web (`web/`): `npx tsc -b`, `npx oxlint`, `npx vitest run`, `npm run format:check`.
- Formatieren nur mit `npm run format` (Prettier, Konfiguration in `web/.prettierrc.json`). Nie Prettier mit eigenen Optionen oder auf einzelne fremde Dateien laufen lassen.
- Kein `npm run build`; das Image baut das Frontend selbst.
- Sicherheit (lokal, nicht in der CI): `govulncheck ./...` (`go install golang.org/x/vuln/cmd/govulncheck@latest`, liegt in `~/go/bin`) und `osv-scanner scan source -r .` (`brew install osv-scanner`). Funde in Abhängigkeiten beheben. Funde in der Go-Standardbibliothek hängen von der lokalen Go-Version ab; das Image baut mit `golang:1.26` (neueste 1.26.x). Im Zweifel das Programm mit dieser Version bauen (`GOTOOLCHAIN=go1.26.x`) und mit `govulncheck -mode binary` prüfen.

## Sprachen (Deutsch und Englisch)

- Die Web-UI ist zweisprachig (i18next). Kein sichtbarer Text fest im Code: jeder neue Text kommt in `web/src/i18n/locales/de/<namespace>.json` **und** `en/<namespace>.json` mit gleichem Schlüssel. `src/i18n/locales.test.ts` schlägt fehl, wenn Schlüssel fehlen oder leer sind.
- Komponenten: `useTranslation("<namespace>")`, gemeinsame Texte aus `common`. Außerhalb von React (`lib/*.ts`): `i18n.t(...)` erst beim Aufruf, nie in Konstanten auf Modulebene (die würden beim Sprachwechsel nicht neu übersetzt).
- Mengen mit `_one`/`_other` und `count` (auch im Deutschen: „1 Song“, „2 Songs“).
- Zahlen über `formatNumber`/`numberLocale()` aus `lib/format.ts`, nie fest `de-DE`.
- Tests laufen auf Deutsch (`src/test/setup.ts`).
- Server-Seiten (OAuth, geteilte Wrapped-Seite) wählen die Sprache mit `httpapi.Lang(r)` (Accept-Language). MCP-Tool-Texte sind Englisch.
- READMEs und Doku für Nutzer: Englisch (`README.md`, `docs/mcp.md`) plus deutsche Fassung (`README.de.md`, `docs/mcp.de.md`). Bei Änderungen beide anpassen.

## UI

- Links: Entweder ist das ganze Element ein Link (z. B. ein Listeneintrag ohne andere Funktion, mit Pfeil rechts) oder nur der Text. Nie leerer Platz neben dem Text. Kein `block`, `flex-1` oder `w-full` am `<a>`/`<Link>`; `block truncate` gehört an ein umschließendes `<span>`, der Link bleibt inline.
- Künstler, Songs und Alben sind überall verlinkt (`TrackLink`, `ArtistLink`, `ArtistLinks`, `AlbumLink` aus `components/Links.tsx`).
- Kein `select-none`: Text muss kopierbar bleiben.
- Aufräumen-Seite: Links (z. B. Songtitel) öffnen in einem neuen Tab (`target="_blank" rel="noreferrer"`), damit Auswahl und Filter erhalten bleiben. Sonst überall im selben Tab.
- Aufräumen-Auswahl: Klick wählt einen Song an oder ab (Toggle), Umschalt+Klick wählt einen Bereich.
- Filter „Nicht verfügbar“ ist standardmäßig aus.

## Daten

- Katalog (`tracks`, `albums`, `artists`) enthält nur gehörte Einträge. Song- und Künstlerseite laden fehlende Einträge einmal von Spotify nach (`ensureItem` in `internal/httpapi/catalog_routes.go`, nur bei Abfragen mit genau einer ID).
- Track-Relinking: Spotify speichert in Playlists/Lieblingssongs eine Katalog-ID, die im Land des Accounts nicht abspielbar sein kann. Mit `market=from_token` kommt die abspielbare ID plus `linked_from` (gespeicherte ID).
  - Anzeigen, Statistiken und Abspielen nutzen die abspielbare ID.
  - Entfernen aus Playlist/Bibliothek nutzt die gespeicherte ID.
  - Backups behalten die gespeicherte ID in `id` und speichern die abspielbare in `play_id`.
  - Plays aus recently-played haben immer die abspielbare ID.
  - Verfügbarkeit hängt vom Land des Spotify-Accounts ab (`/me` → `country`), nicht vom Standort.
- Keine Songs über Name oder ISRC zusammenführen: gleicher Name heißt nicht gleicher Song.
- Quellen (Kontext eines Plays):
  - Alle Lieblingssongs-Kontexte zählen als eine Quelle `collection`, auch die generierte Playlist „Liked Songs“/„Lieblingssongs“ (`37i9dQZF…`).
  - „Unbekannt“ (kein Kontext gespeichert, z. B. vor dem Start oder importiert) ist etwas anderes als „keine Quelle“ (`none`: Suche, Einzelsong, Radio).
  - Skips zählen immer pro Quelle, in der sie passiert sind.

## Wrapped

- KI-gebaute Seiten (HTML/JS/Assets) aus `save_wrapped` oder ZIP-Upload. Inhalt nur unter `/wrapped-view/<signierter View-Token>/…` (24 h gültig), öffentlich nur über `/w/<share_token>`.
- Inhalt immer in Sandbox (CSP `sandbox` plus iframe-`sandbox`). `allow-same-origin` nur auf der eigenen Domain `WRAPPED_URL`, nie unter `BASE_URL`. Auf dem Wrapped-Host liefert der Server nur `/wrapped-view/` aus.
- Schreibende `/api/`-Anfragen von fremden Ursprüngen blockt `blockCrossOriginWrites` (`cmd/app/serve.go`); nicht entfernen, sonst kann ein Wrapped auf `music-wrapped` mit dem Lax-Cookie Aktionen auslösen.
- Löschen von Wrapped nur in der App, nicht per MCP.
- Jedes neue MCP-Tool gehört in `allTools` in `internal/mcpserver/e2e_test.go`.

## Versionen und Releases

- Fertige Arbeit immer committen und auf `main` pushen, ohne Rückfrage. Der Push startet den Build, also erst pushen, wenn alles fertig und geprüft ist.

- Semantic Versioning, Git-Tags `vX.Y.Z`, dazu ein GitHub-Release (`gh release create vX.Y.Z --verify-tag`).
- CI (`.github/workflows/image.yml`): Push auf `main` baut `:latest` und `:<commit>` mit Version aus `git describe` (z. B. `1.2.0-2-gabc1234`, Anzeige „v1.2.0+2“); Tag `vX.Y.Z` baut `:X.Y.Z`, `:X.Y` und `:latest` (Anzeige „vX.Y.Z“). So gibt es immer eine Versionsnummer.
- Versionshinweise: Vor jedem Release die neue Version oben in `web/src/changelog/CHANGELOG.md` **und** `CHANGELOG.de.md` eintragen (gleiche Versionen, neueste zuerst; `changelog.test.ts` prüft das). Die App zeigt sie beim Klick auf die Versionsnummer. Die GitHub-Release-Notes daraus übernehmen (Englisch, darunter Deutsch).
- Tag erst pushen, wenn der Build für `main` fertig ist, sonst schreiben beide Läufe gleichzeitig `:latest`.
- Unraid nutzt `:latest`; nach dem Build `update_container yourspotify-extended`.

# yourspotify-mcp – Projektregeln

Go-Nachbau von your_spotify (Postgres, React/Vite-SPA im Binary eingebettet, MCP mit OAuth).
Die globalen Regeln aus `~/AGENTS.md` gelten zusätzlich.

## Prüfen vor dem Abschluss

- Go: `go vet ./...` und `go test ./...` (Tests nutzen ein lokales Postgres im Docker, nie die Produktiv-DB).
- Web (`web/`): `npx tsc -b`, `npx oxlint`, `npx vitest run`, `npm run format:check`.
- Formatieren nur mit `npm run format` (Prettier, Konfiguration in `web/.prettierrc.json`). Nie Prettier mit eigenen Optionen oder auf einzelne fremde Dateien laufen lassen.
- Kein `npm run build`; das Image baut das Frontend selbst.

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

## Versionen und Releases

- Semantic Versioning, Git-Tags `vX.Y.Z`, dazu ein GitHub-Release (`gh release create vX.Y.Z --verify-tag`).
- CI (`.github/workflows/image.yml`): Push auf `main` baut `:latest` und `:<commit>` (Anzeige „Build abc1234“); Tag `vX.Y.Z` baut `:X.Y.Z`, `:X.Y` und `:latest` (Anzeige „vX.Y.Z“).
- Tag erst pushen, wenn der Build für `main` fertig ist, sonst schreiben beide Läufe gleichzeitig `:latest`.
- Unraid nutzt `:latest`; nach dem Build `update_container yourspotify-mcp`.

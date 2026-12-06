**Deutsch** | [English](troubleshooting.md)

# Häufige Probleme

| Problem | Lösung |
|---|---|
| Spotify meldet „INVALID_CLIENT: Invalid redirect URI“ | Die Redirect-URI im Spotify-Dashboard muss genau `BASE_URL` + `/api/oauth/spotify/callback` sein. Auf `http`/`https` und den `/` am Ende achten. |
| Login klappt bei einem zweiten Account nicht | Den Account im Spotify-Dashboard unter **User Management** eintragen. Neue Registrierungen lassen sich außerdem in den Einstellungen der App abschalten. |
| „Kein aktives Gerät“ beim Abspielen | Spotify einmal auf einem Gerät öffnen und kurz etwas abspielen. Play/Pause braucht Spotify Premium. |
| Claude oder ChatGPT erreichen den MCP-Server nicht | `BASE_URL` muss aus dem Internet per HTTPS erreichbar sein, und die Pfade `/mcp`, `/oauth/` und `/.well-known/` müssen unverändert an die App gehen. |
| Statistiken sind fast leer | Normal am Anfang. Alten Verlauf importieren ([README → Schritt 6](../README.de.md#schritt-6-optional-alten-verlauf-importieren)). |

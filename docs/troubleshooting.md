[Deutsch](troubleshooting.de.md) | **English**

# Common problems

| Problem | Solution |
|---|---|
| Spotify reports “INVALID_CLIENT: Invalid redirect URI” | The redirect URI in the Spotify dashboard must be exactly `BASE_URL` + `/api/oauth/spotify/callback`. Watch out for `http`/`https` and the `/` at the end. |
| Login does not work for a second account | Add the account in the Spotify dashboard under **User Management**. New sign-ups can also be turned off in the settings of the app. |
| “No active device” when playing | Open Spotify on a device once and play something briefly. Play/pause needs Spotify Premium. |
| Claude or ChatGPT cannot reach the MCP server | `BASE_URL` must be reachable from the internet via HTTPS, and the paths `/mcp`, `/oauth/` and `/.well-known/` must reach the app unchanged. |
| Statistics are almost empty | Normal at the start. Import your old history ([README → Step 6](../README.md#step-6-optional-import-your-old-history)). |

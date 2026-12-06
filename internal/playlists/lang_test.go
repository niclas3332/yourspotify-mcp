package playlists

import (
	"context"
	"testing"
	"time"
)

func TestSpotifyTextsFollowLang(t *testing.T) {
	taken := time.Date(2026, 12, 6, 14, 5, 0, 0, time.UTC)
	de, en := context.Background(), WithLang(context.Background(), "en")
	liked := PlaylistRef{ID: LikedID, Name: LikedName, IsLiked: true}
	mood := PlaylistRef{ID: "p1", Name: "Mood"}

	cases := []struct{ got, want string }{
		{likedName(de), "Lieblingssongs"},
		{likedName(en), "Liked Songs"},
		{likedName(WithLang(context.Background(), "fr")), "Lieblingssongs"},
		{sourceName(en, liked), "Liked Songs"},
		{sourceName(en, mood), "Mood"},
		{archiveDescription(de, "Mood"), "Ablage für aussortierte Songs aus „Mood“ (yourspotify)"},
		{archiveDescription(en, "Mood"), "Archive for songs sorted out of “Mood” (yourspotify)"},
		{restoredName(de, "Mood", taken), "Mood (Backup 06.12.2026)"},
		{restoredName(en, "Mood", taken), "Mood (Backup 2026-12-06)"},
		{restoredDescription(de, taken), "Wiederhergestellt aus dem Backup vom 06.12.2026 14:05 UTC"},
		{restoredDescription(en, taken), "Restored from the backup of 2026-12-06 14:05 UTC"},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("got %q, want %q", c.got, c.want)
		}
	}
}

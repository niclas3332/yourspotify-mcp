package playlists

import (
	"context"
	"fmt"
	"time"
)

// Texts the service writes to Spotify (playlist names and descriptions)
// follow the UI language of the request. The HTTP handlers set it with
// WithLang; without it the texts are German, as before.

type langKey struct{}

// WithLang stores the language ("de" or "en") for texts written to Spotify.
func WithLang(ctx context.Context, lang string) context.Context {
	return context.WithValue(ctx, langKey{}, lang)
}

func langOf(ctx context.Context) string {
	if l, _ := ctx.Value(langKey{}).(string); l == "en" {
		return "en"
	}
	return "de"
}

// likedName is the name of the liked songs in a playlist name or file name.
func likedName(ctx context.Context) string {
	if langOf(ctx) == "en" {
		return "Liked Songs"
	}
	return LikedName
}

// archiveDescription is the description of a new archive playlist.
func archiveDescription(ctx context.Context, source string) string {
	if langOf(ctx) == "en" {
		return "Archive for songs sorted out of “" + source + "” (yourspotify)"
	}
	return "Ablage für aussortierte Songs aus „" + source + "“ (yourspotify)"
}

// restoredName and restoredDescription describe a playlist restored from
// the backup taken at taken.
func restoredName(ctx context.Context, name string, taken time.Time) string {
	if langOf(ctx) == "en" {
		return fmt.Sprintf("%s (Backup %s)", name, taken.Format("2006-01-02"))
	}
	return fmt.Sprintf("%s (Backup %s)", name, taken.Format("02.01.2006"))
}

func restoredDescription(ctx context.Context, taken time.Time) string {
	if langOf(ctx) == "en" {
		return "Restored from the backup of " + taken.Format("2006-01-02 15:04") + " UTC"
	}
	return "Wiederhergestellt aus dem Backup vom " + taken.Format("02.01.2006 15:04") + " UTC"
}

// sourceName is the display name of a cleanup source (liked songs in the
// request language).
func sourceName(ctx context.Context, ref PlaylistRef) string {
	if ref.IsLiked {
		return likedName(ctx)
	}
	return ref.Name
}

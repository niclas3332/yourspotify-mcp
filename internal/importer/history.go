package importer

import (
	"context"
	"strings"
	"time"
)

// historyRow is one entry of streaming_history.
type historyRow struct {
	itemType                                          string
	trackID, uri, track, artist, album, episode, show *string
	platform, country, ip, reasonStart, reasonEnd     *string
	shuffle, skipped, offline, incognito              *bool
	offlineTS                                         *int64
}

func str(v string) *string {
	if v == "" {
		return nil
	}
	return &v
}

func toRow(typ string, it item) historyRow {
	if typ == TypePrivacy {
		return historyRow{itemType: "track", track: str(it.Track), artist: str(it.Artist)}
	}
	e := it.Full
	r := historyRow{itemType: "unknown", track: e.Track, artist: e.Artist, album: e.Album, platform: e.Platform,
		country: e.ConnCountry, ip: e.IPAddr, reasonStart: e.ReasonStart, reasonEnd: e.ReasonEnd,
		shuffle: e.Shuffle, skipped: e.Skipped, offline: e.Offline, incognito: e.Incognito}
	if e.OfflineTimestamp != nil {
		v := int64(*e.OfflineTimestamp)
		r.offlineTS = &v
	}
	switch {
	case e.URI != nil && *e.URI != "":
		r.itemType, r.uri = "track", e.URI
		if parts := strings.Split(*e.URI, ":"); len(parts) >= 3 && parts[2] != "" {
			r.trackID = &parts[2]
		}
	case e.EpisodeURI != nil && *e.EpisodeURI != "":
		r.itemType, r.uri, r.episode, r.show = "episode", e.EpisodeURI, e.EpisodeName, e.ShowName
	case (e.ChapterURI != nil && *e.ChapterURI != "") || (e.AudiobookURI != nil && *e.AudiobookURI != ""):
		r.itemType, r.uri, r.episode, r.show = "audiobook", e.ChapterURI, e.AudiobookChapter, e.AudiobookTitle
		if r.uri == nil {
			r.uri = e.AudiobookURI
		}
	}
	return r
}

// storeHistory saves all entries of the export (idempotent: the same entry
// is stored once, also on retry or when the same files are imported again).
func (s *Service) storeHistory(ctx context.Context, userID, stateID, typ string, items []item) error {
	for start := 0; start < len(items); start += 1000 {
		chunk := items[start:min(start+1000, len(items))]
		n := len(chunk)
		var (
			ts                                                       = make([]time.Time, n)
			ms                                                       = make([]int32, n)
			types, raws                                              = make([]string, n), make([]string, n)
			trackIDs, uris, tracks, artists, albums, episodes, shows = make([]*string, n), make([]*string, n), make([]*string, n), make([]*string, n), make([]*string, n), make([]*string, n), make([]*string, n)
			platforms, countries, ips, reasonStarts, reasonEnds      = make([]*string, n), make([]*string, n), make([]*string, n), make([]*string, n), make([]*string, n)
			shuffles, skipped, offline, incognito                    = make([]*bool, n), make([]*bool, n), make([]*bool, n), make([]*bool, n)
			offlineTS                                                = make([]*int64, n)
		)
		for i, it := range chunk {
			r := toRow(typ, it)
			ts[i], ms[i], types[i], raws[i] = it.EndTime, int32(it.MsPlayed), r.itemType, string(it.Raw)
			if raws[i] == "" {
				raws[i] = "{}"
			}
			trackIDs[i], uris[i], tracks[i], artists[i], albums[i], episodes[i], shows[i] = r.trackID, r.uri, r.track, r.artist, r.album, r.episode, r.show
			platforms[i], countries[i], ips[i], reasonStarts[i], reasonEnds[i] = r.platform, r.country, r.ip, r.reasonStart, r.reasonEnd
			shuffles[i], skipped[i], offline[i], incognito[i], offlineTS[i] = r.shuffle, r.skipped, r.offline, r.incognito, r.offlineTS
		}
		_, err := s.pool.Exec(ctx, `INSERT INTO streaming_history (user_id, format, ts, ms_played, item_type, track_id, uri,
				track_name, artist_name, album_name, episode_name, show_name, platform, conn_country, ip_addr,
				reason_start, reason_end, shuffle, skipped, offline, offline_timestamp, incognito_mode, raw, import_id)
			SELECT $1, $2, x.*, $24 FROM unnest($3::timestamptz[], $4::int[], $5::text[], $6::text[], $7::text[], $8::text[],
				$9::text[], $10::text[], $11::text[], $12::text[], $13::text[], $14::text[], $15::text[], $16::text[],
				$17::text[], $18::bool[], $19::bool[], $20::bool[], $21::bigint[], $22::bool[], $23::jsonb[]) AS x
			ON CONFLICT DO NOTHING`,
			userID, typ, ts, ms, types, trackIDs, uris, tracks, artists, albums, episodes, shows, platforms, countries, ips,
			reasonStarts, reasonEnds, shuffles, skipped, offline, offlineTS, incognito, raws, stateID)
		if err != nil {
			return err
		}
	}
	return nil
}

// linkHistory sets the track id of privacy entries matched by search.
func (s *Service) linkHistory(ctx context.Context, userID string, batch []pending) error {
	var ts []time.Time
	var names, artists, ids []string
	for _, p := range batch {
		ts = append(ts, p.item.EndTime)
		names = append(names, p.item.Track)
		artists = append(artists, p.item.Artist)
		ids = append(ids, p.track.ID)
	}
	_, err := s.pool.Exec(ctx, `UPDATE streaming_history h SET track_id = x.id
		FROM unnest($2::timestamptz[], $3::text[], $4::text[], $5::text[]) AS x(ts, name, artist, id)
		WHERE h.user_id = $1 AND h.format = 'privacy' AND h.ts = x.ts AND h.track_name = x.name
			AND h.artist_name = x.artist AND h.track_id IS NULL`, userID, ts, names, artists, ids)
	return err
}

package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"yourspotify-extended/internal/auth"
	"yourspotify-extended/internal/config"
	"yourspotify-extended/internal/db"
)

// compare calls every stats/catalog route on the original your_spotify
// (reference) and on this server with the same parameters, normalizes and
// diffs the JSON answers and prints a summary per route. Differences caused
// by deliberate bug fixes are reported as EXPECTED and do not fail the run.
//
//	app compare --ref http://localhost:18080/api --own http://localhost:8080/api --user <id>
//	    [--mongo mongodb://localhost:27018/your_spotify] [--end 2026-12-04T05:00:00Z]
//
// The reference is authenticated with a JWT signed with privatedatas.jwtPrivateKey
// (read from Mongo, read-only), this server with a session inserted into
// PostgreSQL (DATABASE_URL, SESSION_KEY) and deleted at the end. metricUsed
// and timezone are switched on both sides via POST /settings and restored.
func compare(ctx context.Context, cfg *config.Config, log *slog.Logger, args []string) error {
	fs := flag.NewFlagSet("compare", flag.ContinueOnError)
	refURL := fs.String("ref", "http://localhost:18080/api", "API base URL of the original your_spotify")
	ownURL := fs.String("own", "http://localhost:8080/api", "API base URL of this server")
	userID := fs.String("user", "", "user id (same on both sides)")
	mongoURI := fs.String("mongo", "mongodb://localhost:27018/your_spotify", "MongoDB of the reference (read-only, for the JWT key)")
	endStr := fs.String("end", "2026-12-04T05:00:00Z", "fixed end of all intervals (RFC 3339)")
	only := fs.String("only", "", "only routes containing this text")
	maxDiffs := fs.Int("diffs", 5, "differences printed per failing case")
	verbose := fs.Bool("v", false, "print every case")
	dump := fs.String("dump", "", "directory to write both answers of failing cases to")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *userID == "" {
		return errors.New("--user is required")
	}
	end, err := time.Parse(time.RFC3339, *endStr)
	if err != nil {
		return fmt.Errorf("--end: %w", err)
	}
	if cfg.DatabaseURL == "" || len(cfg.SessionKey) < 32 {
		return errors.New("DATABASE_URL and SESSION_KEY (same as the server) are required")
	}

	key, err := readJWTKey(ctx, *mongoURI)
	if err != nil {
		return fmt.Errorf("read JWT key from Mongo: %w", err)
	}
	now := time.Now()
	ref := newSide("ref", *refURL, &http.Cookie{Name: "token", Value: signHS256(key, map[string]any{
		"userId": *userID, "iat": now.Unix(), "exp": now.Add(12 * time.Hour).Unix()})})

	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	token := auth.RandomToken(32)
	hash := auth.HashToken(cfg.SessionKey, token)
	if _, err := pool.Exec(ctx, `INSERT INTO sessions (token_hash, user_id, expires_at) VALUES ($1, $2, $3)`,
		hash, *userID, now.Add(12*time.Hour)); err != nil {
		return fmt.Errorf("create session: %w", err)
	}
	defer func() {
		if _, err := pool.Exec(context.Background(), `DELETE FROM sessions WHERE token_hash = $1`, hash); err != nil {
			log.Warn("delete compare session", "err", err)
		}
	}()
	own := newSide("own", *ownURL, &http.Cookie{Name: auth.SessionCookie, Value: token})

	// Original settings of both sides, restored at the end.
	type settings struct {
		MetricUsed string  `json:"metricUsed"`
		Timezone   *string `json:"timezone"`
	}
	var refOrig, ownOrig settings
	for _, s := range []struct {
		side *side
		dst  *settings
	}{{ref, &refOrig}, {own, &ownOrig}} {
		var me struct {
			Status bool `json:"status"`
			User   struct {
				ID       string   `json:"_id"`
				Settings settings `json:"settings"`
			} `json:"user"`
		}
		if err := s.side.getJSON(ctx, "/me", nil, &me); err != nil {
			return err
		}
		if !me.Status || me.User.ID != *userID {
			return fmt.Errorf("%s: not logged in as %s (got %q)", s.side.name, *userID, me.User.ID)
		}
		*s.dst = me.User.Settings
	}
	restore := func() {
		for _, s := range []struct {
			side *side
			orig settings
		}{{ref, refOrig}, {own, ownOrig}} {
			body := map[string]any{"metricUsed": s.orig.MetricUsed, "timezone": s.orig.Timezone}
			if err := s.side.post(context.Background(), "/settings", body); err != nil {
				log.Error("restore settings", "side", s.side.name, "err", err)
			}
		}
	}
	defer restore()

	c := &comparer{ref: ref, own: own, end: end, only: *only, maxDiffs: *maxDiffs, verbose: *verbose,
		results: map[string]*routeResult{}, userID: *userID, dump: *dump}
	if err := c.discover(ctx, pool); err != nil {
		return err
	}

	ny := "America/New_York"
	for _, tz := range []*string{nil, &ny} {
		for _, metric := range []string{"number", "duration"} {
			body := map[string]any{"metricUsed": metric, "timezone": tz}
			if err := ref.post(ctx, "/settings", body); err != nil {
				return err
			}
			if err := own.post(ctx, "/settings", body); err != nil {
				return err
			}
			tzName := "default"
			if tz != nil {
				tzName = *tz
			}
			c.run(ctx, c.cases(tz == nil, metric == "number"), "tz="+tzName+" metric="+metric)
		}
	}
	if failed := c.summary(os.Stdout); failed > 0 {
		return fmt.Errorf("%d route(s) with unexplained differences", failed)
	}
	return nil
}

// ---------- reference auth ----------

func readJWTKey(ctx context.Context, uri string) (string, error) {
	u, err := url.Parse(uri)
	if err != nil {
		return "", err
	}
	dbName := strings.Trim(u.Path, "/")
	if dbName == "" {
		dbName = "your_spotify"
	}
	client, err := mongo.Connect(options.Client().ApplyURI(uri))
	if err != nil {
		return "", err
	}
	defer client.Disconnect(context.Background()) //nolint:errcheck
	var doc struct {
		Key string `bson:"jwtPrivateKey"`
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := client.Database(dbName).Collection("privatedatas").FindOne(ctx, bson.D{}).Decode(&doc); err != nil {
		return "", err
	}
	if doc.Key == "" {
		return "", errors.New("privatedatas.jwtPrivateKey is empty")
	}
	return doc.Key, nil
}

// signHS256 returns a JWT like jsonwebtoken.sign (the key string is the HMAC secret).
func signHS256(key string, claims map[string]any) string {
	enc := base64.RawURLEncoding
	header, _ := json.Marshal(map[string]string{"alg": "HS256", "typ": "JWT"})
	payload, _ := json.Marshal(claims)
	unsigned := enc.EncodeToString(header) + "." + enc.EncodeToString(payload)
	m := hmac.New(sha256.New, []byte(key))
	m.Write([]byte(unsigned))
	return unsigned + "." + enc.EncodeToString(m.Sum(nil))
}

// ---------- HTTP ----------

type side struct {
	name   string
	base   string
	cookie *http.Cookie
	client *http.Client
}

func newSide(name, base string, cookie *http.Cookie) *side {
	return &side{name: name, base: strings.TrimRight(base, "/"), cookie: cookie, client: &http.Client{Timeout: 5 * time.Minute}}
}

func (s *side) do(ctx context.Context, method, path string, q url.Values, body any) (int, []byte, error) {
	u := s.base + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, nil, err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, rd)
	if err != nil {
		return 0, nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.AddCookie(s.cookie)
	resp, err := s.client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	return resp.StatusCode, data, err
}

func (s *side) getJSON(ctx context.Context, path string, q url.Values, out any) error {
	status, data, err := s.do(ctx, http.MethodGet, path, q, nil)
	if err != nil {
		return fmt.Errorf("%s GET %s: %w", s.name, path, err)
	}
	if status != http.StatusOK {
		return fmt.Errorf("%s GET %s: status %d: %.200s", s.name, path, status, data)
	}
	return json.Unmarshal(data, out)
}

func (s *side) post(ctx context.Context, path string, body any) error {
	status, data, err := s.do(ctx, http.MethodPost, path, nil, body)
	if err != nil {
		return fmt.Errorf("%s POST %s: %w", s.name, path, err)
	}
	if status >= 300 {
		return fmt.Errorf("%s POST %s: status %d: %.200s", s.name, path, status, data)
	}
	return nil
}

// ---------- cases ----------

type compCase struct {
	route    string // summary key
	path     string // under the API base
	query    url.Values
	prep     func(any) any // route specific normalization (both sides)
	subset   bool          // own answer must be contained in the reference answer
	expected string        // differences are expected, reason
	// strict reduces both answers to the part that must still match when
	// expected is set (nil: everything may differ).
	strict func(any) any
	// refError: the reference fails with 500 (original bug), this server answers.
	refError string
}

type routeResult struct {
	cases, ok, diff, expected int
	reason                    string
	firstDiffs                []string
}

type comparer struct {
	ref, own *side
	end      time.Time
	only     string
	maxDiffs int
	verbose  bool
	userID   string
	dump     string
	dumped   int

	others        []string // other user ids (affinity)
	artists       []string // sample ids
	albums        []string
	tracks        []string
	neverAlbum    string // album the user never played (fix: NEVER_LISTENED)
	searchTerms   []string
	affinityOn    bool
	mu            sync.Mutex
	results       map[string]*routeResult
	routesInOrder []string
}

// Expected differences (deliberate fixes of your_spotify bugs).
const (
	expListenedTo = "listened_to returns the total of the range (original: count of the first day only)"
	expNeverAlbum = "album stats of a never played album return {code: NEVER_LISTENED} (original: empty stats)"
	expAffinity0  = "affinity with a user without plays in the range: percent 0 (original: division by zero, HTTP 500)"
	expRefVersion = "the reference container runs your_spotify v1.20.0, which reads the current track document " +
		"(artists, duration_ms) for feat_ratio and best_artists_per; upstream fdd81ef and this server use the values " +
		"stored with each play. Buckets and play counts are still compared strictly"
)

// discover reads sample ids from the reference (top lists all-time), the
// other users and an album the user never played (from PostgreSQL).
func (c *comparer) discover(ctx context.Context, q db.Querier) error {
	all := url.Values{"start": {"1970-01-01T00:00:00.000Z"}, "end": {iso(c.end)}, "nb": {"30"}}
	pick := func(kind, field string) ([]string, []string, error) {
		var items []map[string]any
		if err := c.ref.getJSON(ctx, "/spotify/top/"+kind, all, &items); err != nil {
			return nil, nil, err
		}
		var ids, names []string
		for _, i := range []int{0, 1, 2, 10, 29} {
			if i < len(items) {
				if doc, ok := items[i][field].(map[string]any); ok {
					ids = append(ids, fmt.Sprint(doc["id"]))
					names = append(names, fmt.Sprint(doc["name"]))
				}
			}
		}
		return ids, names, nil
	}
	var err error
	var artistNames, trackNames []string
	if c.artists, artistNames, err = pick("artists", "artist"); err != nil {
		return err
	}
	if c.albums, _, err = pick("albums", "album"); err != nil {
		return err
	}
	if c.tracks, trackNames, err = pick("songs", "track"); err != nil {
		return err
	}
	for i, n := range append(artistNames[:min(3, len(artistNames))], trackNames[:min(2, len(trackNames))]...) {
		r := []rune(strings.ToLower(n))
		l := 4
		if i >= 3 {
			l = 6
		}
		if len(r) >= 3 {
			c.searchTerms = append(c.searchTerms, string(r[:min(l, len(r))]))
		}
	}
	var accounts []struct {
		ID string `json:"id"`
	}
	if err := c.ref.getJSON(ctx, "/accounts", nil, &accounts); err != nil {
		return err
	}
	for _, a := range accounts {
		if a.ID != c.userID {
			c.others = append(c.others, a.ID)
		}
	}
	var prefs struct {
		AllowAffinity bool `json:"allowAffinity"`
	}
	if err := c.ref.getJSON(ctx, "/global/preferences", nil, &prefs); err != nil {
		return err
	}
	c.affinityOn = prefs.AllowAffinity
	err = q.QueryRow(ctx, `SELECT a.id FROM albums a WHERE NOT EXISTS
		(SELECT 1 FROM plays p WHERE p.user_id = $1 AND p.album_id = a.id)
		AND NOT EXISTS (SELECT 1 FROM tracks t JOIN plays p ON p.track_id = t.id WHERE t.album_id = a.id AND p.user_id = $1)
		ORDER BY a.id LIMIT 1`, c.userID).Scan(&c.neverAlbum)
	if err != nil {
		c.neverAlbum = ""
	}
	return nil
}

func iso(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000Z") }

type interval struct {
	name       string
	start      time.Time
	split      string // time split the web UI uses for this interval
	extraSplit []string
}

// cases builds the matrix for one settings combination. defaultTZ: run the
// timezone independent routes; numberMetric: run the metric independent routes.
func (c *comparer) cases(defaultTZ, numberMetric bool) []compCase {
	e := c.end
	intervals := []interval{
		{"day", e.Add(-24 * time.Hour), "hour", []string{"all"}},
		{"week", e.Add(-7 * 24 * time.Hour), "day", []string{"all"}},
		{"month", e.AddDate(0, -1, 0), "day", []string{"all", "week"}},
		{"year", e.AddDate(-1, 0, 0), "month", []string{"all", "week"}},
		{"all", time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC), "year", []string{"all", "month"}},
	}
	var out []compCase
	add := func(cc compCase) {
		if c.only == "" || strings.Contains(cc.route, c.only) {
			out = append(out, cc)
		}
	}
	rng := func(iv interval) url.Values {
		return url.Values{"start": {iso(iv.start)}, "end": {iso(e)}}
	}
	with := func(q url.Values, kv ...string) url.Values {
		n := url.Values{}
		for k, v := range q {
			n[k] = append([]string(nil), v...)
		}
		for i := 0; i+1 < len(kv); i += 2 {
			n.Add(kv[i], kv[i+1])
		}
		return n
	}
	splitRoutesMetric := []string{"most_listened_artist", "best_artists_per"}
	splitRoutes := []string{"most_listened", "songs_per", "time_per", "album_date_ratio", "feat_ratio", "different_artists_per"}

	for _, iv := range intervals {
		splits := append([]string{iv.split}, iv.extraSplit...)
		for _, split := range splits {
			for _, r := range splitRoutesMetric {
				cc := compCase{route: "spotify/" + r, path: "/spotify/" + r, query: with(rng(iv), "timeSplit", split)}
				if r == "best_artists_per" {
					cc.expected, cc.strict = expRefVersion, bucketSizes("artists")
				}
				add(cc)
			}
			if numberMetric {
				for _, r := range splitRoutes {
					cc := compCase{route: "spotify/" + r, path: "/spotify/" + r, query: with(rng(iv), "timeSplit", split)}
					if r == "feat_ratio" {
						cc.expected, cc.strict = expRefVersion, keepFields("_id", "count")
					}
					add(cc)
				}
			}
		}
		add(compCase{route: "spotify/time_per_hour_of_day", path: "/spotify/time_per_hour_of_day", query: rng(iv)})
		if defaultTZ {
			for _, kind := range []string{"songs", "artists", "albums"} {
				add(compCase{route: "spotify/top/" + kind, path: "/spotify/top/" + kind, query: with(rng(iv), "nb", "30")})
				if iv.name == "all" || iv.name == "year" {
					add(compCase{route: "spotify/top/" + kind, path: "/spotify/top/" + kind, query: with(rng(iv), "nb", "20", "offset", "20")})
				}
			}
		}
		if numberMetric {
			for _, kind := range []string{"songs", "albums", "artists"} {
				add(compCase{route: "spotify/top/hour-repartition/" + kind, path: "/spotify/top/hour-repartition/" + kind,
					query: rng(iv), prep: prepHourRepartition})
			}
		}
		if numberMetric && defaultTZ {
			add(compCase{route: "spotify/listened_to", path: "/spotify/listened_to", query: rng(iv), expected: expListenedTo})
			add(compCase{route: "spotify/top/sessions", path: "/spotify/top/sessions", query: rng(iv), prep: prepSessions})
			if iv.name == "month" {
				add(compCase{route: "spotify/gethistory", path: "/spotify/gethistory",
					query: with(rng(iv), "number", "20", "offset", "0"), prep: prepHistory})
			}
			if c.affinityOn && (iv.name == "year" || iv.name == "all" || iv.name == "month") {
				groups := [][]string{}
				for _, o := range c.others {
					groups = append(groups, []string{o})
				}
				if len(c.others) > 1 {
					groups = append(groups, c.others)
				}
				for _, g := range groups {
					for _, mode := range []string{"average", "minima"} {
						for _, kind := range []string{"songs", "albums", "artists"} {
							q := with(rng(iv), "mode", mode)
							for _, id := range g {
								q.Add("otherIds[]", id)
							}
							add(compCase{route: "spotify/collaborative/top/" + kind, path: "/spotify/collaborative/top/" + kind,
								query: q, prep: prepCollaborative(mode), refError: expAffinity0})
						}
					}
				}
			}
		}
	}

	if numberMetric && defaultTZ {
		for _, off := range []string{"0", "40"} {
			add(compCase{route: "spotify/gethistory", path: "/spotify/gethistory",
				query: url.Values{"number": {"20"}, "offset": {off}}, prep: prepHistory})
		}
	}
	// Catalog pages: stats depend on the timezone (bestPeriod, dayRepartition).
	if numberMetric {
		for _, k := range []struct {
			name string
			ids  []string
		}{{"artist", c.artists}, {"album", c.albums}, {"track", c.tracks}} {
			for _, id := range k.ids {
				add(compCase{route: k.name + "/:id/stats", path: "/" + k.name + "/" + id + "/stats", prep: prepItemStats})
				if defaultTZ {
					add(compCase{route: k.name + "/:ids", path: "/" + k.name + "/" + id, prep: sortByID})
					add(compCase{route: k.name + "/:id/rank", path: "/" + k.name + "/" + id + "/rank"})
				}
			}
			if defaultTZ && len(k.ids) > 1 {
				add(compCase{route: k.name + "/:ids", path: "/" + k.name + "/" + strings.Join(k.ids, ","), prep: sortByID})
			}
		}
		if defaultTZ && c.neverAlbum != "" {
			add(compCase{route: "album/:id/stats", path: "/album/" + c.neverAlbum + "/stats", expected: expNeverAlbum})
		}
		if defaultTZ {
			for _, term := range c.searchTerms {
				add(compCase{route: "search/:query", path: "/search/" + url.PathEscape(term), subset: true})
				add(compCase{route: "artist/search/:query", path: "/artist/search/" + url.PathEscape(term), subset: true})
			}
		}
	}
	return out
}

// run executes the cases (4 at a time, both sides in parallel).
func (c *comparer) run(ctx context.Context, cases []compCase, label string) {
	fmt.Fprintf(os.Stderr, "== %s: %d cases\n", label, len(cases))
	sem := make(chan struct{}, 4)
	var wg sync.WaitGroup
	for _, cc := range cases {
		wg.Add(1)
		sem <- struct{}{}
		go func(cc compCase) {
			defer wg.Done()
			defer func() { <-sem }()
			c.runCase(ctx, cc, label)
		}(cc)
	}
	wg.Wait()
}

type answer struct {
	status int
	value  any
	raw    []byte
	err    error
}

func (c *comparer) fetch(ctx context.Context, s *side, cc compCase) answer {
	status, data, err := s.do(ctx, http.MethodGet, cc.path, cc.query, nil)
	a := answer{status: status, raw: data, err: err}
	if err == nil && len(bytes.TrimSpace(data)) > 0 {
		if jerr := json.Unmarshal(data, &a.value); jerr != nil {
			a.value = string(data)
		}
	}
	return a
}

func (c *comparer) runCase(ctx context.Context, cc compCase, label string) {
	var ra, oa answer
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); ra = c.fetch(ctx, c.ref, cc) }()
	go func() { defer wg.Done(); oa = c.fetch(ctx, c.own, cc) }()
	wg.Wait()

	var diffs []string
	expected := cc.expected
	switch {
	case ra.err != nil || oa.err != nil:
		diffs = append(diffs, fmt.Sprintf("request failed: ref=%v own=%v", ra.err, oa.err))
	case cc.refError != "" && ra.status == http.StatusInternalServerError && oa.status == http.StatusOK:
		diffs = append(diffs, "reference failed with 500")
		expected = cc.refError
	case ra.status != oa.status:
		diffs = append(diffs, fmt.Sprintf("status: ref=%d own=%d (own body %.200s)", ra.status, oa.status, oa.raw))
	default:
		rv, ov := normalize(ra.value), normalize(oa.value)
		if cc.prep != nil {
			rv, ov = cc.prep(rv), cc.prep(ov)
		}
		if cc.subset {
			subsetDiff(rv, ov, &diffs, c.maxDiffs)
		} else {
			diffJSON("$", rv, ov, &diffs, c.maxDiffs)
		}
		if len(diffs) > 0 && expected != "" && cc.strict != nil {
			var strictDiffs []string
			diffJSON("$", cc.strict(rv), cc.strict(ov), &strictDiffs, c.maxDiffs)
			if len(strictDiffs) > 0 {
				diffs, expected = strictDiffs, ""
			}
		}
	}

	desc := fmt.Sprintf("[%s] GET %s?%s", label, cc.path, cc.query.Encode())
	c.mu.Lock()
	defer c.mu.Unlock()
	res := c.results[cc.route]
	if res == nil {
		res = &routeResult{}
		c.results[cc.route] = res
		c.routesInOrder = append(c.routesInOrder, cc.route)
	}
	res.cases++
	switch {
	case len(diffs) == 0:
		res.ok++
		if c.verbose {
			fmt.Fprintf(os.Stderr, "OK   %s\n", desc)
		}
	case expected != "":
		res.expected++
		res.reason = expected
		if c.verbose {
			fmt.Fprintf(os.Stderr, "EXP  %s: %s\n", desc, diffs[0])
		}
	default:
		res.diff++
		if c.dump != "" {
			c.dumped++
			for name, data := range map[string][]byte{"ref": ra.raw, "own": oa.raw} {
				f := fmt.Sprintf("%s/%03d-%s.json", c.dump, c.dumped, name)
				if err := os.WriteFile(f, data, 0o644); err == nil && name == "ref" {
					desc += "\n        answers: " + strings.TrimSuffix(f, "-ref.json") + "-{ref,own}.json"
				}
			}
		}
		if len(res.firstDiffs) < 3 {
			res.firstDiffs = append(res.firstDiffs, desc+"\n        "+strings.Join(diffs, "\n        "))
		}
		if c.verbose {
			fmt.Fprintf(os.Stderr, "DIFF %s\n        %s\n", desc, strings.Join(diffs, "\n        "))
		}
	}
}

// summary prints one line per route and returns the number of failing routes.
func (c *comparer) summary(w io.Writer) int {
	routes := append([]string(nil), c.routesInOrder...)
	sort.Strings(routes)
	failed := 0
	fmt.Fprintln(w, "\n==== compare summary ====")
	for _, r := range routes {
		res := c.results[r]
		switch {
		case res.diff > 0:
			failed++
			fmt.Fprintf(w, "DIFF      %-40s %d/%d cases differ\n", r, res.diff, res.cases)
			for _, d := range res.firstDiffs {
				fmt.Fprintf(w, "    %s\n", d)
			}
		case res.expected > 0:
			fmt.Fprintf(w, "EXPECTED  %-40s %d/%d cases differ as expected: %s\n", r, res.expected, res.cases, res.reason)
		default:
			fmt.Fprintf(w, "OK        %-40s %d cases\n", r, res.cases)
		}
	}
	fmt.Fprintln(w, "\nDocumented differences (not counted as failures):")
	for _, d := range documentedDifferences {
		fmt.Fprintln(w, "  - "+d)
	}
	return failed
}

// documentedDifferences explains every normalization and expected difference.
var documentedDifferences = []string{
	expListenedTo,
	expNeverAlbum,
	expAffinity0,
	expRefVersion,
	"search, artist/search: only items the user played, at most 20 per type, ILIKE substring (original: regex over the whole DB); checked as subset of the reference answer",
	"document _id (Mongo ObjectIds), __v and fields not stored by this server (available_markets, popularity, followers, label, total_tracks) are ignored; external_ids/copyrights only compared when both sides have them",
	"lists sorted by a count without a tie breaker in the original (hour-repartition items, artist/album stats lists, bestPeriod, sessions, affinity, history) are compared tie-insensitively; the last tie group of a truncated list is ignored",
	"$first/$last without sort in the original (bestPeriod[].artist): this server uses the latest play of the month; only the bucket fields are compared",
	"full_artists and trackIds are compared as sets; /artist|album|track/:ids results are compared sorted by id",
}

// ---------- normalization and diff ----------

var (
	objectIDRe = regexp.MustCompile(`^[0-9a-f]{24}$`)
	dropKeys   = map[string]bool{"__v": true, "available_markets": true, "popularity": true, "followers": true,
		"label": true, "total_tracks": true}
	ifBothKeys = map[string]bool{"external_ids": true, "copyrights": true}
)

// normalize drops ignored keys and Mongo ObjectId _ids and sorts set-like arrays.
func normalize(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			if dropKeys[k] {
				continue
			}
			if k == "_id" {
				if s, ok := val.(string); ok && objectIDRe.MatchString(s) {
					continue
				}
			}
			val = normalize(val)
			switch k {
			case "trackIds":
				val = sortCanonical(val)
			case "full_artists":
				val = sortByID(val)
			}
			out[k] = val
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = normalize(e)
		}
		return out
	}
	return v
}

func canonical(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func sortCanonical(v any) any {
	arr, ok := v.([]any)
	if !ok {
		return v
	}
	out := append([]any(nil), arr...)
	sort.SliceStable(out, func(i, j int) bool { return canonical(out[i]) < canonical(out[j]) })
	return out
}

func sortByID(v any) any {
	arr, ok := v.([]any)
	if !ok {
		return v
	}
	out := append([]any(nil), arr...)
	sort.SliceStable(out, func(i, j int) bool { return fmt.Sprint(field(out[i], "id")) < fmt.Sprint(field(out[j], "id")) })
	return out
}

func field(v any, path ...string) any {
	for _, p := range path {
		m, ok := v.(map[string]any)
		if !ok {
			return nil
		}
		v = m[p]
	}
	return v
}

// tieSort orders runs of equal keys canonically. When the list is
// truncated (limit > 0 and len == limit), the last run is dropped because
// the original may have cut it differently.
func tieSort(v any, key func(any) string, limit int) any { return tieSortSlack(v, key, limit, 0) }

// tieSortSlack is tieSort for lists where up to slack entries can be
// removed after the limit (Mongo $unwind of a missing document).
func tieSortSlack(v any, key func(any) string, limit, slack int) any {
	arr, ok := v.([]any)
	if !ok {
		return v
	}
	out := append([]any(nil), arr...)
	for i := 0; i < len(out); {
		j := i
		for j < len(out) && key(out[j]) == key(out[i]) {
			j++
		}
		run := out[i:j]
		sort.SliceStable(run, func(a, b int) bool { return canonical(run[a]) < canonical(run[b]) })
		if j == len(out) && limit > 0 && len(out) >= limit-slack {
			out = out[:i]
			break
		}
		i = j
	}
	return out
}

func keyOf(path ...string) func(any) string {
	return func(v any) string { return canonical(field(v, path...)) }
}

func prepHourRepartition(v any) any {
	arr, ok := v.([]any)
	if !ok {
		return v
	}
	for _, h := range arr {
		m, ok := h.(map[string]any)
		if !ok {
			continue
		}
		m["items"] = tieSort(m["items"], keyOf("total"), 20)
		keep := map[string]bool{}
		for _, it := range asArray(m["items"]) {
			keep[fmt.Sprint(field(it, "itemId"))] = true
		}
		if full, ok := m["full_items"].(map[string]any); ok {
			for k := range full {
				if !keep[k] {
					delete(full, k)
				}
			}
		}
	}
	return v
}

func asArray(v any) []any {
	a, _ := v.([]any)
	return a
}

func prepSessions(v any) any { return tieSort(v, keyOf("sessionLength"), 5) }

func prepHistory(v any) any { return tieSort(v, keyOf("played_at"), 0) }

func prepCollaborative(mode string) func(any) any {
	k := "minima"
	if mode == "average" {
		k = "average_percents"
	}
	return func(v any) any {
		return tieSortSlack(v, func(x any) string {
			f, _ := field(x, k).(float64)
			return fmt.Sprintf("%.9g", f)
		}, 50, 5)
	}
}

func prepItemStats(v any) any {
	m, ok := v.(map[string]any)
	if !ok {
		return v
	}
	if x, ok := m["mostListened"]; ok {
		m["mostListened"] = tieSort(x, keyOf("count"), 10)
	}
	if x, ok := m["albumMostListened"]; ok {
		m["albumMostListened"] = tieSort(x, keyOf("count"), 10)
	}
	if x, ok := m["artists"]; ok {
		m["artists"] = sortByID(x) // album stats: getArtists returns the natural order of Mongo
	}
	if x, ok := m["tracks"]; ok {
		m["tracks"] = tieSort(x, keyOf("count"), 0)
	}
	if x, ok := m["bestPeriod"]; ok {
		bp := asArray(x)
		for _, p := range bp {
			if pm, ok := p.(map[string]any); ok {
				delete(pm, "artist") // $last without sort: arbitrary play of the month
			}
		}
		m["bestPeriod"] = tieSort(bp, keyOf("count"), 2)
	}
	return m
}

// keepFields reduces every element of an array to the given keys.
func keepFields(keys ...string) func(any) any {
	return func(v any) any {
		var out []any
		for _, e := range asArray(v) {
			m := map[string]any{}
			for _, k := range keys {
				m[k] = field(e, k)
			}
			out = append(out, m)
		}
		return out
	}
}

// bucketSizes reduces every bucket to its _id and the length of an array field.
func bucketSizes(key string) func(any) any {
	return func(v any) any {
		var out []any
		for _, e := range asArray(v) {
			out = append(out, map[string]any{"_id": field(e, "_id"), key: float64(len(asArray(field(e, key))))})
		}
		return out
	}
}

func short(v any) string {
	s := canonical(v)
	if len(s) > 160 {
		s = s[:160] + "..."
	}
	return s
}

func floatEq(a, b float64) bool {
	if a == b {
		return true
	}
	return math.Abs(a-b) <= 1e-9*math.Max(math.Abs(a), math.Abs(b))
}

// diffJSON appends the differences between ref (a) and own (b).
func diffJSON(path string, a, b any, out *[]string, max int) {
	if len(*out) >= max {
		return
	}
	switch x := a.(type) {
	case map[string]any:
		y, ok := b.(map[string]any)
		if !ok {
			*out = append(*out, fmt.Sprintf("%s: ref=%s own=%s", path, short(a), short(b)))
			return
		}
		keys := map[string]bool{}
		for k := range x {
			keys[k] = true
		}
		for k := range y {
			keys[k] = true
		}
		sorted := make([]string, 0, len(keys))
		for k := range keys {
			sorted = append(sorted, k)
		}
		sort.Strings(sorted)
		for _, k := range sorted {
			av, aok := x[k]
			bv, bok := y[k]
			switch {
			case aok && bok:
				diffJSON(path+"."+k, av, bv, out, max)
			case ifBothKeys[k]:
			case aok:
				*out = append(*out, fmt.Sprintf("%s.%s: missing in own (ref=%s)", path, k, short(av)))
			default:
				*out = append(*out, fmt.Sprintf("%s.%s: missing in ref (own=%s)", path, k, short(bv)))
			}
			if len(*out) >= max {
				return
			}
		}
	case []any:
		y, ok := b.([]any)
		if !ok {
			*out = append(*out, fmt.Sprintf("%s: ref=%s own=%s", path, short(a), short(b)))
			return
		}
		if len(x) != len(y) {
			*out = append(*out, fmt.Sprintf("%s: length ref=%d own=%d", path, len(x), len(y)))
		}
		for i := 0; i < len(x) && i < len(y); i++ {
			diffJSON(fmt.Sprintf("%s[%d]", path, i), x[i], y[i], out, max)
			if len(*out) >= max {
				return
			}
		}
	case float64:
		y, ok := b.(float64)
		if !ok || !floatEq(x, y) {
			*out = append(*out, fmt.Sprintf("%s: ref=%s own=%s", path, short(a), short(b)))
		}
	default:
		if canonical(a) != canonical(b) {
			*out = append(*out, fmt.Sprintf("%s: ref=%s own=%s", path, short(a), short(b)))
		}
	}
}

// subsetDiff checks that every document of own (array, or object of arrays)
// exists with the same content in ref (matched by id).
func subsetDiff(ref, own any, out *[]string, max int) {
	check := func(path string, r, o any) {
		byID := map[string]any{}
		for _, x := range asArray(r) {
			byID[fmt.Sprint(field(x, "id"))] = x
		}
		if _, ok := o.([]any); !ok {
			*out = append(*out, fmt.Sprintf("%s: own is not an array: %s", path, short(o)))
			return
		}
		for i, x := range asArray(o) {
			id := fmt.Sprint(field(x, "id"))
			rx, ok := byID[id]
			if !ok {
				*out = append(*out, fmt.Sprintf("%s[%d]: id %s not in the reference answer", path, i, id))
				continue
			}
			diffJSON(fmt.Sprintf("%s[%s]", path, id), rx, x, out, max)
			if len(*out) >= max {
				return
			}
		}
	}
	if m, ok := own.(map[string]any); ok {
		rm, _ := ref.(map[string]any)
		for _, k := range []string{"artists", "tracks", "albums"} {
			check("$."+k, rm[k], m[k])
		}
		return
	}
	check("$", ref, own)
}

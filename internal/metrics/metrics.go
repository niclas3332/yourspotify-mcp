// Package metrics defines the Prometheus metrics and the /metrics handler
// (protected with a bearer token).
package metrics

import (
	"crypto/subtle"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Registry holds all app metrics (own registry, no global state).
var Registry = prometheus.NewRegistry()

var (
	HTTPRequests = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "yourspotify_http_requests_total", Help: "HTTP requests by route pattern, method and status.",
	}, []string{"route", "method", "status"})
	HTTPDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name: "yourspotify_http_request_duration_seconds", Help: "HTTP request duration by route pattern.",
		Buckets: []float64{.005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10},
	}, []string{"route", "method"})

	MCPToolCalls = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "yourspotify_mcp_tool_calls_total", Help: "MCP tool calls by tool and result (ok, error).",
	}, []string{"tool", "result"})
	MCPToolDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name: "yourspotify_mcp_tool_duration_seconds", Help: "MCP tool call duration.",
		Buckets: []float64{.01, .05, .1, .25, .5, 1, 2.5, 5, 10, 30},
	}, []string{"tool"})

	SpotifyRequests = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "yourspotify_spotify_requests_total", Help: "Spotify API requests by endpoint and status (0 = network error).",
	}, []string{"endpoint", "status"})
	SpotifyDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name: "yourspotify_spotify_request_duration_seconds", Help: "Spotify API request duration.",
		Buckets: []float64{.05, .1, .25, .5, 1, 2.5, 5, 10},
	}, []string{"endpoint"})

	TrackerPlays = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "yourspotify_tracker_plays_total", Help: "New plays stored by the recently-played tracker.",
	}, []string{"user"})
	TrackerRuns = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "yourspotify_tracker_runs_total", Help: "Tracker runs per user and result (ok, error, no_token).",
	}, []string{"user", "result"})
	TrackerLastSuccess = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "yourspotify_tracker_last_success_timestamp_seconds", Help: "Unix time of the last successful recently-played fetch.",
	}, []string{"user"})
	CatalogFetched = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "yourspotify_catalog_fetched_total", Help: "Tracks, albums and artists fetched from Spotify.",
	}, []string{"kind"})

	SkipEvents = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "yourspotify_skip_tracker_events_total", Help: "Playback events recorded by the skip tracker (skipped = true/false).",
	}, []string{"user", "skipped"})

	Imports = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "yourspotify_imports_total", Help: "Data export imports by type and status.",
	}, []string{"type", "status"})

	OAuthTokens = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "yourspotify_oauth_tokens_issued_total", Help: "OAuth tokens issued to MCP clients by grant type.",
	}, []string{"grant_type"})
	Logins = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "yourspotify_logins_total", Help: "Spotify logins by result.",
	}, []string{"result"})
)

func init() {
	Registry.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
		HTTPRequests, HTTPDuration, MCPToolCalls, MCPToolDuration, SpotifyRequests, SpotifyDuration,
		TrackerPlays, TrackerRuns, TrackerLastSuccess, CatalogFetched, SkipEvents, Imports, OAuthTokens, Logins,
	)
}

// RegisterPool exports pgx pool statistics.
func RegisterPool(pool *pgxpool.Pool) {
	Registry.MustRegister(&poolCollector{pool: pool})
}

var (
	poolAcquired = prometheus.NewDesc("yourspotify_db_pool_acquired_conns", "Connections in use.", nil, nil)
	poolIdle     = prometheus.NewDesc("yourspotify_db_pool_idle_conns", "Idle connections.", nil, nil)
	poolTotal    = prometheus.NewDesc("yourspotify_db_pool_total_conns", "Total connections.", nil, nil)
	poolMax      = prometheus.NewDesc("yourspotify_db_pool_max_conns", "Maximum connections.", nil, nil)
	poolWait     = prometheus.NewDesc("yourspotify_db_pool_empty_acquire_total", "Acquires that had to wait for a connection.", nil, nil)
)

type poolCollector struct{ pool *pgxpool.Pool }

func (c *poolCollector) Describe(ch chan<- *prometheus.Desc) {
	ch <- poolAcquired
	ch <- poolIdle
	ch <- poolTotal
	ch <- poolMax
	ch <- poolWait
}

func (c *poolCollector) Collect(ch chan<- prometheus.Metric) {
	s := c.pool.Stat()
	ch <- prometheus.MustNewConstMetric(poolAcquired, prometheus.GaugeValue, float64(s.AcquiredConns()))
	ch <- prometheus.MustNewConstMetric(poolIdle, prometheus.GaugeValue, float64(s.IdleConns()))
	ch <- prometheus.MustNewConstMetric(poolTotal, prometheus.GaugeValue, float64(s.TotalConns()))
	ch <- prometheus.MustNewConstMetric(poolMax, prometheus.GaugeValue, float64(s.MaxConns()))
	ch <- prometheus.MustNewConstMetric(poolWait, prometheus.CounterValue, float64(s.EmptyAcquireCount()))
}

// ObserveSpotify is the spotify.Observer that feeds the Spotify metrics.
func ObserveSpotify(endpoint string, status int, d time.Duration) {
	SpotifyRequests.WithLabelValues(endpoint, strconv.Itoa(status)).Inc()
	SpotifyDuration.WithLabelValues(endpoint).Observe(d.Seconds())
}

// Handler serves /metrics. Without token configured it answers 404; a wrong
// or missing bearer token gets 401.
func Handler(token string) http.Handler {
	h := promhttp.HandlerFor(Registry, promhttp.HandlerOpts{})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if token == "" {
			http.NotFound(w, r)
			return
		}
		got := r.Header.Get("Authorization")
		want := "Bearer " + token
		if subtle.ConstantTimeCompare([]byte(got), []byte(want)) != 1 {
			w.Header().Set("WWW-Authenticate", `Bearer realm="metrics"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		h.ServeHTTP(w, r)
	})
}

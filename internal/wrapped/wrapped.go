// Package wrapped stores "Wrapped" pages: small static websites (index.html
// plus scripts, styles, SVGs, images, fonts) that an AI client uploads with
// the MCP tool save_wrapped, or the user uploads as a ZIP file.
//
// The pages run untrusted HTML/JS. They are therefore only served with a
// Content-Security-Policy "sandbox" (opaque origin: no access to cookies,
// storage or the API of the app), under URLs that carry a signed view token
// (see ViewToken). Sharing uses a separate random share token (/w/<token>).
package wrapped

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"yourspotify-extended/internal/auth"
	"yourspotify-extended/internal/db"
)

// Limits of one Wrapped.
const (
	MaxFiles      = 200
	MaxTotalBytes = 15 << 20 // all files together, unpacked
	MaxPathLen    = 200
	MaxTitleLen   = 120
	MaxSummaryLen = 500
	MaxCoverLen   = 1000

	// ViewTTL is how long a view token (URL of the sandboxed content) is valid.
	ViewTTL = 24 * time.Hour

	// Index is the entry file every Wrapped must have.
	Index = "index.html"
)

// ErrNotFound is returned for unknown ids or ids of another user.
var ErrNotFound = errors.New("wrapped not found")

// InputError is a validation error; its message is shown to the user or the AI.
type InputError struct{ Msg string }

func (e *InputError) Error() string { return e.Msg }

func inputErrorf(format string, args ...any) error {
	return &InputError{Msg: fmt.Sprintf(format, args...)}
}

// Service stores and loads Wrapped pages.
type Service struct {
	pool    *pgxpool.Pool
	key     []byte
	baseURL string
}

// New creates the service. key signs the view tokens (SESSION_KEY), baseURL
// is the public URL of the app (for share links).
func New(pool *pgxpool.Pool, key, baseURL string) *Service {
	return &Service{pool: pool, key: []byte(key), baseURL: strings.TrimRight(baseURL, "/")}
}

// File is one file of a Wrapped.
type File struct {
	Path        string
	ContentType string
	Data        []byte
}

// Meta are the describing fields of a Wrapped. Empty values keep the stored
// value on update (Title is required on create).
type Meta struct {
	Title      string
	Summary    string
	PeriodFrom string // YYYY-MM-DD
	PeriodTo   string // YYYY-MM-DD
	CoverURL   string // https URL
	CreatedBy  string
}

// Wrapped is the stored entry as shown to its owner.
type Wrapped struct {
	ID         string    `json:"id"`
	Title      string    `json:"title"`
	Summary    string    `json:"summary"`
	PeriodFrom *string   `json:"periodFrom"`
	PeriodTo   *string   `json:"periodTo"`
	CoverURL   string    `json:"coverUrl"`
	CreatedBy  string    `json:"createdBy"`
	Shared     bool      `json:"shared"`
	ShareURL   string    `json:"shareUrl,omitempty"`
	FileCount  int       `json:"fileCount"`
	SizeBytes  int64     `json:"sizeBytes"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
	shareToken *string
}

// FileInfo describes a stored file without its content.
type FileInfo struct {
	Path        string `json:"path"`
	ContentType string `json:"contentType"`
	Size        int64  `json:"size"`
}

const columns = `id, title, summary, to_char(period_from, 'YYYY-MM-DD'), to_char(period_to, 'YYYY-MM-DD'),
	cover_url, created_by, share_token, file_count, size_bytes, created_at, updated_at`

func (s *Service) scan(row pgx.Row) (*Wrapped, error) {
	var w Wrapped
	err := row.Scan(&w.ID, &w.Title, &w.Summary, &w.PeriodFrom, &w.PeriodTo, &w.CoverURL, &w.CreatedBy,
		&w.shareToken, &w.FileCount, &w.SizeBytes, &w.CreatedAt, &w.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if w.shareToken != nil {
		w.Shared, w.ShareURL = true, s.ShareURL(*w.shareToken)
	}
	return &w, nil
}

// ShareURL is the public link of a share token.
func (s *Service) ShareURL(token string) string { return s.baseURL + "/w/" + token }

// AppURL is the page of a Wrapped in the web UI (owner only).
func (s *Service) AppURL(id string) string { return s.baseURL + "/wrapped/" + url.PathEscape(id) }

// List returns the Wrapped pages of the user, newest first.
func (s *Service) List(ctx context.Context, userID string) ([]*Wrapped, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+columns+` FROM wrapped WHERE user_id = $1 ORDER BY created_at DESC, id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Wrapped{}
	for rows.Next() {
		w, err := s.scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

// Get returns a Wrapped of the user.
func (s *Service) Get(ctx context.Context, userID, id string) (*Wrapped, error) {
	return s.scan(s.pool.QueryRow(ctx, `SELECT `+columns+` FROM wrapped WHERE id = $1 AND user_id = $2`, id, userID))
}

// SharedInfo is what the public share page needs.
type SharedInfo struct {
	*Wrapped
	Owner string
}

// GetShared returns the Wrapped behind a share token.
func (s *Service) GetShared(ctx context.Context, token string) (*SharedInfo, error) {
	if token == "" {
		return nil, ErrNotFound
	}
	var id, userID, owner string
	err := s.pool.QueryRow(ctx, `SELECT w.id, w.user_id, u.username FROM wrapped w JOIN users u ON u.id = w.user_id
		WHERE w.share_token = $1`, token).Scan(&id, &userID, &owner)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	w, err := s.Get(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	return &SharedInfo{Wrapped: w, Owner: owner}, nil
}

// Files lists the files of a Wrapped of the user.
func (s *Service) Files(ctx context.Context, userID, id string) ([]FileInfo, error) {
	rows, err := s.pool.Query(ctx, `SELECT f.path, f.content_type, octet_length(f.data) FROM wrapped_files f
		JOIN wrapped w ON w.id = f.wrapped_id WHERE w.id = $1 AND w.user_id = $2 ORDER BY f.path`, id, userID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (FileInfo, error) {
		var f FileInfo
		return f, r.Scan(&f.Path, &f.ContentType, &f.Size)
	})
}

// FileContents returns the files of a Wrapped of the user with their data.
func (s *Service) FileContents(ctx context.Context, userID, id string) ([]File, error) {
	rows, err := s.pool.Query(ctx, `SELECT f.path, f.content_type, f.data FROM wrapped_files f
		JOIN wrapped w ON w.id = f.wrapped_id WHERE w.id = $1 AND w.user_id = $2 ORDER BY f.path`, id, userID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (File, error) {
		var f File
		return f, r.Scan(&f.Path, &f.ContentType, &f.Data)
	})
}

// File returns one file of a Wrapped (no owner check: the caller checked the view token).
func (s *Service) File(ctx context.Context, id, filePath string) (*File, time.Time, error) {
	var f File
	var mod time.Time
	err := s.pool.QueryRow(ctx, `SELECT f.path, f.content_type, f.data, w.updated_at FROM wrapped_files f
		JOIN wrapped w ON w.id = f.wrapped_id WHERE f.wrapped_id = $1 AND f.path = $2`, id, filePath).
		Scan(&f.Path, &f.ContentType, &f.Data, &mod)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, mod, ErrNotFound
	}
	return &f, mod, err
}

// Save creates a Wrapped (id "") or replaces the files of an existing one of
// the user. With keepExisting, files not in the list stay; otherwise all old
// files are removed. Every Wrapped must contain index.html.
func (s *Service) Save(ctx context.Context, userID, id string, meta Meta, files []File, keepExisting bool) (*Wrapped, error) {
	create := id == ""
	if err := meta.validate(create); err != nil {
		return nil, err
	}
	files, err := NormalizeFiles(files)
	if err != nil {
		return nil, err
	}
	if len(files) == 0 && !keepExisting {
		return nil, inputErrorf("files: at least %s is required", Index)
	}
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		if create {
			id = db.NewID()
			if _, err := tx.Exec(ctx, `INSERT INTO wrapped (id, user_id, title, created_by) VALUES ($1, $2, $3, $4)`,
				id, userID, meta.Title, meta.CreatedBy); err != nil {
				return err
			}
		} else {
			var ok bool
			if err := tx.QueryRow(ctx, `SELECT true FROM wrapped WHERE id = $1 AND user_id = $2 FOR UPDATE`, id, userID).Scan(&ok); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return ErrNotFound
				}
				return err
			}
			if !keepExisting {
				if _, err := tx.Exec(ctx, `DELETE FROM wrapped_files WHERE wrapped_id = $1`, id); err != nil {
					return err
				}
			}
		}
		for _, f := range files {
			if _, err := tx.Exec(ctx, `INSERT INTO wrapped_files (wrapped_id, path, content_type, data) VALUES ($1, $2, $3, $4)
				ON CONFLICT (wrapped_id, path) DO UPDATE SET content_type = excluded.content_type, data = excluded.data`,
				id, f.Path, f.ContentType, f.Data); err != nil {
				return err
			}
		}
		var count int
		var size int64
		var hasIndex bool
		if err := tx.QueryRow(ctx, `SELECT count(*), coalesce(sum(octet_length(data)), 0), bool_or(path = $2)
			FROM wrapped_files WHERE wrapped_id = $1`, id, Index).Scan(&count, &size, &hasIndex); err != nil {
			return err
		}
		switch {
		case !hasIndex:
			return inputErrorf("files: %s is missing (the entry page of the Wrapped)", Index)
		case count > MaxFiles:
			return inputErrorf("files: at most %d files, got %d", MaxFiles, count)
		case size > MaxTotalBytes:
			return inputErrorf("files: at most %d MB in total, got %.1f MB", MaxTotalBytes>>20, float64(size)/(1<<20))
		}
		_, err := tx.Exec(ctx, `UPDATE wrapped SET
				title = coalesce(nullif($2, ''), title),
				summary = coalesce(nullif($3, ''), summary),
				period_from = coalesce(nullif($4, '')::date, period_from),
				period_to = coalesce(nullif($5, '')::date, period_to),
				cover_url = coalesce(nullif($6, ''), cover_url),
				created_by = coalesce(nullif($7, ''), created_by),
				file_count = $8, size_bytes = $9, updated_at = now()
			WHERE id = $1`, id, meta.Title, meta.Summary, meta.PeriodFrom, meta.PeriodTo, meta.CoverURL, meta.CreatedBy, count, size)
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.Get(ctx, userID, id)
}

// SetShared turns the share link on (new random token, kept while on) or off.
func (s *Service) SetShared(ctx context.Context, userID, id string, shared bool) (*Wrapped, error) {
	q := `UPDATE wrapped SET share_token = NULL WHERE id = $1 AND user_id = $2`
	args := []any{id, userID}
	if shared {
		q = `UPDATE wrapped SET share_token = coalesce(share_token, $3) WHERE id = $1 AND user_id = $2`
		args = append(args, auth.RandomToken(16))
	}
	tag, err := s.pool.Exec(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, ErrNotFound
	}
	return s.Get(ctx, userID, id)
}

// Delete removes a Wrapped of the user with its files.
func (s *Service) Delete(ctx context.Context, userID, id string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM wrapped WHERE id = $1 AND user_id = $2`, id, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ClientName returns the name of the MCP client of an OAuth grant ("" if unknown).
func (s *Service) ClientName(ctx context.Context, grantID string) string {
	if grantID == "" {
		return ""
	}
	var name string
	_ = s.pool.QueryRow(ctx, `SELECT c.name FROM oauth_grants g JOIN oauth_clients c ON c.id = g.client_id WHERE g.id = $1`,
		grantID).Scan(&name)
	return name
}

// ---------- view tokens ----------

// ViewToken returns a token for the sandboxed content of a Wrapped, valid for ViewTTL.
func (s *Service) ViewToken(id string, now time.Time) string {
	exp := strconv.FormatInt(now.Add(ViewTTL).Unix(), 10)
	return id + "." + exp + "." + s.sign(id, exp)
}

// ViewPath is the URL path of the entry page of a Wrapped (with a fresh view token).
func (s *Service) ViewPath(id string) string {
	return "/wrapped-view/" + s.ViewToken(id, time.Now()) + "/" + Index
}

// CheckViewToken returns the Wrapped id of a valid, unexpired view token.
func (s *Service) CheckViewToken(token string, now time.Time) (string, bool) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 || parts[0] == "" {
		return "", false
	}
	exp, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || now.Unix() > exp {
		return "", false
	}
	if !hmac.Equal([]byte(parts[2]), []byte(s.sign(parts[0], parts[1]))) {
		return "", false
	}
	return parts[0], true
}

func (s *Service) sign(id, exp string) string {
	m := hmac.New(sha256.New, s.key)
	m.Write([]byte("wrapped-view\x00" + id + "\x00" + exp))
	return hex.EncodeToString(m.Sum(nil))[:40]
}

// ---------- validation ----------

func (m *Meta) validate(create bool) error {
	m.Title = strings.TrimSpace(m.Title)
	m.Summary = strings.TrimSpace(m.Summary)
	m.CoverURL = strings.TrimSpace(m.CoverURL)
	m.CreatedBy = strings.TrimSpace(m.CreatedBy)
	if create && m.Title == "" {
		return inputErrorf("title is required")
	}
	if utf8.RuneCountInString(m.Title) > MaxTitleLen {
		return inputErrorf("title: at most %d characters", MaxTitleLen)
	}
	if utf8.RuneCountInString(m.Summary) > MaxSummaryLen {
		return inputErrorf("summary: at most %d characters", MaxSummaryLen)
	}
	if utf8.RuneCountInString(m.CreatedBy) > 100 {
		m.CreatedBy = string([]rune(m.CreatedBy)[:100])
	}
	if m.CoverURL != "" {
		u, err := url.Parse(m.CoverURL)
		if err != nil || u.Scheme != "https" || u.Host == "" || len(m.CoverURL) > MaxCoverLen {
			return inputErrorf("cover_image_url: https URL expected")
		}
	}
	var from, to time.Time
	for _, d := range []struct {
		name string
		v    string
		t    *time.Time
	}{{"period_from", m.PeriodFrom, &from}, {"period_to", m.PeriodTo, &to}} {
		if d.v == "" {
			continue
		}
		t, err := time.Parse("2006-01-02", d.v)
		if err != nil {
			return inputErrorf("%s: date YYYY-MM-DD expected, got %q", d.name, d.v)
		}
		*d.t = t
	}
	if !from.IsZero() && !to.IsZero() && to.Before(from) {
		return inputErrorf("period_to must not be before period_from")
	}
	return nil
}

// contentTypes are the allowed file types (by extension).
var contentTypes = map[string]string{
	".html": "text/html; charset=utf-8", ".htm": "text/html; charset=utf-8",
	".css": "text/css; charset=utf-8", ".js": "text/javascript; charset=utf-8", ".mjs": "text/javascript; charset=utf-8",
	".json": "application/json", ".txt": "text/plain; charset=utf-8", ".csv": "text/csv; charset=utf-8",
	".svg": "image/svg+xml", ".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg",
	".gif": "image/gif", ".webp": "image/webp", ".avif": "image/avif", ".ico": "image/x-icon",
	".woff": "font/woff", ".woff2": "font/woff2", ".ttf": "font/ttf", ".otf": "font/otf",
	".mp3": "audio/mpeg", ".m4a": "audio/mp4", ".ogg": "audio/ogg", ".wav": "audio/wav",
	".mp4": "video/mp4", ".webm": "video/webm",
}

// AllowedExtensions lists the allowed file extensions (for messages).
func AllowedExtensions() string {
	return "html, htm, css, js, mjs, json, txt, csv, svg, png, jpg, jpeg, gif, webp, avif, ico, woff, woff2, ttf, otf, mp3, m4a, ogg, wav, mp4, webm"
}

// IsText reports whether a content type is text (shown as text to the AI).
func IsText(contentType string) bool {
	return strings.HasPrefix(contentType, "text/") || strings.HasPrefix(contentType, "application/json") ||
		strings.HasPrefix(contentType, "image/svg")
}

// CleanPath normalizes a relative file path ("./a\\b.js" -> "a/b.js") and
// rejects paths that leave the Wrapped, hidden files and control characters.
func CleanPath(p string) (string, error) {
	orig := p
	p = strings.TrimSpace(strings.ReplaceAll(p, "\\", "/"))
	p = strings.TrimLeft(p, "/")
	if p == "" {
		return "", inputErrorf("file path is empty")
	}
	c := path.Clean(p)
	if c == "." || c == ".." || strings.HasPrefix(c, "../") || len(c) > MaxPathLen {
		return "", inputErrorf("file path %q is not allowed (relative path inside the Wrapped expected)", orig)
	}
	for _, seg := range strings.Split(c, "/") {
		if strings.HasPrefix(seg, ".") {
			return "", inputErrorf("file path %q: hidden files are not allowed", orig)
		}
		for _, r := range seg {
			if unicode.IsControl(r) || r == '?' || r == '#' {
				return "", inputErrorf("file path %q contains a forbidden character", orig)
			}
		}
	}
	return c, nil
}

// NormalizeFiles cleans the paths, sets the content types and checks the
// limits. A later file with the same path replaces an earlier one.
func NormalizeFiles(files []File) ([]File, error) {
	if len(files) > MaxFiles {
		return nil, inputErrorf("files: at most %d files, got %d", MaxFiles, len(files))
	}
	idx := map[string]int{}
	out := make([]File, 0, len(files))
	var total int64
	for _, f := range files {
		p, err := CleanPath(f.Path)
		if err != nil {
			return nil, err
		}
		ext := strings.ToLower(path.Ext(p))
		ct, ok := contentTypes[ext]
		if !ok {
			return nil, inputErrorf("file %q: type %q is not allowed (allowed: %s)", p, ext, AllowedExtensions())
		}
		total += int64(len(f.Data))
		if total > MaxTotalBytes {
			return nil, inputErrorf("files: at most %d MB in total", MaxTotalBytes>>20)
		}
		data := f.Data
		if data == nil {
			data = []byte{} // empty file, not NULL
		}
		nf := File{Path: p, ContentType: ct, Data: data}
		if i, ok := idx[p]; ok {
			out[i] = nf
			continue
		}
		idx[p] = len(out)
		out = append(out, nf)
	}
	return out, nil
}

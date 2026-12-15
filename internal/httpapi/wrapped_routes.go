package httpapi

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"html/template"
	"io"
	"net/http"
	"path"
	"strings"
	"time"

	"yourspotify-extended/internal/wrapped"
)

// wrappedSandboxFlags are the sandbox flags of the Wrapped content (CSP and
// iframe attribute).
//
// Without WRAPPED_URL the content is served under BASE_URL: the sandbox
// without allow-same-origin gives it an opaque origin, so its scripts cannot
// read cookies, use the session or call the API of the app. Chromium then
// blocks encrypted-media for nested players (Spotify embed does not play).
//
// With WRAPPED_URL the content has its own origin (another host): there
// allow-same-origin is safe, the app cookie is host-only and the API rejects
// cross-origin writes (see blockCrossOriginWrites in cmd/app).
const wrappedSandboxFlags = "allow-scripts allow-popups allow-popups-to-escape-sandbox allow-downloads allow-modals"

// wrappedContentCSP: external https resources (Spotify images and players,
// fonts, script CDNs) are allowed.
func (a *API) wrappedContentCSP() string {
	ancestors := "'self'"
	if a.wrappedSeparate() {
		ancestors = a.Cfg.BaseURL
	}
	return "sandbox " + a.iframeSandbox() + "; " +
		"default-src 'self' https: data: blob: 'unsafe-inline' 'unsafe-eval'; " +
		"frame-ancestors " + ancestors + "; base-uri 'self'; form-action 'none'"
}

// iframeAllow passes media features on to iframes inside the Wrapped (e.g.
// the Spotify player, another origin).
const iframeAllow = "autoplay *; encrypted-media *; fullscreen *; clipboard-write *; picture-in-picture *"

// wrappedSeparate reports whether Wrapped content has its own origin (WRAPPED_URL).
func (a *API) wrappedSeparate() bool { return a.Cfg != nil && a.Cfg.WrappedURL != "" }

// iframeSandbox is the sandbox attribute of the iframes that show a Wrapped
// (same flags as the CSP, as second layer).
func (a *API) iframeSandbox() string {
	if a.wrappedSeparate() {
		return wrappedSandboxFlags + " allow-same-origin"
	}
	return wrappedSandboxFlags
}

// viewURL is the URL of the entry page of a Wrapped (fresh view token):
// absolute on the Wrapped origin, else a path under BASE_URL.
func (a *API) viewURL(id string) string {
	if a.wrappedSeparate() {
		return a.Cfg.WrappedURL + a.Wrapped.ViewPath(id)
	}
	return a.Wrapped.ViewPath(id)
}

func (a *API) registerWrapped() {
	rt := a.Router
	rt.Handle("GET /api/wrapped", Logged, func(w http.ResponseWriter, r *http.Request) error {
		list, err := a.Wrapped.List(r.Context(), Me(r).User.ID)
		if err != nil {
			return err
		}
		return OK(w, list)
	})
	rt.Handle("GET /api/wrapped/{id}", Logged, a.wrappedDetail)
	rt.Handle("POST /api/wrapped/{id}/share", Logged, func(w http.ResponseWriter, r *http.Request) error {
		var body struct {
			Enabled bool `json:"enabled"`
		}
		if err := DecodeJSON(r, &body); err != nil {
			return err
		}
		wr, err := a.Wrapped.SetShared(r.Context(), Me(r).User.ID, r.PathValue("id"), body.Enabled)
		if err != nil {
			return wrappedError(err)
		}
		return OK(w, wr)
	})
	rt.Handle("DELETE /api/wrapped/{id}", Logged, func(w http.ResponseWriter, r *http.Request) error {
		if err := a.Wrapped.Delete(r.Context(), Me(r).User.ID, r.PathValue("id")); err != nil {
			return wrappedError(err)
		}
		return NoContent(w)
	})
	rt.Handle("POST /api/wrapped/upload", Logged, a.wrappedUpload)

	// sandboxed content and the public share page (outside /api)
	rt.Handle("GET /wrapped-view/{token}/{file...}", Public, a.wrappedContent)
	rt.Handle("GET /w/{token}", Public, a.wrappedSharePage)
}

func wrappedError(err error) error {
	var ie *wrapped.InputError
	switch {
	case errors.Is(err, wrapped.ErrNotFound):
		return NotFound("wrapped not found")
	case errors.As(err, &ie):
		return BadRequest("%s", ie.Msg)
	}
	return err
}

// wrappedDetail is a Wrapped with its files and the URL of its sandboxed content.
type wrappedDetail struct {
	*wrapped.Wrapped
	ViewURL string             `json:"viewUrl"`
	Files   []wrapped.FileInfo `json:"files"`
}

func (a *API) wrappedDetail(w http.ResponseWriter, r *http.Request) error {
	uid := Me(r).User.ID
	wr, err := a.Wrapped.Get(r.Context(), uid, r.PathValue("id"))
	if err != nil {
		return wrappedError(err)
	}
	files, err := a.Wrapped.Files(r.Context(), uid, wr.ID)
	if err != nil {
		return err
	}
	return OK(w, wrappedDetail{Wrapped: wr, ViewURL: a.viewURL(wr.ID), Files: files})
}

// wrappedUpload stores a ZIP upload (multipart field "file") as a new
// Wrapped, or replaces the files of an existing one (field "id"). Optional
// field "title"; default: <title> of index.html, else the file name.
func (a *API) wrappedUpload(w http.ResponseWriter, r *http.Request) error {
	r.Body = http.MaxBytesReader(w, r.Body, wrapped.MaxZipBytes+1<<20)
	mr, err := r.MultipartReader()
	if err != nil {
		return BadRequest("multipart body with field \"file\" expected")
	}
	var data []byte
	var id, title, fileName string
	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return BadRequest("read upload: %v", err)
		}
		switch part.FormName() {
		case "file":
			fileName = part.FileName()
			data, err = io.ReadAll(io.LimitReader(part, wrapped.MaxZipBytes+1))
			if err == nil && len(data) > wrapped.MaxZipBytes {
				err = BadRequest("the ZIP file is larger than %d MB", wrapped.MaxZipBytes>>20)
			}
		case "id", "title":
			var b []byte
			b, err = io.ReadAll(io.LimitReader(part, 1024))
			if part.FormName() == "id" {
				id = strings.TrimSpace(string(b))
			} else {
				title = strings.TrimSpace(string(b))
			}
		}
		part.Close()
		if err != nil {
			var apiErr *Error
			if errors.As(err, &apiErr) {
				return apiErr
			}
			return BadRequest("read upload: %v", err)
		}
	}
	if data == nil {
		return BadRequest("no file in field \"file\"")
	}
	files, err := wrapped.ReadZip(data)
	if err != nil {
		return wrappedError(err)
	}
	if title == "" {
		title = wrapped.TitleOf(files)
	}
	if title == "" && id == "" {
		title = strings.TrimSuffix(path.Base(strings.ReplaceAll(fileName, "\\", "/")), path.Ext(fileName))
	}
	if title == "" && id == "" {
		title = "Wrapped"
	}
	wr, err := a.Wrapped.Save(r.Context(), Me(r).User.ID, id, wrapped.Meta{Title: title, CreatedBy: "ZIP-Upload"}, files, false)
	if err != nil {
		return wrappedError(err)
	}
	return OK(w, wr)
}

// wrappedContent serves a file of a Wrapped for a valid view token, sandboxed.
func (a *API) wrappedContent(w http.ResponseWriter, r *http.Request) error {
	// With WRAPPED_URL the content never runs on the origin of the app.
	if a.wrappedSeparate() && !strings.EqualFold(r.Host, a.Cfg.WrappedHost()) {
		http.NotFound(w, r)
		return nil
	}
	id, ok := a.Wrapped.CheckViewToken(r.PathValue("token"), time.Now())
	if !ok {
		http.Error(w, "This link has expired. Open the Wrapped again.", http.StatusForbidden)
		return nil
	}
	name := r.PathValue("file")
	if name == "" || strings.HasSuffix(name, "/") {
		name += wrapped.Index
	}
	p, err := wrapped.CleanPath(name)
	if err != nil {
		http.NotFound(w, r)
		return nil
	}
	f, mod, err := a.Wrapped.File(r.Context(), id, p)
	if errors.Is(err, wrapped.ErrNotFound) {
		http.NotFound(w, r)
		return nil
	}
	if err != nil {
		return err
	}
	h := w.Header()
	h.Set("Content-Security-Policy", a.wrappedContentCSP())
	h.Set("Referrer-Policy", "no-referrer") // the URL contains the view token
	h.Set("X-Robots-Tag", "noindex")
	h.Set("Content-Type", f.ContentType)
	h.Set("Cache-Control", "private, no-cache")
	sum := sha256.Sum256(f.Data)
	h.Set("ETag", `"`+hex.EncodeToString(sum[:16])+`"`)
	http.ServeContent(w, r, p, mod, bytes.NewReader(f.Data))
	return nil
}

var sharePage = template.Must(template.New("share").Parse(`<!doctype html>
<html lang="{{.Lang}}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1, viewport-fit=cover">
<meta name="robots" content="noindex">
<title>{{.Title}}</title>
{{if .Description}}<meta name="description" content="{{.Description}}">{{end}}
<meta property="og:type" content="website">
<meta property="og:title" content="{{.Title}}">
{{if .Description}}<meta property="og:description" content="{{.Description}}">{{end}}
<meta property="og:url" content="{{.URL}}">
{{if .Image}}<meta property="og:image" content="{{.Image}}"><meta name="twitter:card" content="summary_large_image">{{end}}
<style>html,body{margin:0;height:100%;background:#000;color:#fff;font-family:system-ui,sans-serif}
iframe{position:fixed;inset:0;width:100%;height:100%;border:0}
.msg{display:grid;place-items:center;height:100%;text-align:center;padding:24px}</style>
</head>
<body>
{{if .ViewURL}}<iframe src="{{.ViewURL}}" title="{{.Title}}" sandbox="{{.Sandbox}}" allow="{{.Allow}}" allowfullscreen></iframe>
{{else if eq .Lang "de"}}<div class="msg"><div><h1>Nicht gefunden</h1><p>Dieser Link ist ungültig oder wurde deaktiviert.</p></div></div>
{{- else}}<div class="msg"><div><h1>Not found</h1><p>This link is invalid or has been disabled.</p></div></div>{{end}}
</body>
</html>`))

// wrappedSharePage is the public page of a shared Wrapped: a full screen
// iframe with the sandboxed content, plus Open Graph tags for link previews.
// Language: Accept-Language (see Lang).
func (a *API) wrappedSharePage(w http.ResponseWriter, r *http.Request) error {
	token := r.PathValue("token")
	info, err := a.Wrapped.GetShared(r.Context(), token)
	lang := Lang(r)
	data := map[string]any{"Lang": lang, "Title": "Wrapped"}
	status := http.StatusOK
	switch {
	case errors.Is(err, wrapped.ErrNotFound):
		status = http.StatusNotFound
	case err != nil:
		return err
	default:
		desc := info.Summary
		if desc == "" {
			desc = "A music recap by " + info.Owner
			if lang == "de" {
				desc = "Ein Musik-Rückblick von " + info.Owner
			}
		}
		data = map[string]any{
			"Lang": lang, "Title": info.Title, "Description": desc, "Image": info.CoverURL, "URL": info.ShareURL,
			"ViewURL": a.viewURL(info.ID), "Sandbox": a.iframeSandbox(), "Allow": iframeAllow,
		}
	}
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store") // contains a fresh view token
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Robots-Tag", "noindex")
	frameSrc := "'self'"
	if a.wrappedSeparate() {
		frameSrc = a.Cfg.WrappedURL
	}
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-src "+frameSrc+"; base-uri 'none'; form-action 'none'")
	w.WriteHeader(status)
	return sharePage.Execute(w, data)
}

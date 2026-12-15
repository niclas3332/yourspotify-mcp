package mcpserver

import (
	"context"
	"encoding/base64"
	"errors"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"yourspotify-extended/internal/wrapped"
)

// maxTextReturn limits the text returned by get_wrapped (all files together).
const maxTextReturn = 2 << 20

func (t *tools) registerWrapped(s *mcp.Server) {
	addTool(s, t, &mcp.Tool{Name: "save_wrapped",
		Annotations: &mcp.ToolAnnotations{Title: "Save a Wrapped page", DestructiveHint: boolp(false), OpenWorldHint: boolp(false)},
		Description: "Store a Wrapped: a static website (index.html plus optional JS, CSS, SVG, images, fonts, audio) about the user's listening, " +
			"shown in the web UI of the app and shareable by the user with a public link. Without id a new Wrapped is created; with id the existing one is " +
			"updated (all files replaced, or only the given files with keep_existing_files). Files: path relative (index.html is required), content as text " +
			"(encoding text, default) or base64 (encoding base64, for images/fonts). Limits: 200 files, 15 MB. " +
			"See the server instructions (Wrapped) for the sandbox rules. Returns the id and the URL of the Wrapped in the app (and the share link if sharing is on)."},
		t.saveWrapped)
	addTool(s, t, &mcp.Tool{Name: "list_wrapped", Annotations: readLocal("List Wrapped pages"),
		Description: "The user's stored Wrapped pages, newest first: id, title, summary, period, cover image, created by (client), shared or not, number of files, size, created and updated time, URL in the app."},
		t.listWrapped)
	addTool(s, t, &mcp.Tool{Name: "get_wrapped", Annotations: readLocal("Get a Wrapped page"),
		Description: "One Wrapped with its file list. With include_content the text files (HTML, JS, CSS, JSON, SVG) are returned with their content (max 2 MB in total), to change and save them again with save_wrapped. Binary files only with their size."},
		t.getWrapped)
}

type wrappedFileIn struct {
	Path     string `json:"path" jsonschema:"Relative path inside the Wrapped, e.g. index.html, app.js, img/cover.svg"`
	Content  string `json:"content" jsonschema:"File content: text, or base64 when encoding is base64"`
	Encoding string `json:"encoding,omitempty" jsonschema:"text (default) or base64"`
}

type saveWrappedIn struct {
	ID                string          `json:"id,omitempty" jsonschema:"Id of an existing Wrapped to update; empty creates a new one"`
	Title             string          `json:"title,omitempty" jsonschema:"Title, e.g. Wrapped 2026 (required for a new Wrapped, max 120 characters)"`
	Summary           string          `json:"summary,omitempty" jsonschema:"One or two sentences for the card in the app and the link preview (max 500 characters)"`
	PeriodFrom        string          `json:"period_from,omitempty" jsonschema:"First day of the covered period, YYYY-MM-DD"`
	PeriodTo          string          `json:"period_to,omitempty" jsonschema:"Last day of the covered period, YYYY-MM-DD"`
	CoverImageURL     string          `json:"cover_image_url,omitempty" jsonschema:"https image for the card and the link preview, e.g. an image_url of the top artist"`
	Files             []wrappedFileIn `json:"files" jsonschema:"The files; index.html is required (unless keep_existing_files keeps it)"`
	KeepExistingFiles bool            `json:"keep_existing_files,omitempty" jsonschema:"On update: keep stored files that are not in files (default false: replace all files)"`
}

type wrappedOut struct {
	*wrapped.Wrapped
	AppURL string `json:"app_url"`
}

func (t *tools) wrappedOut(w *wrapped.Wrapped) wrappedOut {
	return wrappedOut{Wrapped: w, AppURL: t.d.Wrapped.AppURL(w.ID)}
}

func wrappedErr(err error) error {
	var ie *wrapped.InputError
	switch {
	case errors.Is(err, wrapped.ErrNotFound):
		return userErrorf("Wrapped not found; use list_wrapped for the ids")
	case errors.As(err, &ie):
		return userErrorf("%s", ie.Msg)
	}
	return err
}

func (t *tools) saveWrapped(ctx context.Context, c *caller, in saveWrappedIn) (any, error) {
	files := make([]wrapped.File, 0, len(in.Files))
	for _, f := range in.Files {
		var data []byte
		switch strings.ToLower(f.Encoding) {
		case "", "text", "utf-8", "utf8":
			data = []byte(f.Content)
		case "base64":
			b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(f.Content))
			if err != nil {
				return nil, userErrorf("file %q: invalid base64", f.Path)
			}
			data = b
		default:
			return nil, userErrorf("file %q: encoding text or base64 expected, got %q", f.Path, f.Encoding)
		}
		files = append(files, wrapped.File{Path: f.Path, Data: data})
	}
	client := t.d.Wrapped.ClientName(ctx, c.grantID)
	if client == "" {
		client = "KI"
	}
	meta := wrapped.Meta{Title: in.Title, Summary: in.Summary, PeriodFrom: in.PeriodFrom, PeriodTo: in.PeriodTo,
		CoverURL: in.CoverImageURL, CreatedBy: client}
	w, err := t.d.Wrapped.Save(ctx, c.user.ID, strings.TrimSpace(in.ID), meta, files, in.KeepExistingFiles)
	if err != nil {
		return nil, wrappedErr(err)
	}
	out := map[string]any{"wrapped": t.wrappedOut(w),
		"note": "Stored. The user finds it in the app under Wrapped (app_url) and can share it there."}
	return out, nil
}

func (t *tools) listWrapped(ctx context.Context, c *caller, _ noIn) (any, error) {
	list, err := t.d.Wrapped.List(ctx, c.user.ID)
	if err != nil {
		return nil, err
	}
	out := make([]wrappedOut, 0, len(list))
	for _, w := range list {
		out = append(out, t.wrappedOut(w))
	}
	return map[string]any{"wrapped": out}, nil
}

type getWrappedIn struct {
	ID             string `json:"id" jsonschema:"Id of the Wrapped (see list_wrapped)"`
	IncludeContent bool   `json:"include_content,omitempty" jsonschema:"Return the content of text files (default false: file list only)"`
}

type wrappedFileOut struct {
	Path        string `json:"path"`
	ContentType string `json:"content_type"`
	Size        int64  `json:"size"`
	Content     string `json:"content,omitempty"`
	Omitted     string `json:"omitted,omitempty"`
}

func (t *tools) getWrapped(ctx context.Context, c *caller, in getWrappedIn) (any, error) {
	id := strings.TrimSpace(in.ID)
	if id == "" {
		return nil, userErrorf("id is required")
	}
	w, err := t.d.Wrapped.Get(ctx, c.user.ID, id)
	if err != nil {
		return nil, wrappedErr(err)
	}
	var files []wrappedFileOut
	if in.IncludeContent {
		list, err := t.d.Wrapped.FileContents(ctx, c.user.ID, id)
		if err != nil {
			return nil, err
		}
		budget := maxTextReturn
		for _, f := range list {
			o := wrappedFileOut{Path: f.Path, ContentType: f.ContentType, Size: int64(len(f.Data))}
			switch {
			case !wrapped.IsText(f.ContentType):
				o.Omitted = "binary file"
			case len(f.Data) > budget:
				o.Omitted = "text limit of this answer reached"
			default:
				o.Content = string(f.Data)
				budget -= len(f.Data)
			}
			files = append(files, o)
		}
	} else {
		list, err := t.d.Wrapped.Files(ctx, c.user.ID, id)
		if err != nil {
			return nil, err
		}
		for _, f := range list {
			files = append(files, wrappedFileOut{Path: f.Path, ContentType: f.ContentType, Size: f.Size})
		}
	}
	return map[string]any{"wrapped": t.wrappedOut(w), "files": files}, nil
}

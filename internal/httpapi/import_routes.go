package httpapi

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"

	"yourspotify-extended/internal/db"
	"yourspotify-extended/internal/importer"
)

const (
	maxImportFiles    = 50
	maxImportFileSize = 20 << 20 // 20 MB per file, as in your_spotify
)

func (a *API) registerImport() {
	rt := a.Router
	rt.Handle("POST /api/import/privacy", Logged, func(w http.ResponseWriter, r *http.Request) error {
		return a.startImport(w, r, importer.TypePrivacy)
	})
	rt.Handle("POST /api/import/full-privacy", Logged, func(w http.ResponseWriter, r *http.Request) error {
		return a.startImport(w, r, importer.TypeFullPrivacy)
	})
	rt.Handle("POST /api/import/retry", Logged, a.retryImport)
	rt.Handle("DELETE /api/import/clean/{id}", Logged, a.cleanImport)
	rt.Handle("GET /api/imports", Logged, func(w http.ResponseWriter, r *http.Request) error {
		list, err := a.Importer.List(r.Context(), Me(r).User.ID)
		if err != nil {
			return err
		}
		return OK(w, list)
	})
}

func importError(err error) error {
	switch {
	case errors.Is(err, importer.ErrAlreadyImporting):
		return Errorf(http.StatusBadRequest, "ALREADY_IMPORTING", "an import is already running")
	case errors.Is(err, importer.ErrInitFailed):
		return Errorf(http.StatusBadRequest, "IMPORT_INIT_FAILED", "the files are not a valid Spotify export of this type, or Spotify login is missing")
	case errors.Is(err, importer.ErrNotFound):
		return NotFound("import not found")
	case errors.Is(err, importer.ErrNotRetryable):
		return BadRequest("only failed imports can be retried")
	}
	return err
}

// startImport stores the uploaded files (multipart field "imports") and starts the import.
func (a *API) startImport(w http.ResponseWriter, r *http.Request, typ string) error {
	u := Me(r).User
	if !a.Importer.CanImport(u.ID) {
		return importError(importer.ErrAlreadyImporting)
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxImportFiles*maxImportFileSize+1<<20)
	mr, err := r.MultipartReader()
	if err != nil {
		return BadRequest("multipart body with field \"imports\" expected")
	}
	stateID := db.NewID()
	dir := a.Importer.Dir(stateID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	var files []string
	cleanup := func() { _ = os.RemoveAll(dir) }
	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			cleanup()
			return BadRequest("read upload: %v", err)
		}
		if part.FormName() != "imports" || part.FileName() == "" {
			part.Close()
			continue
		}
		if len(files) == maxImportFiles {
			part.Close()
			cleanup()
			return BadRequest("at most %d files", maxImportFiles)
		}
		path := filepath.Join(dir, fmt.Sprintf("%03d.json", len(files)))
		f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o600)
		if err != nil {
			part.Close()
			cleanup()
			return err
		}
		n, err := io.Copy(f, io.LimitReader(part, maxImportFileSize+1))
		f.Close()
		part.Close()
		if err != nil {
			cleanup()
			return BadRequest("read upload: %v", err)
		}
		if n > maxImportFileSize {
			cleanup()
			return BadRequest("file %q is larger than 20 MB", part.FileName())
		}
		files = append(files, path)
	}
	if len(files) == 0 {
		cleanup()
		return BadRequest("no files in field \"imports\"")
	}
	if err := a.Importer.Start(r.Context(), u, typ, stateID, files); err != nil {
		cleanup()
		return importError(err)
	}
	return OK(w, map[string]string{"code": "IMPORT_STARTED"})
}

func (a *API) retryImport(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		ExistingStateID string `json:"existingStateId"`
	}
	if err := DecodeJSON(r, &body); err != nil {
		return err
	}
	if body.ExistingStateID == "" {
		return BadRequest("existingStateId is required")
	}
	if err := a.Importer.Retry(r.Context(), Me(r).User, body.ExistingStateID); err != nil {
		return importError(err)
	}
	return OK(w, map[string]string{"code": "IMPORT_STARTED"})
}

func (a *API) cleanImport(w http.ResponseWriter, r *http.Request) error {
	if err := a.Importer.Clean(r.Context(), Me(r).User, r.PathValue("id")); err != nil {
		return importError(err)
	}
	return NoContent(w)
}

package wrapped

import (
	"archive/zip"
	"bytes"
	"html"
	"io"
	"path"
	"regexp"
	"strings"
)

// MaxZipBytes is the largest accepted ZIP upload (compressed).
const MaxZipBytes = 30 << 20

// ReadZip extracts the files of a ZIP upload. System files (__MACOSX,
// .DS_Store, other hidden files) and folders are skipped. When index.html is
// not at the root but all files are inside one folder, that folder is removed
// from the paths (a zipped folder). The unpacked size is limited while
// reading, so a ZIP bomb stops at MaxTotalBytes.
func ReadZip(data []byte) ([]File, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, inputErrorf("the upload is not a valid ZIP file")
	}
	var files []File
	var total int64
	for _, zf := range zr.File {
		name := strings.ReplaceAll(zf.Name, "\\", "/")
		if zf.FileInfo().IsDir() || skipZipEntry(name) {
			continue
		}
		if len(files) == MaxFiles {
			return nil, inputErrorf("ZIP: at most %d files", MaxFiles)
		}
		rc, err := zf.Open()
		if err != nil {
			return nil, inputErrorf("ZIP: cannot read %q", name)
		}
		b, err := io.ReadAll(io.LimitReader(rc, MaxTotalBytes-total+1))
		rc.Close()
		if err != nil {
			return nil, inputErrorf("ZIP: cannot read %q", name)
		}
		total += int64(len(b))
		if total > MaxTotalBytes {
			return nil, inputErrorf("ZIP: at most %d MB unpacked", MaxTotalBytes>>20)
		}
		files = append(files, File{Path: name, Data: b})
	}
	return stripCommonFolder(files), nil
}

func skipZipEntry(name string) bool {
	for _, seg := range strings.Split(name, "/") {
		if seg == "__MACOSX" || strings.HasPrefix(seg, ".") {
			return true
		}
	}
	return false
}

func stripCommonFolder(files []File) []File {
	if len(files) == 0 {
		return files
	}
	for _, f := range files {
		if strings.TrimLeft(f.Path, "/") == Index {
			return files
		}
	}
	first := strings.TrimLeft(files[0].Path, "/")
	i := strings.IndexByte(first, '/')
	if i <= 0 {
		return files
	}
	prefix := first[:i+1]
	hasIndex := false
	for _, f := range files {
		p := strings.TrimLeft(f.Path, "/")
		if !strings.HasPrefix(p, prefix) {
			return files
		}
		if path.Clean(strings.TrimPrefix(p, prefix)) == Index {
			hasIndex = true
		}
	}
	if !hasIndex {
		return files
	}
	for i := range files {
		files[i].Path = strings.TrimPrefix(strings.TrimLeft(files[i].Path, "/"), prefix)
	}
	return files
}

var titleRe = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)

// TitleOf returns the <title> of index.html in files ("" if none).
func TitleOf(files []File) string {
	for _, f := range files {
		if p, err := CleanPath(f.Path); err == nil && p == Index {
			if m := titleRe.FindSubmatch(f.Data); m != nil {
				t := strings.Join(strings.Fields(html.UnescapeString(string(m[1]))), " ")
				if r := []rune(t); len(r) > MaxTitleLen {
					t = string(r[:MaxTitleLen])
				}
				return t
			}
		}
	}
	return ""
}

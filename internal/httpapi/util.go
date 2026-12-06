package httpapi

import (
	"crypto/rand"
	"fmt"
	"net/http"

	"golang.org/x/text/language"
)

// newUUID returns a random UUID v4 (format of your_spotify public tokens).
func newUUID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// Lang is the language of server-rendered pages: "de" when the preferred
// language of the Accept-Language header is German, else "en". Without a
// usable header it is "de" (the pages were German only before).
func Lang(r *http.Request) string {
	tags, _, err := language.ParseAcceptLanguage(r.Header.Get("Accept-Language"))
	if err != nil || len(tags) == 0 {
		return "de"
	}
	if base, _ := tags[0].Base(); base.String() == "de" {
		return "de"
	}
	return "en"
}

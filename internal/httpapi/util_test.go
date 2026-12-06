package httpapi

import (
	"net/http"
	"testing"
)

func TestLang(t *testing.T) {
	cases := map[string]string{
		"":                               "de", // no header: German as before
		"de":                             "de",
		"de-DE,de;q=0.9,en;q=0.8":        "de",
		"de-AT":                          "de",
		"en-US,en;q=0.9,de;q=0.8":        "en",
		"en":                             "en",
		"fr-FR,fr;q=0.9":                 "en",
		"de;q=0.5,en;q=0.9":              "en",
		"fr;q=0.9,de;q=0.8,en-GB;q=0.95": "en",
		"*":                              "en",
	}
	for header, want := range cases {
		r, _ := http.NewRequest(http.MethodGet, "/", nil)
		if header != "" {
			r.Header.Set("Accept-Language", header)
		}
		if got := Lang(r); got != want {
			t.Errorf("Accept-Language %q: %s, want %s", header, got, want)
		}
	}
}

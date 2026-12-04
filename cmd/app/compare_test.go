package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
)

func TestSignHS256(t *testing.T) {
	tok := signHS256("secret", map[string]any{"userId": "abc", "iat": 1})
	parts := strings.Split(tok, ".")
	if len(parts) != 3 {
		t.Fatalf("token %q", tok)
	}
	header, _ := base64.RawURLEncoding.DecodeString(parts[0])
	payload, _ := base64.RawURLEncoding.DecodeString(parts[1])
	if string(header) != `{"alg":"HS256","typ":"JWT"}` || string(payload) != `{"iat":1,"userId":"abc"}` {
		t.Fatalf("header %s payload %s", header, payload)
	}
	m := hmac.New(sha256.New, []byte("secret"))
	m.Write([]byte(parts[0] + "." + parts[1]))
	if parts[2] != base64.RawURLEncoding.EncodeToString(m.Sum(nil)) {
		t.Fatal("bad signature")
	}
}

func parse(t *testing.T, s string) any {
	t.Helper()
	var v any
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func diffs(t *testing.T, ref, own string) []string {
	t.Helper()
	var out []string
	diffJSON("$", normalize(parse(t, ref)), normalize(parse(t, own)), &out, 10)
	return out
}

func TestNormalizeAndDiff(t *testing.T) {
	// ObjectId _ids, __v and removed fields are ignored, bucket _ids are kept.
	ref := `[{"_id": "6819f9ded35041e56bc82ee7", "__v": 0, "id": "t1", "popularity": 5, "available_markets": ["DE"],
		"external_ids": {"isrc": "X"}, "trackIds": ["b", "a"]}, {"_id": {"year": 2026}, "count": 0.30000000000000004}]`
	own := `[{"id": "t1", "trackIds": ["a", "b"]}, {"_id": {"year": 2026}, "count": 0.3}]`
	if d := diffs(t, ref, own); len(d) != 0 {
		t.Fatalf("expected no differences, got %v", d)
	}
	if d := diffs(t, `[{"_id": {"year": 2026}}]`, `[{"_id": {"year": 2025}}]`); len(d) != 1 {
		t.Fatalf("bucket _id must be compared: %v", d)
	}
	if d := diffs(t, `{"a": 1, "b": [1, 2]}`, `{"a": 1.001, "c": 1, "b": [1]}`); len(d) != 3 {
		t.Fatalf("differences: %v", d)
	}
	if d := diffs(t, `{"full_artists": [{"id": "b"}, {"id": "a"}]}`, `{"full_artists": [{"id": "a"}, {"id": "b"}]}`); len(d) != 0 {
		t.Fatalf("full_artists is a set: %v", d)
	}
}

func TestTieSort(t *testing.T) {
	key := keyOf("n")
	ref := parse(t, `[{"id": "a", "n": 3}, {"id": "c", "n": 2}, {"id": "b", "n": 2}, {"id": "x", "n": 1}]`)
	own := parse(t, `[{"id": "a", "n": 3}, {"id": "b", "n": 2}, {"id": "c", "n": 2}, {"id": "y", "n": 1}]`)
	var out []string
	// Not truncated: ties are reordered, the different last item is a difference.
	diffJSON("$", tieSort(ref, key, 0), tieSort(own, key, 0), &out, 10)
	if len(out) == 0 {
		t.Fatal("x/y difference not found")
	}
	// Truncated at 4: the last tie group may be cut differently and is ignored.
	out = nil
	diffJSON("$", tieSort(ref, key, 4), tieSort(own, key, 4), &out, 10)
	if len(out) != 0 {
		t.Fatalf("truncated: %v", out)
	}
	// Slack: one entry removed after the limit still counts as truncated.
	short := parse(t, `[{"id": "a", "n": 3}, {"id": "b", "n": 1}, {"id": "c", "n": 1}]`)
	if got := tieSortSlack(short, key, 4, 1).([]any); len(got) != 1 {
		t.Fatalf("slack: %v", got)
	}
}

func TestSubsetDiff(t *testing.T) {
	ref := parse(t, `{"artists": [{"id": "a", "name": "A"}, {"id": "b", "name": "B"}], "tracks": [], "albums": []}`)
	var out []string
	subsetDiff(ref, parse(t, `{"artists": [{"id": "b", "name": "B"}], "tracks": [], "albums": []}`), &out, 10)
	if len(out) != 0 {
		t.Fatalf("subset: %v", out)
	}
	subsetDiff(ref, parse(t, `{"artists": [{"id": "c", "name": "C"}, {"id": "a", "name": "X"}], "tracks": [], "albums": []}`), &out, 10)
	if len(out) != 2 {
		t.Fatalf("not a subset: %v", out)
	}
}

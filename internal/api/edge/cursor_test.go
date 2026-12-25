package edge_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/api/edge/edgetest"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
)

// listRead is one read of a list: the ring of the replica that serves it, the route that matched, and the query.
type listRead struct {
	ring         []string
	route, query string
}

func (l listRead) parse(cursor string) (edge.ListQuery, error) {
	r := httptest.NewRequest(http.MethodGet, "/x?"+l.query, nil)
	if cursor != "" {
		r = httptest.NewRequest(http.MethodGet, "/x?"+l.query+"&cursor="+cursor, nil)
	}
	r.Pattern = l.route
	return edge.ParseList(r, edge.ListSpec{Filters: []string{"state"}, Sorts: []string{"-foundAt", "foundAt"}},
		edgetest.Paging(config.API{PageSizeDefault: 50, PageSizeMax: 500}, l.ring...))
}

// TestR_API_010_ACursorIsSealed: a list hands EncodeCursor the last row it read, which the caller may not be shown. The cursor shows
// nothing of it, and it opens only as the server wrote it, in the list, with the filters and the sort it was issued for, on every
// replica whose ring still holds its key. Unit tier, bytes, milliseconds.
func TestR_API_010_ACursorIsSealed(t *testing.T) {
	const finds, digest, at = "GET /api/v1/malware/finds", "5891b5b522d5df086d0ff0b110fbd9d21bb4fc7163af34d08286a2e846f6be03", "2026-12-24T10:11:12.5Z"
	key := []string{at, digest}
	issued := listRead{[]string{"2026-10", "2026-04"}, finds, "state=infected&sort=-foundAt"}
	q, err := issued.parse("")
	if err != nil {
		t.Fatal(err)
	}
	cursor := q.EncodeCursor(key)
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		t.Fatalf("%q is not base64url: %v", cursor, err)
	}
	for _, v := range append([]string{`"k"`, `"f"`}, key...) {
		if bytes.Contains(raw, []byte(v)) {
			t.Errorf("the cursor shows %s", v)
		}
	}
	if q.EncodeCursor(key) != cursor || q.EncodeCursor([]string{at, digest[1:] + "0"}) == cursor {
		t.Error("one position has one cursor, and another position another")
	}
	if short := q.EncodeCursor([]string{at, digest[:60]}); len(short) != len(cursor) {
		t.Errorf("the length tells names of 60 and 64 characters apart: %d and %d", len(short), len(cursor))
	}

	for name, l := range map[string]listRead{
		"the same list":                     issued,
		"another replica, after a rotation": {[]string{"2026-12", "2026-10"}, finds, issued.query},
		"another page size":                 {issued.ring, finds, issued.query + "&limit=7"},
		"the HEAD of the list":              {issued.ring, "HEAD " + strings.TrimPrefix(finds, "GET "), issued.query},
	} {
		if got, err := l.parse(cursor); err != nil || strings.Join(got.After, " ") != strings.Join(key, " ") {
			t.Errorf("%s: %v %v, want the position", name, got.After, err)
		}
	}

	refused := func(name string, l listRead, cursor string) {
		t.Helper()
		_, err := l.parse(cursor)
		if e, ok := errs.As(err); !ok || e.Code != errs.CodeInvalidCursor {
			t.Errorf("%s: %v, want invalid_cursor", name, err)
		}
	}
	refused("another filter", listRead{issued.ring, finds, "state=failed&sort=-foundAt"}, cursor)
	refused("another sort", listRead{issued.ring, finds, "state=infected&sort=foundAt"}, cursor)
	refused("another list", listRead{issued.ring, "GET /api/v1/signatures/findings", issued.query}, cursor)
	refused("a ring without the key", listRead{[]string{"2026-12"}, finds, issued.query}, cursor)
	for i := range raw {
		changed := bytes.Clone(raw)
		changed[i] ^= 1
		refused("a changed byte", issued, base64.RawURLEncoding.EncodeToString(changed))
		if i > 0 {
			refused("a cut cursor", issued, base64.RawURLEncoding.EncodeToString(raw[:i]))
		}
	}
	plain, _ := json.Marshal(map[string]any{"k": key, "f": "lEH5eC-fjpGnZXBmSMsyFQ"})
	refused("a plain body", issued, base64.RawURLEncoding.EncodeToString(plain))
}

// TestR_API_010_AListWithoutCursorKeysIsNotServed: a list the composition root gave no keys answers 503 at its first page, not a
// cursor that opens nowhere. Unit tier, microseconds.
func TestR_API_010_AListWithoutCursorKeysIsNotServed(t *testing.T) {
	_, err := edge.ParseList(httptest.NewRequest(http.MethodGet, "/x", nil), edge.ListSpec{}, edge.Paging{})
	if errs.KindOf(err) != errs.Unavailable {
		t.Fatalf("%v, want unavailable", err)
	}
	if _, err := edge.NewPaging(config.API{}, edgetest.Ring{"a"}, edgetest.Ring{"b"}); err == nil {
		t.Fatal("the keys of two rings are taken")
	}
}

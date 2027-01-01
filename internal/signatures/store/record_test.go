package store

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/signatures"
)

// TestR_SIG_003_ASignatureTheTablesCannotHoldIsLeftOut: of a batch the store keeps every candidate whose names and places its columns
// take, with a media type cut to its column, and leaves the others out with one line in the log, so that the artifact's own commit never
// fails over what its signature says. Unit, bytes, microseconds.
func TestR_SIG_003_ASignatureTheTablesCannotHoldIsLeftOut(t *testing.T) {
	var log bytes.Buffer
	s := New(Options{Log: slog.New(slog.NewTextHandler(&log, nil))})
	cand := func(change func(c *signatures.Candidate)) signatures.Candidate {
		c := signatures.Candidate{
			Object:  signatures.Object{SHA256: sha256.Sum256([]byte("s")), MediaType: "application/pgp-signature", Raw: []byte("s"), Size: 1},
			Subject: sha256.Sum256([]byte("a")), SubjectName: "acme@1.0.0", Role: signatures.RolePublisher, Source: "sibling",
			Location: "acme-1.0.0.tgz.asc", Name: "acme", DigestAlg: "sha256", ContentLocator: "unsigned",
		}
		change(&c)
		return c
	}
	long := func(n int) string { return strings.Repeat("\u00fc", n) }
	for name, tc := range map[string]struct {
		change func(c *signatures.Candidate)
		left   bool
	}{
		"as formats write it": {func(*signatures.Candidate) {}, false},
		"the longest each column takes": {func(c *signatures.Candidate) {
			c.Object.Locator, c.ContentLocator, c.SubjectName, c.Name = long(1024), long(1024), long(512), long(255)
		}, false},
		"the longest location":            {func(c *signatures.Candidate) { c.Location = strings.Repeat("a", 2048) }, false},
		"a publisher statement":           {func(c *signatures.Candidate) { c.Publisher = []byte(`{"kind":"GitHub","id":12.5}`) }, false},
		"a long media type":               {func(c *signatures.Candidate) { c.Object.MediaType = long(300) }, false},
		"a media type no text column has": {func(c *signatures.Candidate) { c.Object.MediaType = "a\x00b" }, false},
		"a locator":                       {func(c *signatures.Candidate) { c.Object.Locator = "a\x00b" }, true},
		"a long locator":                  {func(c *signatures.Candidate) { c.Object.Locator = long(1025) }, true},
		"a content locator":               {func(c *signatures.Candidate) { c.ContentLocator = "a\x00b" }, true},
		"a subject name":                  {func(c *signatures.Candidate) { c.SubjectName = "a\xe9" }, true},
		"a long subject name":             {func(c *signatures.Candidate) { c.SubjectName = long(513) }, true},
		"a location":                      {func(c *signatures.Candidate) { c.Location = "a\x00b" }, true},
		"a long location":                 {func(c *signatures.Candidate) { c.Location = strings.Repeat("a", 2049) }, true},
		"no location":                     {func(c *signatures.Candidate) { c.Location = "" }, true},
		"a long name":                     {func(c *signatures.Candidate) { c.Name = long(256) }, true},
		"a digest algorithm":              {func(c *signatures.Candidate) { c.DigestAlg = long(33) }, true},
		"a statement jsonb refuses":       {func(c *signatures.Candidate) { c.Publisher = []byte(`{"kind":"a\u0000b"}`) }, true},
		"a statement jsonb writes longer": {func(c *signatures.Candidate) { c.Publisher = []byte(`{"kind":1e9000}`) }, true},
	} {
		log.Reset()
		got := s.bounded(7, []signatures.Candidate{cand(tc.change), cand(func(c *signatures.Candidate) { c.Location = "another.asc" })})
		want, lines := 2, 0
		if tc.left {
			want, lines = 1, 1
		}
		if len(got) != want || got[len(got)-1].Location != "another.asc" || strings.Count(log.String(), "\n") != lines {
			t.Errorf("%s: %d candidates kept, want %d; the log: %s", name, len(got), want, log.String())
		}
		if mt := got[0].Object.MediaType; len([]rune(mt)) > signatures.MaxMediaType || strings.Contains(mt, "\x00") {
			t.Errorf("%s: the media type %q is not the column's", name, mt)
		}
		if tc.left && !strings.Contains(log.String(), fmt.Sprintf("repository_id=%d", 7)) {
			t.Errorf("%s: the line names no repository: %s", name, log.String())
		}
	}
}

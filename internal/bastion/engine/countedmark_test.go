package engine

import (
	"net/http"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastion/mainclient"
)

// TestR_BAS_059_AnArtifactsCountedMarkHoldsUntilItsRevalidation: the counted mark of a kept artifact decides its reports only until
// the Bastion revalidates it (Q-BAS-578). The main installation marks a miss it streamed before its commit failed; the Bastion
// reports the hits of that fill until bastion.cache.artifact_revalidate_after. Its conditional request then meets content the main
// installation does not hold, which is a miss there again, answered 200 with the mark of what that miss does: unmarked (the body was not
// stored this time either, or the remote passes through), the entry takes it and its hits are reported no more; a 304, which only a stored
// item answers, keeps the mark. An artifact of 4 bytes, milliseconds.
func TestR_BAS_059_AnArtifactsCountedMarkHoldsUntilItsRevalidation(t *testing.T) {
	for _, c := range []struct {
		name string
		// later is the main installation's answer to the revalidation, laterBody its body; reports are the hits after it the Bastion
		// reports.
		later     int
		laterBody string
		counted   bool
		reports   int
	}{
		{"a 200 without the mark replaces it", http.StatusOK, "blob", false, 0},
		{"a 304 of a stored item keeps it", http.StatusNotModified, "", true, 1},
	} {
		t.Run("R-BAS-059 "+c.name, func(t *testing.T) {
			s := newSiteHarness(t, options{})
			body := "blob"
			art := "/v2/web/docker/app/blobs/sha256:" + sha([]byte(body))
			etag := `"` + sha([]byte(body)) + `"`
			s.main.doFn = func(f mainclient.Forward) (*mainclient.Response, error) {
				m := marking(iface.ClassArtifact, iface.ReadFull, "web/docker", tokenSubject("full", nil))
				if f.Kind == mainclient.KindConditional {
					return resp(c.later, m, http.Header{"Etag": {etag}}, c.laterBody), nil
				}
				m.Counted = true // the miss the main installation streamed before its commit failed (Q-BAS-578)
				return resp(http.StatusOK, m, http.Header{"Etag": {etag}}, body), nil
			}
			for range 2 {
				if w := s.get(art, "Authorization", bearer(s.full)); w.Code != http.StatusOK || w.Body.String() != body {
					t.Fatalf("within the period: %d %q", w.Code, w.Body.String())
				}
			}
			if n := len(s.dl.list()); n != 1 {
				t.Fatalf("within the period the hit was reported %d times, want once", n)
			}
			s.clock.advance(s.cfg.Bastion.Cache.ArtifactRevalidateAfter + time.Second)
			if w := s.get(art, "Authorization", bearer(s.full)); w.Code != http.StatusOK || w.Body.String() != body {
				t.Fatalf("the revalidation: %d %q", w.Code, w.Body.String())
			}
			if s.main.count(mainclient.KindConditional) != 1 {
				t.Fatalf("the revalidation sent %d conditional requests, want 1", s.main.count(mainclient.KindConditional))
			}
			ent, ok := s.e.loadEntry(t.Context(), art)
			if !ok || ent.Counted != c.counted {
				t.Fatalf("after the revalidation the entry is counted %v (kept %v), want %v", ent.Counted, ok, c.counted)
			}
			before := len(s.dl.list())
			s.get(art, "Authorization", bearer(s.full))
			if got := len(s.dl.list()) - before; got != c.reports {
				t.Fatalf("a hit after the revalidation was reported %d times, want %d", got, c.reports)
			}
		})
	}
}

// TestR_BAS_059_ACallersCopyOfACountedAnswerIsReportedAsAnEntryIs: what the main installation counted as a download when it answered is
// reported at every later serve from what the Bastion kept of it, a caller's own copy included: a token's after its 304, the anonymous
// caller's while it is fresh, the copy that answers once every reader shares the document, each as a download of the repository the
// answer that confirmed the copy names. A copy of an answer it did not count is not. Unit tier, milliseconds; a body of a few bytes.
func TestR_BAS_059_ACallersCopyOfACountedAnswerIsReportedAsAnEntryIs(t *testing.T) {
	const body = "the manifest a tag names"
	for _, c := range []struct {
		name           string
		token, counted bool
		shared         bool   // the second read finds a document every reader shares
		moved          string // the repository the second read's answer names, if another than the first's
		want           int    // the downloads two more reads report
	}{
		{"a token's copy", true, true, false, "", 2},
		{"the anonymous caller's copy", false, true, false, "", 2},
		{"a copy that became every reader's", true, true, true, "", 1}, // the read after it is a fill, which the main installation counts
		{"a token's copy of an answer that is no download", true, false, false, "", 0},
		{"a token's copy whose path another repository answers since", true, true, false, "web/npm-other", 2},
		{"a copy that became every reader's at another repository", true, true, true, "web/npm-other", 1},
	} {
		t.Run("R-BAS-059 "+c.name, func(t *testing.T) {
			s := newSiteHarness(t, options{})
			sub, hdr := iface.Subject{Kind: iface.SubjectAnonymous}, []string(nil)
			if c.token {
				sub, hdr = tokenSubject("part", nil), []string{"Authorization", bearer(s.part)}
			}
			m, repo := &movingFile{class: iface.ClassPrivate, read: iface.ReadPartial, body: body}, "web/npm-all"
			s.main.doFn = func(f mainclient.Forward) (*mainclient.Response, error) {
				r, err := m.answer(sub)(f)
				r.Marking.Counted, r.Marking.Repository = r.Marking.Counted && c.counted, repo
				return r, err
			}
			for i := range 3 {
				if i == 1 && c.moved != "" {
					repo = c.moved
				}
				if i == 1 && c.shared {
					m.class, m.read = iface.ClassShared, iface.ReadFull
				}
				if w := s.get(npmDoc, hdr...); w.Code != http.StatusOK || w.Body.String() != body {
					t.Fatalf("read %d: %d %q", i+1, w.Code, w.Body)
				}
			}
			got := s.dl.list()
			if len(got) != c.want {
				t.Fatalf("%d downloads reported, want %d: %+v", len(got), c.want, got)
			}
			for _, ev := range got {
				if ev.Repository != repo || ev.SHA256 != sha([]byte(body)) || ev.TokenID != sub.TokenID || ev.Path != npmDoc {
					t.Errorf("reported as %+v", ev)
				}
			}
		})
	}
}

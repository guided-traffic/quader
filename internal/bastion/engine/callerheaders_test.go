package engine

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/cache"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastion/mainclient"
	"github.com/guided-traffic/quader/internal/hopmark"
)

// echoMain answers every request as the anonymous caller's or the token's document of the class, whose bytes and validator name
// the Accept the main installation received, and with 304 to that validator.
func echoMain(s *siteHarness, class iface.Class, read iface.Read, vary string) {
	s.main.doFn = func(f mainclient.Forward) (*mainclient.Response, error) {
		sub, _, _ := s.site.subject(tokenOf(f.Request.Header))
		body := "for " + f.Request.Header.Get("Accept")
		hdr := http.Header{"Etag": {`"` + body + `"`}, "Content-Type": {"application/json"}, "Vary": {vary}}
		if f.IfNoneMatch == hdr.Get("Etag") {
			return resp(http.StatusNotModified, marking(class, read, "web/npm-all", sub), http.Header{"Etag": hdr["Etag"]}, ""), nil
		}
		return resp(http.StatusOK, marking(class, read, "web/npm-all", sub), hdr, body), nil
	}
}

func wantBody(t *testing.T, s *siteHarness, what, want string, hdr ...string) {
	t.Helper()
	if w := s.get(doc, hdr...); w.Code != http.StatusOK || w.Body.String() != want {
		t.Fatalf("%s: %d %q, want 200 %q", what, w.Code, w.Body, want)
	}
}

// TestR_BAS_018_AKeyHoldsTheHeaderValuesTheMainInstallationReceived: a caller that names Accept in its Connection has it dropped on
// the way, so the main installation answers it the form of no Accept; that form is kept under the key of no Accept and is never
// served to a caller whose Accept was sent. Milliseconds, bodies of a few bytes.
func TestR_BAS_018_AKeyHoldsTheHeaderValuesTheMainInstallationReceived(t *testing.T) {
	s := newSiteHarness(t, options{})
	echoMain(s, iface.ClassShared, iface.ReadFull, "Accept")
	for range 2 { // the first teaches the Vary, the second is keyed by it
		wantBody(t, s, "the caller whose Accept is dropped", "for ", "Accept", "text/a", "Connection", "Accept")
	}
	wantBody(t, s, "a caller whose Accept is sent", "for text/a", "Accept", "text/a")
}

// TestR_BAS_018_APrivateAnswerTeachesItsVary: the copy of a document filtered for the anonymous caller is kept under the values of
// the headers its Vary names, so another form is another copy, and a 304, which may name no Vary, unlearns nothing. A copy whose
// Vary names what a Bastion cannot key on is not kept. Milliseconds, bodies of a few bytes.
func TestR_BAS_018_APrivateAnswerTeachesItsVary(t *testing.T) {
	t.Run("R-BAS-018 two forms of an anonymous copy", func(t *testing.T) {
		s := newSiteHarness(t, options{})
		echoMain(s, iface.ClassPrivate, iface.ReadPartial, "Accept")
		for _, want := range []int{2, 0} {
			before := s.main.count()
			wantBody(t, s, "the first form", "for text/a", "Accept", "text/a")
			wantBody(t, s, "the second form", "for text/b", "Accept", "text/b")
			if got := s.main.count() - before; got != want {
				t.Fatalf("%d requests to the main installation, want %d", got, want)
			}
		}
		s.clock.advance(s.cfg.Bastion.Cache.MetadataRevalidateAfter + time.Second)
		wantBody(t, s, "the first form after its 304", "for text/a", "Accept", "text/a")
		wantBody(t, s, "the second form after a 304 of the first", "for text/b", "Accept", "text/b")
		if last := s.main.requests()[s.main.count()-1]; last.Kind != mainclient.KindConditional {
			t.Fatalf("the second form was fetched, not validated: %+v", last)
		}
	})
	t.Run("R-BAS-018 a private answer adds names and removes none", func(t *testing.T) {
		s := newSiteHarness(t, options{})
		s.e.vary.put(doc, []string{"Accept-Encoding"}, 0)
		echoMain(s, iface.ClassPrivate, iface.ReadPartial, "Accept")
		s.get(doc)
		if names, _ := s.e.vary.get(doc); strings.Join(names, ",") != "Accept,Accept-Encoding" {
			t.Fatalf("the names of the target are %v", names)
		}
	})
	for _, vary := range []string{"Authorization", "Cookie", "*"} {
		t.Run("R-BAS-018 a private answer with Vary: "+vary+" keeps nothing", func(t *testing.T) {
			s := newSiteHarness(t, options{})
			echoMain(s, iface.ClassPrivate, iface.ReadPartial, vary)
			s.get(doc)
			if n := s.e.priv.len(); n != 0 {
				t.Fatalf("%d copies kept", n)
			}
		})
	}
}

// TestR_BAS_023_A304TeachesNoVary: a 304 of a shared document that names no Vary renews the form it validated and leaves the other
// forms theirs. Milliseconds, bodies of a few bytes.
func TestR_BAS_023_A304TeachesNoVary(t *testing.T) {
	s := newSiteHarness(t, options{})
	echoMain(s, iface.ClassShared, iface.ReadFull, "Accept")
	wantBody(t, s, "the first form", "for text/a", "Accept", "text/a")
	s.clock.advance(s.cfg.Bastion.Cache.MetadataRevalidateAfter + time.Second)
	wantBody(t, s, "the first form after its 304", "for text/a", "Accept", "text/a")
	wantBody(t, s, "the second form", "for text/b", "Accept", "text/b")
}

// TestR_BAS_020_ADocumentsURLAnswerHoldsForTheBytesItConfirmed: the 304 that gave the anonymous caller the shared entry's bytes
// allows those bytes. Once a full reader's fetch replaced them, the next anonymous read asks the main installation, and a private 200
// drops the answer. Milliseconds, bodies of a few bytes.
func TestR_BAS_020_ADocumentsURLAnswerHoldsForTheBytesItConfirmed(t *testing.T) {
	s := newSiteHarness(t, options{})
	anon := &reader{id: "anon", read: iface.ReadPartial, sameDoc: true}
	s.site.addReader("", anon)
	s.site.docs[doc] = "one version"
	s.get(doc, "Authorization", bearer(s.full))
	wantBody(t, s, "the anonymous caller's 304", "one version")
	// A version the anonymous caller may not see: its rendition stays, the full reader's is new.
	s.site.addReader("", &reader{id: "anon", read: iface.ReadPartial})
	s.site.docs[doc] = "two versions"
	s.site.bump()
	s.clock.advance(s.cfg.Bastion.Cache.MetadataRevalidateAfter + time.Second)
	wantBody(t, s, "the full reader's new 200", "two versions", "Authorization", bearer(s.full))
	before := s.main.count()
	wantBody(t, s, "the anonymous caller after it", "filtered:two versions")
	if got := s.main.requests()[before:]; len(got) != 1 || got[0].Kind != mainclient.KindConditional {
		t.Fatalf("want one conditional request, got %+v", got)
	}
	if v := s.e.answers.url(context.Background(), anonymousKey, doc+"\x00accept="); v != nil {
		t.Fatalf("the private 200 left the URL answer %+v", v)
	}
}

// TestR_BAS_018_AMarkedTargetIsNeverWrittenAtThePlainPath: what a download grant's read fills is kept under the grant's target alone,
// also where its answer names a Vary, and never at the path a client can name; the source of a xorb likewise. Milliseconds, a few
// bytes.
func TestR_BAS_018_AMarkedTargetIsNeverWrittenAtThePlainPath(t *testing.T) {
	ctx := context.Background()
	for _, vary := range []string{"", "Accept"} {
		s := newSiteHarness(t, options{})
		s.main.doFn = func(mainclient.Forward) (*mainclient.Response, error) {
			hdr := http.Header{"Etag": {`"` + sha([]byte("tarball")) + `"`}}
			if vary != "" {
				hdr.Set("Vary", vary)
			}
			return resp(http.StatusOK, marking(iface.ClassArtifact, iface.ReadFull, "web/npm-all", tokenSubject("t", nil)), hdr, "tarball"), nil
		}
		if w := s.get(tgz + "?" + grantQuery(epoch.Add(time.Hour))); w.Code != http.StatusOK {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
		if _, ok := s.e.loadEntry(ctx, tgz); ok {
			t.Fatalf("Vary %q: the grant's bytes are kept at the plain path", vary)
		}
		if _, ok := s.e.loadEntry(ctx, tgz+grantMark); !ok {
			t.Fatalf("Vary %q: the grant's bytes are not found at the grant's target", vary)
		}
	}
	s := newSiteHarness(t, options{})
	target := xorbTarget("web/hf", strings.Repeat("a", 64))
	if err := s.e.saveEntry(ctx, target, target, cache.Entry{Kind: cache.EntryArtifact, SHA256: strings.Repeat("a", 64), Repository: "web/hf"}); err != nil {
		t.Fatal(err)
	}
	if n := s.cache.entryCount(); n != 1 {
		t.Fatalf("the source of a xorb has %d entries, want the one at its own target", n)
	}
}

// TestR_BAS_021_AnAnswerToALoopMarkIsItsSendersAlone: the main installation answers a forward that carries its own loop mark with the
// class pass (R-BAS-013). The answer reaches its sender and changes nothing for the callers without the mark: not the anonymous
// caller's kept copy, not the collapsing of the key. A 304 of the class pass to the Bastion's own condition is no answer to a caller
// that sent none: the request is forwarded once more without it. Milliseconds, bodies of a few bytes.
func TestR_BAS_021_AnAnswerToALoopMarkIsItsSendersAlone(t *testing.T) {
	s := newSiteHarness(t, options{})
	own := "1.1 " + string(hopmark.Of("main"))
	s.main.doFn = func(f mainclient.Forward) (*mainclient.Response, error) {
		class, body := iface.ClassPrivate, "current"
		if len(hopmark.Parse(f.Request.Header.Values("Via"))) > 0 {
			class, body = iface.ClassPass, "stale"
		}
		hdr := http.Header{"Etag": {`"e"`}}
		m := marking(class, iface.ReadPartial, "web/npm-all", iface.Subject{Kind: iface.SubjectAnonymous})
		if f.IfNoneMatch != "" {
			return resp(http.StatusNotModified, m, hdr, ""), nil
		}
		return resp(http.StatusOK, m, hdr, body), nil
	}
	wantBody(t, s, "the anonymous caller", "current")
	s.clock.advance(s.cfg.Bastion.Cache.MetadataRevalidateAfter + time.Second)
	wantBody(t, s, "the sender of the mark, whose 304 answered the Bastion's condition", "stale", "Via", own)
	reqs := s.main.requests()
	if n := len(reqs); n != 3 || reqs[1].INM == "" || reqs[2].INM != "" {
		t.Fatalf("want the condition and one forward without it, got %+v", reqs)
	}
	if s.e.isVolatile(doc) {
		t.Fatal("the sender of the mark switched collapsing off for everybody")
	}
	if s.e.priv.len() != 1 {
		t.Fatal("the sender of the mark took the anonymous callers' copy")
	}
	wantBody(t, s, "the anonymous caller after it", "current")
	if last := s.main.requests()[3]; last.INM == "" {
		t.Fatalf("the copy was fetched, not validated: %+v", last)
	}
}

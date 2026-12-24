package formattest_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/formattest/testformat"
)

// routeOverride replaces the routes of a format, to declare a route Wiki or to give one another kind.
type routeOverride struct {
	formats.Format
	routes []formats.Route
}

func (o routeOverride) Routes() []formats.Route { return o.routes }

// wikiFixture is the conforming fixture with the README text of the format of WithWiki as its wiki sample.
func wikiFixture() formattest.Fixture {
	fx := sharedFixture()
	fx.WikiSamples = []string{testformat.ReadmeSample}
	return fx
}

// withRoute returns the format with every route of base, the route named name changed by mod.
func withRoute(base formats.Format, name string, mod func(*formats.Route)) formats.Format {
	rs := base.Routes()
	for i := range rs {
		if rs[i].Name == name {
			mod(&rs[i])
		}
	}
	return routeOverride{Format: base, routes: rs}
}

// TestR_ARCH_010_Check15HoldsAFormatWithWikiContentToTheWikiRules: a caller who reads the artifacts and not the wiki finds no
// wiki byte in any answer (R-AUTHZ-034).
func TestR_ARCH_010_Check15HoldsAFormatWithWikiContentToTheWikiRules(t *testing.T) {
	check := func(f formats.Format, fx formattest.Fixture) string {
		return checkMessages(f, fx, formattest.CheckWiki)
	}
	t.Run("R-ARCH-010 a format with wiki content that asks Host.WikiReadable before it puts the README in passes", func(t *testing.T) {
		if got := check(testformat.With(testformat.WithWiki), wikiFixture()); got != "" {
			t.Fatalf("%s", got)
		}
	})
	t.Run("R-ARCH-010 a package document that holds the README for every caller fails", func(t *testing.T) {
		got := check(testformat.New(string(testformat.WithWiki), string(testformat.LeaksWiki)), wikiFixture())
		if !strings.Contains(got, "answered a caller who may not read the wiki with the wiki text") {
			t.Fatalf("check 15 does not name the leak:\n%s", got)
		}
	})
	t.Run("R-ARCH-010 a format with wiki content and no wiki sample fails", func(t *testing.T) {
		fx := sharedFixture()
		f := withWikiFacts()
		if got := check(f, fx); !strings.Contains(got, "no WikiSamples") {
			t.Fatalf("got %q", got)
		}
	})
	t.Run("R-ARCH-010 a wiki format whose content cases never serve a case for the caller judges nothing and fails", func(t *testing.T) {
		fx := wikiFixture()
		fx.Content = nil
		if got := check(testformat.With(testformat.WithWiki), fx); !strings.Contains(got, "no content case") {
			t.Fatalf("got %q", got)
		}
	})
	t.Run("R-ARCH-010 a format that has no wiki content declares no Wiki route", func(t *testing.T) {
		f := withRoute(testformat.New(), "tf.doc.get", func(r *formats.Route) { r.Wiki = true })
		if got := check(f, sharedFixture()); !strings.Contains(got, "has no wiki content") {
			t.Fatalf("got %q", got)
		}
	})
	t.Run("R-ARCH-010 a Wiki route is a Metadata or Computed read", func(t *testing.T) {
		base := testformat.With(testformat.WithWiki)
		for name, mod := range map[string]func(*formats.Route){
			"an upload route":   func(r *formats.Route) { r.Wiki, r.Kind, r.Action = true, formats.Upload, formats.ActionDeploy },
			"a download route":  func(r *formats.Route) { r.Wiki, r.Kind = true, formats.Download },
			"a write on a read": func(r *formats.Route) { r.Wiki, r.Action = true, formats.ActionDeploy },
		} {
			f := withRoute(base, "tf.doc.get", mod)
			if got := check(f, wikiFixture()); !strings.Contains(got, "a wiki route is a Metadata or Computed read") {
				t.Errorf("%s: got %q", name, got)
			}
		}
		ok := withRoute(base, "tf.doc.get", func(r *formats.Route) { r.Wiki = true })
		if got := check(ok, wikiFixture()); strings.Contains(got, "a wiki route is a Metadata") {
			t.Errorf("a Metadata read declared Wiki is refused: %q", got)
		}
	})
	// The dispatcher's coarse check does not keep every such caller from the handler of a Wiki route (Q-AUTHZ-473).
	wikiRoute := func(defects ...string) formats.Format {
		return testformat.New(append(defects, string(testformat.WithWiki), string(testformat.DeclaresWikiRoute))...)
	}
	t.Run("R-ARCH-010 a Wiki route whose handler asks Host.WikiReadable passes", func(t *testing.T) {
		if got := check(wikiRoute(), wikiFixture()); got != "" {
			t.Fatalf("%s", got)
		}
	})
	t.Run("R-ARCH-010 a Wiki route whose handler does not ask fails", func(t *testing.T) {
		got := check(wikiRoute(string(testformat.LeaksWiki)), wikiFixture())
		if !strings.Contains(got, `(route "tf.doc.get") answered a caller who may not read the wiki with the wiki text`) {
			t.Fatalf("got %q", got)
		}
	})
	t.Run("R-ARCH-010 a Wiki route no case shows a wiki text of is judged on nothing and fails", func(t *testing.T) {
		fx := wikiFixture()
		fx.Content = slices.DeleteFunc(slices.Clone(fx.Content), func(c formattest.ContentCase) bool { return c.Name != "tarball" })
		if got := check(wikiRoute(), fx); !strings.Contains(got, `no content case of the route "tf.doc.get"`) {
			t.Fatalf("got %q", got)
		}
	})
	t.Run("R-ARCH-010 only a file of an artifact may hold the wiki text it carries", func(t *testing.T) {
		// The leak is in the package document, a Metadata route: naming it the wiki text of an artifact fails, and so does the leak
		// it would hide; a tarball, a Download route, may name it and passes.
		fx := wikiFixture()
		fx.Content = slices.Clone(fx.Content)
		for i := range fx.Content {
			if fx.Content[i].Name == "package document" || fx.Content[i].Name == "tarball" {
				fx.Content[i].WikiInArtifact = "the README inside the tarball is the artifact's"
			}
		}
		got := check(testformat.New(string(testformat.WithWiki), string(testformat.LeaksWiki)), fx)
		if !strings.Contains(got, `content case "package document" (route "tf.doc.get") names the wiki text of an artifact`) ||
			strings.Contains(got, `content case "tarball"`) {
			t.Fatalf("got %q", got)
		}
	})
	t.Run("R-ARCH-010 a format with wiki content may not skip the check", func(t *testing.T) {
		fx := wikiFixture()
		fx.Skip = map[formattest.Check]string{formattest.CheckWiki: "no README"}
		if got := check(testformat.With(testformat.WithWiki), fx); !strings.Contains(got, "has wiki content") {
			t.Fatalf("got %q", got)
		}
	})
}

// withWikiFacts is the test format with wiki content that no fixture seeds a sample for.
func withWikiFacts() formats.Format { return testformat.With(testformat.WithWiki) }

// wikiSearchFixture is wikiFixture with the WikiSearch case of the test format: a version of left-pad, found by a part of its README.
func wikiSearchFixture() formattest.Fixture {
	fx := wikiFixture()
	fx.WikiSearch = &formattest.WikiSearchFixture{
		Package: "left-pad", Text: "the readme of this",
		Seed: func(h *formattest.Host) error {
			return testformat.Publish(context.Background(), h, "left-pad", "1.0.0")
		},
	}
	return fx
}

// TestR_API_029_Check15HoldsTheWikiSearchToTheWikiRule: a format whose package search finds a version by its wiki text answers only the
// stored versions of the repositories asked, and with the core's rule a caller who reads the artifacts and not the wiki finds nothing by
// the text while a caller who reads both does (R-API-029, R-AUTHZ-034, R-ARCH-010). Milliseconds: one tarball of a few hundred bytes per
// host.
func TestR_API_029_Check15HoldsTheWikiSearchToTheWikiRule(t *testing.T) {
	check := func(f formats.Format, fx formattest.Fixture) string {
		return checkMessages(f, fx, formattest.CheckWiki)
	}
	t.Run("R-API-029 a format with wiki content whose search finds the seeded versions of the repository asked passes", func(t *testing.T) {
		if got := check(testformat.Finding(testformat.With(testformat.WithWiki)), wikiSearchFixture()); got != "" {
			t.Fatalf("%s", got)
		}
	})
	t.Run("R-API-029 a search that answers versions of a repository it was not asked about fails", func(t *testing.T) {
		f := testformat.Finding(testformat.New(string(testformat.WithWiki), string(testformat.WikiFindsAnyRepository)))
		if got := check(f, wikiSearchFixture()); !strings.Contains(got, "it was not asked about") {
			t.Fatalf("got %q", got)
		}
	})
	t.Run("R-API-029 a format with the search and no WikiSearch case fails", func(t *testing.T) {
		if got := check(testformat.Finding(testformat.With(testformat.WithWiki)), wikiFixture()); !strings.Contains(got, "no WikiSearch case") {
			t.Fatalf("got %q", got)
		}
	})
	t.Run("R-API-029 a format with the search and no wiki content fails", func(t *testing.T) {
		fx := wikiSearchFixture()
		fx.WikiSamples = nil
		if got := check(testformat.Finding(testformat.New()), fx); !strings.Contains(got, "has no wiki content") {
			t.Fatalf("got %q", got)
		}
	})
	t.Run("R-API-029 a WikiSearch case of a format without the search fails", func(t *testing.T) {
		if got := check(testformat.With(testformat.WithWiki), wikiSearchFixture()); !strings.Contains(got, "has no formats.ViewWikiFinder") {
			t.Fatalf("got %q", got)
		}
	})
}

// TestR_API_029_Check15HoldsTheDescriptionSearchToTheArtifacts: a format with a package view never finds a version through its
// description search (ViewAdapter.Find) by a text only its wiki holds, since the core keeps what Find found for every caller who reads
// the artifacts (R-API-029, R-AUTHZ-034, Q-API-570): the search runs over every content case's seeded repository and the
// WikiSearch case's by each wiki sample. A format without a view, or without wiki content, is not searched. Unit tier, in process,
// milliseconds: the shared fixture's tarballs of a few hundred bytes.
func TestR_API_029_Check15HoldsTheDescriptionSearchToTheArtifacts(t *testing.T) {
	check := func(f formats.Format, fx formattest.Fixture) string {
		return checkMessages(f, fx, formattest.CheckWiki)
	}
	t.Run("R-API-029 a description search that finds nothing by a wiki sample passes", func(t *testing.T) {
		if got := check(testformat.Searching(testformat.With(testformat.WithWiki)), wikiFixture()); got != "" {
			t.Fatalf("%s", got)
		}
	})
	t.Run("R-API-029 a description search that matches the README fails", func(t *testing.T) {
		f := testformat.Searching(testformat.New(string(testformat.WithWiki), string(testformat.FindsWikiText)))
		got := check(f, wikiFixture())
		if want := `the description search Find("` + testformat.ReadmeSample + `") found the versions`; !strings.Contains(got, want) {
			t.Fatalf("check 15 does not name the search:\n%s", got)
		}
	})
	t.Run("R-API-029 a format without wiki content is not searched", func(t *testing.T) {
		if got := check(testformat.Searching(testformat.New(string(testformat.FindsWikiText))), sharedFixture()); got != "" {
			t.Fatalf("%s", got)
		}
	})
}

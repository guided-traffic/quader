package view

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// hostReader is a ReferenceReader whose references are "<host>/<name>:<version>" and whose upstreams are "https://<host>"; a remote
// stores a name without a slash below "official/".
type hostReader struct{ Adapter }

func (hostReader) ReadReference(text string) (Reference, bool) {
	host, rest, ok := strings.Cut(text, "/")
	name, version, tagged := strings.Cut(rest, ":")
	return Reference{Host: host, Name: name, Version: version}, ok && tagged
}

func (hostReader) ReferencedAt(upstreamURL string, r Reference) (string, bool) {
	return r.Name, upstreamURL == "https://"+r.Host
}

func (hostReader) StoredName(_, name string) string { return name }

// TestR_HELM_022_AReferenceIsLookedForAtItsRegistryAlone: where a chart's image may be held (ADR-938): at an address of the
// installation the repository the name says, a virtual one's members in their order when the caller may read it, a repository of another
// format or no repository nowhere; at any other address the remotes of that registry, those of the chart's projects first; never a
// repository with the same name in it and another upstream.
func TestR_HELM_022_AReferenceIsLookedForAtItsRegistryAlone(t *testing.T) {
	a, b := repoOf("npm-a", repository.Local), repoOf("npm-b", repository.Local)
	all := repository.Assemble(repoOf("npm-all", repository.Virtual), []repository.Repository{b, a}, nil, 0)
	hidden := repository.Assemble(repoOf("npm-outer", repository.Virtual), []repository.Repository{a}, nil, 0)
	files := repoOf("files", repository.Local)
	files.Format = "generic"
	topo := NewTopology([]repository.Repository{a, b, all, hidden, files})
	sc := Scope{topo: topo, virtualReadable: map[int64]bool{idOf(topo, "npm-all"): true}}
	remotes := []upstreamOf{
		{repo: 21, name: qname.Repo{Project: "aaa", Key: "hub"}, url: "https://hub.example"},
		{repo: 22, name: qname.Repo{Project: "it", Key: "hub"}, url: "https://hub.example"},
		{repo: 23, name: qname.Repo{Project: "it", Key: "other"}, url: "https://other.example"},
	}
	req := ReferenceRequest{Format: "npm", Origins: []string{"https://quader.example", "https://edge.example"}, Near: []string{"it"}}
	idA, idB := idOf(topo, "npm-a"), idOf(topo, "npm-b")
	for text, want := range map[string][]place{
		"quader.example/it/npm-a/team/web:1":  {{idA, "team/web"}},
		"edge.example/it/npm-a/web:1":         {{idA, "web"}},
		"quader.example/it/npm-all/web:1":     {{idB, "web"}, {idA, "web"}},
		"quader.example/it/npm-outer/web:1":   nil,
		"quader.example/it/files/web:1":       nil,
		"quader.example/it/npm-missing/web:1": nil,
		"quader.example/web:1":                nil,
		"hub.example/team/web:1":              {{22, "team/web"}, {21, "team/web"}},
		"other.example/team/web:1":            {{23, "team/web"}},
		"unknown.example/team/web:1":          nil,
	} {
		r, ok := hostReader{}.ReadReference(text)
		if !ok {
			t.Fatalf("%s is no reference of the test", text)
		}
		if got := sc.places(hostReader{}, req, r, remotes); !slices.Equal(got, want) {
			t.Errorf("%s: %v, want %v", text, got, want)
		}
	}
}

// foldLower is the name rule of the test's format: names in lower case.
type foldLower struct{}

func (foldLower) Normalize(name string) (string, bool) { return strings.ToLower(name), name != "" }

// TestR_REPO_005_AReferenceThroughAVirtualRepositoryIsPlacedWhereItsPatternsAdmitTheMember (formats/oci.md Q-OCI-29060): a reference at a
// virtual repository's address is looked for in each member under whose names the repository's patterns admit it, an official image in the
// Docker Hub member in either spelling, and never in a member the view does not hold. No database, no data, microseconds.
func TestR_REPO_005_AReferenceThroughAVirtualRepositoryIsPlacedWhereItsPatternsAdmitTheMember(t *testing.T) {
	reg := catalog.NewRegistry()
	reg.Register(catalog.Entry{
		Facts: catalog.Facts{ID: "img", Classes: []catalog.Class{catalog.Local, catalog.Remote, catalog.Virtual}, Layout: "img", PatternSubject: catalog.SubjectName, PackageNames: true},
		Names: foldLower{},
		Spellings: func(upstream, name string) (string, string) {
			if upstream != "https://hub.test" {
				return name, ""
			}
			short := strings.TrimPrefix(name, "library/")
			return "library/" + short, map[bool]string{true: name, false: short}[name == short]
		},
	})
	id := int64(0)
	build := func(key string, class repository.Class, doc string) repository.Repository {
		t.Helper()
		id++
		r, err := repository.Build(id, 1, qr(key), class, "img", []byte(doc), reg)
		if err != nil {
			t.Fatal(err)
		}
		r.Lifecycle = repository.Active
		return r
	}
	own := build("own", repository.Local, `{}`)
	hub := build("hub", repository.Remote, `{"remote":{"url":"https://hub.test"}}`)
	for _, c := range []struct{ patterns, name, held string }{
		{`{"includePatterns":["library/busybox"]}`, "busybox", "hub"},
		{`{"includePatterns":["library/busybox"]}`, "library/busybox", "own hub"},
		{`{"excludePatterns":["library/busybox"]}`, "busybox", "own"},
		{`{"excludePatterns":["library/busybox"]}`, "library/busybox", ""},
		{`{}`, "busybox", "own hub"},
	} {
		all := repository.Assemble(build("all", repository.Virtual, c.patterns), []repository.Repository{own, hub}, nil, 0)
		for _, known := range [][]repository.Repository{{own, hub, all}, {own, all}} {
			topo := NewTopology(known)
			sc := Scope{topo: topo, virtualReadable: map[int64]bool{idOf(topo, "all"): true}}
			var want []place
			for _, k := range strings.Fields(c.held) {
				if m := idOf(topo, k); m != 0 {
					want = append(want, place{m, c.name})
				}
			}
			if got := sc.ownPlaces(hostReader{}, "img", qr("all").String()+"/"+c.name); !slices.Equal(got, want) {
				t.Errorf("%s under %s with %d repositories known is looked for in %v, want %v", c.name, c.patterns, len(known), got, want)
			}
		}
	}
}

// noReferences are the adapters of an installation whose formats no document names.
type noReferences struct{ Adapters }

func (noReferences) For(string) (Adapter, bool) { return nil, false }

// TestR_HELM_022_AFormatWithoutReferencesHoldsNone: nothing is read for a format whose adapter reads no references.
func TestR_HELM_022_AFormatWithoutReferencesHoldsNone(t *testing.T) {
	s := &Service{adapters: noReferences{}}
	got, err := s.Referenced(context.Background(), Scope{}, ReferenceRequest{Format: "npm", Texts: []string{"a", "b"}})
	if err != nil || len(got) != 2 || got[0] != nil || got[1] != nil {
		t.Errorf("%v, %v", got, err)
	}
}

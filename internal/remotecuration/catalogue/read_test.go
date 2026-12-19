package catalogue

import (
	"context"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// readingCatalogue is fakeCatalogue with a reader of lookups: "get <name>[@<version>]" names <name>, a name with a space is no name,
// and every name is read in lower case; "listed-nowhere" is answered from indexes, "unread" from none, naming the suite stable as the
// first to read, until read is set, and "next-unread" from the indexes read, naming the root 10/AppStream/x86_64/os as the next.
type readingCatalogue struct {
	fakeCatalogue
	bases []string
	read  bool
}

func (c *readingCatalogue) ReadLookup(base *url.URL, text string) (discover.Typed, error) {
	c.bases = append(c.bases, base.String())
	text = strings.TrimPrefix(text, "get ")
	name, version, _ := strings.Cut(text, "@")
	if strings.Contains(name, " ") {
		return discover.Typed{}, errs.E(errs.Invalid, errs.CodeValidation, "no name", errs.WithFields(errs.FieldError{Pointer: "/name"}))
	}
	return discover.Typed{Name: strings.ToLower(name), Version: version}, nil
}

func (c *readingCatalogue) Package(ctx context.Context, u discover.Upstream, name string, rq discover.VersionsRequest) (discover.PackageInfo, error) {
	if _, _, err := u.Document(ctx, name, ""); err != nil {
		return discover.PackageInfo{}, err
	}
	switch name {
	case "listed-nowhere":
		return discover.PackageInfo{Indexed: true, IndexesRead: true}, nil
	case "next-unread":
		return discover.PackageInfo{Indexed: true, IndexesRead: true, NextIndex: []string{"10", "AppStream", "x86_64", "os"}}, nil
	case "unread":
		if !c.read {
			return discover.PackageInfo{Indexed: true, NextIndex: []string{"stable"}}, nil
		}
	}
	all := []discover.VersionFacts{{Version: "2.0.0"}, {Version: "1.2.0"}, {Version: "1.1.0"}}
	info := discover.PackageInfo{Found: true, Name: name}
	info.Versions, info.Total, info.Cursor, info.Done = discover.PageVersions(all, rq)
	return info, nil
}

// TestR_CUR_029_ALookupIsReadBeforeTheGuardAndShowsTheVersionItNames: the engine reads a lookup's text as the format does before the
// search guard and before any request: the guard is asked about the name read, a text of no shape reaches no upstream, and the version
// the text names filters the first page and is answered as asked (Q-CUR-286, Q-CUR-288). A fake format and a fake upstream in process;
// microseconds, no data.
func TestR_CUR_029_ALookupIsReadBeforeTheGuardAndShowsTheVersionItNames(t *testing.T) {
	ctx := context.Background()
	tgt := Target{RepoID: 7, Repo: "it/remote", Format: "npm", Upstream: "https://registry.example/"}
	cat := &readingCatalogue{}
	l := &heldLender{}
	var guarded []string
	e, err := New(Options{
		Catalogues: func(string) (discover.Catalogue, bool) { return cat, true },
		Lender:     l, Settings: defaults, Now: time.Now,
		Withheld: func(_ context.Context, _ int64, term string) (bool, error) {
			guarded = append(guarded, term)
			return term == "secret", nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	p, err := e.Package(ctx, tgt, "get Acme@1.2", discover.VersionsRequest{})
	if err != nil || !p.Found || p.Name != "acme" || p.Asked != "1.2" || p.Total != 1 || p.Versions[0].Version != "1.2.0" {
		t.Fatalf("the lookup of get Acme@1.2: %+v %v, want acme with 1.2.0 asked as 1.2", p, err)
	}
	if p, err := e.Package(ctx, tgt, "get acme@1.2", discover.VersionsRequest{Filter: "2.0.0"}); err != nil || p.Asked != "" || p.Total != 1 || p.Versions[0].Version != "2.0.0" {
		t.Errorf("a filter of the person's own wins over the version the text names: %+v %v", p, err)
	}
	if p, err := e.Package(ctx, tgt, "get Secret", discover.VersionsRequest{}); err != nil || !p.Guarded {
		t.Errorf("the lookup of get Secret: %+v %v, want it guarded as secret", p, err)
	}
	if !slices.Contains(guarded, "secret") || slices.Contains(guarded, "get Secret") {
		t.Errorf("the guard was asked %q, want the name read", guarded)
	}
	if _, err := e.Package(ctx, tgt, "get two words", discover.VersionsRequest{}); code(err) != errs.CodeValidation {
		t.Errorf("a text of no shape: %v, want validation_failed", err)
	}
	if sent := l.sentNames(); slices.ContainsFunc(sent, func(s string) bool { return s != "acme" }) {
		t.Errorf("the upstream received %q, want acme alone", sent)
	}
	if !slices.Contains(cat.bases, "https://registry.example/") {
		t.Errorf("the reader was handed %q, want the upstream's URL", cat.bases)
	}
}

// TestR_CUR_007_ANameNoIndexListsIsNotCalledAbsentFromTheUpstream: a format that answers from the indexes Quader holds, whose upstream
// looks no name up, answers a miss with 404 catalogue_not_indexed and whether any index is read, never catalogue_not_found
// (Q-CUR-287); the answer names the next level whose index is not read, as the read of the index spells it, whether or not another is
// read (Q-CUR-297, Q-CUR-301), and the miss is not kept, so the lookup after the read finds the package. A fake format in process;
// microseconds, no data.
func TestR_CUR_007_ANameNoIndexListsIsNotCalledAbsentFromTheUpstream(t *testing.T) {
	ctx := context.Background()
	tgt := Target{RepoID: 7, Repo: "it/deb-remote", Format: "deb", Upstream: "https://deb.example/"}
	cat := &readingCatalogue{}
	e := newEngine(t, cat, &fakeLender{}, defaults(), time.Now)
	for _, c := range []struct {
		name  string
		read  bool
		index any
	}{
		{"listed-nowhere", true, nil},
		{"unread", false, "stable"},
		{"next-unread", true, "10/AppStream/x86_64/os"},
	} {
		_, err := e.Package(ctx, tgt, c.name, discover.VersionsRequest{})
		ee, ok := errs.As(err)
		if !ok || ee.Code != errs.CodeCatalogueNotIndexed || ee.Status() != 404 || ee.Extensions["indexesRead"] != c.read ||
			strings.Contains(ee.Detail, "does not have") {
			t.Errorf("the lookup of %s: %v, want 404 catalogue_not_indexed with indexesRead %v", c.name, err, c.read)
		}
		if ok && ee.Extensions["index"] != c.index {
			t.Errorf("the lookup of %s names the next index %v, want %v", c.name, ee.Extensions["index"], c.index)
		}
	}
	cat.read = true
	if p, err := e.Package(ctx, tgt, "unread", discover.VersionsRequest{}); err != nil || !p.Found {
		t.Errorf("the lookup after the index was read: %+v %v, want the package: a miss from the indexes is not kept", p, err)
	}
}

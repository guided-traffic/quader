package formathost

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/composer"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/repository"
)

// rowItems is an item store whose rows name the versions of its map, by path, and that counts the reads of them.
type rowItems struct {
	ItemOps
	versions map[string]string
	reads    int
}

func (s *rowItems) RowVersions(_ context.Context, _ items.RepoRef, paths []string) (map[string]string, error) {
	s.reads++
	out := map[string]string{}
	for _, p := range paths {
		if v := s.versions[p]; v != "" {
			out[p] = v
		}
	}
	return out, nil
}

// underHash is a remote of the format composer that delivers 1.0.0 of acme/held alone, its host over the engine, and the paths of four
// stored archives: under a hash the blocked, the allowed and the one whose row names no version, and one whose address names its version.
func underHash(t *testing.T, e RemoteEngine) (h *Host, store *rowItems, repo repository.Repository, paths [4]string) {
	t.Helper()
	token := strings.Repeat("0a", 20) + ".zip"
	for i, digit := range []string{"1", "2", "3"} {
		paths[i] = "dist/acme/held/h-" + strings.Repeat(digit, 40) + "/" + token
	}
	paths[3] = "dist/acme/held/1.0.0/" + token
	store = &rowItems{versions: map[string]string{paths[0]: "2.0.0", paths[1]: "1.0.0", paths[3]: "1.0.0"}}
	repo, err := repository.Build(7, 1, qr("composer-remote"), repository.Remote, "composer", []byte(`{"remote":{"url":"https://upstream.example.org/"}}`), nil)
	if err != nil {
		t.Fatal(err)
	}
	allow := rules.Rule{Kind: remotecuration.KindVersion, Name: "acme/held", Version: "1.0.0", Effect: remotecuration.Allow}
	if repo, err = repository.WithRules(repo, remotecuration.OnlyAllowed, []rules.Rule{allow}, rules.Canon{}); err != nil {
		t.Fatal(err)
	}
	h = backgroundTestHost(t, e, linkRepos{by: map[qname.Repo]repository.Repository{repo.Name: repo}})
	h.o.Items, h.o.Decider, h.o.Formats = store, &fakeDecider{}, func(string) (formats.Format, bool) { return composer.New(), true }
	return h, store, repo, paths
}

// TestR_COMPOSER_027_AMembersStoredArchiveIsDecidedByTheVersionOfItsRow: at the serve point of a virtual repository, the stored archive of a
// remote member whose address holds a hash is decided by the version its row names, with the member's rules; a row that names none is
// refused where the rules go by the version. An archive whose address names its version reads no row. Unit, microseconds, no data.
func TestR_COMPOSER_027_AMembersStoredArchiveIsDecidedByTheVersionOfItsRow(t *testing.T) {
	h, store, repo, paths := underHash(t, nil)
	rq := testRequest(formats.Download)
	rq.Repo = &repository.Repository{ID: "42", Name: qr("composer-v"), Class: repository.Virtual, Format: "composer"}
	h.Begin(rq)
	ref := formats.RepoRef{ID: 7, Name: repo.Name, Class: formats.Remote, Format: "composer"}
	for i, c := range []struct {
		name  string
		want  func(error) bool
		reads int
	}{
		{"a version the rules refuse", errs.IsRuleRefusal, 1},
		{"a version the rules deliver", func(err error) bool { return err == nil }, 1},
		{"a row that names no version", func(err error) bool { return errs.KindOf(err) == errs.NotFound }, 1},
		{"an address that names its version", func(err error) bool { return err == nil }, 0},
	} {
		store.reads = 0
		_, err := h.checks(rq.Context(), rq, ref, items.Item{ID: 1, Path: paths[i], Kind: items.KindFile}, true)
		if !c.want(err) || store.reads != c.reads {
			t.Errorf("%s: %v after %d reads of its row, want the decision of its version after %d", c.name, err, store.reads, c.reads)
		}
	}
}

// lostArchive is an engine that holds an archive whose object is lost and counts the documents the format asks for to fetch it again.
type lostArchive struct {
	lostEngine
	documents int
}

var errNoDocument = errors.New("no document")

func (e *lostArchive) Metadata(context.Context, proxy.Request) (*proxy.Document, error) {
	e.documents++
	return nil, errNoDocument
}

// TestR_COMPOSER_027_ALostArchiveIsFilledAgainByTheVersionOfItsRow: of an archive whose object is lost and whose address holds a hash, the
// upstream is asked again only where the remote's rules deliver the version its row names. Unit, microseconds, no data.
func TestR_COMPOSER_027_ALostArchiveIsFilledAgainByTheVersionOfItsRow(t *testing.T) {
	for i, want := range []int{0, 1} {
		e := &lostArchive{lostEngine: lostEngine{lost: errs.ContentMissing("", nil)}}
		h, _, repo, paths := underHash(t, e)
		rq := testRequest(formats.Download)
		rq.Repo = &repo
		h.Begin(rq)
		err := (&remote{h: h, e: e}).Artifact(rq.Context(), rq, formats.Path{Path: paths[i]}, formats.Digests{}, &ownBody{h: http.Header{}})
		if e.documents != want || errs.IsRuleRefusal(err) != (want == 0) {
			t.Errorf("%s: %v after %d documents, want %d", paths[i], err, e.documents, want)
		}
	}
}

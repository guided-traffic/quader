package rawfiles

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/api/edge/edgetest"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/files"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/limits"
	"github.com/guided-traffic/quader/internal/qname"
)

// levelDecider decides as the decision point does on an unlisted repository (authz, R-GENERIC-018): a caller who reads only by the
// level (lister false) reads every file and no listing, which is refused as a missing path; a member (lister true) reads both.
type levelDecider struct {
	authz.Decider
	lister bool
}

func (d *levelDecider) Begin(context.Context, authz.Subject, ...qname.Repo) (*authz.Index, error) {
	return new(authz.Index), nil
}

func (d *levelDecider) DecideOn(_ context.Context, _ *authz.Index, _ authz.Subject, c authz.Coordinate) authz.Decision {
	if c.Listing && !d.lister {
		return authz.Decision{Outcome: authz.DenyHidden, Reason: authz.ReasonUnlisted}
	}
	return authz.Decision{Outcome: authz.Allow}
}

func (d *levelDecider) PathsAllowedOn(_ context.Context, _ *authz.Index, _ authz.Subject, base authz.Coordinate, _ authz.Action, paths []string, _ authz.Classifier) ([]bool, error) {
	out := make([]bool, len(paths))
	for i := range out {
		out[i] = d.lister || !base.Listing
	}
	return out, nil
}

// tree serves the items of a map by path.
type tree struct {
	store
	at map[string]items.Item
}

func (t *tree) Live(_ context.Context, _ items.RepoRef, path string) (items.Item, bool, error) {
	it, ok := t.at[path]
	return it, ok, nil
}

func (t *tree) Usable(_ context.Context, it items.Item) (items.Item, error) { return it, nil }

func (t *tree) Children(context.Context, items.RepoRef, items.ChildrenQuery, items.Visibility) (items.ChildrenPage, error) {
	return items.ChildrenPage{Items: []items.Child{{Path: "tools", Kind: items.KindFolder}}}, nil
}

// answer is what a client sees of a response: status, headers and body.
type answer struct {
	status int
	header http.Header
	body   string
}

func ask(t *testing.T, d *levelDecider, st files.Items, method, target, accept string) (answer, bool) {
	t.Helper()
	svc, err := files.New(files.Options{Items: st, Repos: repos{}})
	if err != nil {
		t.Fatal(err)
	}
	charge := &limits.Charge{}
	req := httptest.NewRequest(method, target, nil)
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	req = req.WithContext(limits.WithCharge(req.Context(), charge))
	rec := httptest.NewRecorder()
	New(Options{Service: svc, Decider: d, Paging: edgetest.Paging(config.API{})}).ServeHTTP(rec, req)
	return answer{status: rec.Code, header: rec.Header(), body: rec.Body.String()}, charge.Refused()
}

// TestR_BAS_018_AListingNamesAcceptInItsVary: the listing of a folder is JSON or HTML by the Accept header, and both forms say so, so
// that a Bastion keeps them apart. Unit, milliseconds, a listing of one folder.
func TestR_BAS_018_AListingNamesAcceptInItsVary(t *testing.T) {
	folder := &tree{at: map[string]items.Item{}}
	for accept, want := range map[string]string{"": "application/json", "text/html": "text/html"} {
		got, _ := ask(t, &levelDecider{lister: true}, folder, http.MethodGet, "/files/it/generic-local/", accept)
		if got.status != http.StatusOK || !strings.HasPrefix(got.header.Get("Content-Type"), want) || !slices.Contains(got.header.Values("Vary"), "Accept") {
			t.Fatalf("Accept %q: %d %q, Vary %q", accept, got.status, got.header.Get("Content-Type"), got.header.Values("Vary"))
		}
	}
}

// TestR_GENERIC_018_AnUnlistedRepositoryAnswersALevelReaderOnlyAFile: a caller who reads an unlisted repository only by its level gets
// a file by its exact path, with GET and HEAD as today; every other path - the root, a folder with and without its slash, a missing
// file, a missing folder, as JSON and as HTML - answers what the same path answers in a repository that holds nothing, byte for byte,
// and counts as a refused request (R-LIM-008). A member gets the redirect of a folder and the listing, and a miss is no refusal.
func TestR_GENERIC_018_AnUnlistedRepositoryAnswersALevelReaderOnlyAFile(t *testing.T) {
	var sum blob.Digest
	sum[0] = 7
	file := items.Item{ID: 3, RepoID: 5, Repository: qr("generic-local"), Path: "tools/x.bin", Kind: items.KindFile, Size: 3, Digest: sum, SHA512: make([]byte, 64)}
	full := &tree{store: store{body: []byte("abc")}, at: map[string]items.Item{
		"tools":       {ID: 2, RepoID: 5, Repository: qr("generic-local"), Path: "tools", Kind: items.KindFolder},
		"tools/x.bin": file,
	}}
	empty := &tree{at: map[string]items.Item{}}
	level := &levelDecider{}
	const base = "/files/it/generic-local/"

	t.Run("R-GENERIC-018 the file answers by its exact path, GET and HEAD", func(t *testing.T) {
		for _, m := range []string{http.MethodGet, http.MethodHead} {
			got, refused := ask(t, level, full, m, base+"tools/x.bin", "")
			if got.status != http.StatusOK || refused || got.header.Get("ETag") == "" || (m == http.MethodGet && got.body != "abc") {
				t.Fatalf("%s: status %d, refused %v, ETag %q, body %q", m, got.status, refused, got.header.Get("ETag"), got.body)
			}
		}
	})
	walk := []string{"", "tools", "tools/", "tools/x.bin/", "missing.bin", "missing/", "tools/missing.bin"}
	for _, p := range walk {
		for _, m := range []string{http.MethodGet, http.MethodHead} {
			for _, accept := range []string{"", "text/html"} {
				name := strings.TrimSpace(m + " /" + p + " " + accept)
				t.Run("R-GENERIC-018 a level reader's "+name+" is a missing path", func(t *testing.T) {
					got, refused := ask(t, level, full, m, base+p, accept)
					want, _ := ask(t, level, empty, m, base+p, accept)
					if got.status != http.StatusNotFound {
						t.Fatalf("status %d, body %s", got.status, got.body)
					}
					if !reflect.DeepEqual(got, want) {
						t.Fatalf("the answer differs from the one of a repository that holds nothing:\n got %+v\nwant %+v", got, want)
					}
					if !refused {
						t.Fatal("not counted as a refused request")
					}
				})
			}
		}
	}
	member := &levelDecider{lister: true}
	t.Run("R-GENERIC-018 a member is redirected to a folder's listing and lists it", func(t *testing.T) {
		got, refused := ask(t, member, full, http.MethodGet, base+"tools", "")
		if got.status != http.StatusMovedPermanently || got.header.Get("Location") != base+"tools/" || refused {
			t.Fatalf("status %d, Location %q, refused %v", got.status, got.header.Get("Location"), refused)
		}
		got, _ = ask(t, member, full, http.MethodGet, base, "")
		if got.status != http.StatusOK || !strings.Contains(got.body, `"tools"`) {
			t.Fatalf("listing: status %d, body %s", got.status, got.body)
		}
	})
	t.Run("R-GENERIC-018 a member's miss is no refused request", func(t *testing.T) {
		got, refused := ask(t, member, full, http.MethodGet, base+"missing.bin", "")
		if got.status != http.StatusNotFound || refused {
			t.Fatalf("status %d, refused %v", got.status, refused)
		}
	})
}

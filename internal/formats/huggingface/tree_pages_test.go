package huggingface

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/huggingface/rows"
)

// lowerTreePage lowers the bound of a tree's page for the test.
func lowerTreePage(t *testing.T, n int) {
	t.Helper()
	before := treePageBytes
	treePageBytes = n
	t.Cleanup(func() { treePageBytes = before })
}

// localTree is a kit host of a local repository whose one commit, keptCommit on main, lists the paths, without content.
func localTree(t *testing.T, paths ...string) *formattest.Host {
	t.Helper()
	st := &memStore{}
	h := formattest.NewHost(Format{}, formattest.HostOptions{
		Class: formats.Local, Data: st, Uploads: newMemUploads(1024, 64<<10), Resolver: proceedResolver{}, XetTokens: fixedXetTokens{},
	})
	if err := seedLocal(testModel, keptCommit)(h); err != nil {
		t.Fatal(err)
	}
	for _, c := range st.local().commits {
		c.c.Files = make([]rows.LocalFile, len(paths))
		for i, p := range paths {
			c.c.Files[i] = rows.LocalFile{Path: p, Size: 1, SHA256: [32]byte{byte(i >> 8), byte(i)}}
		}
	}
	return h
}

// treePages follows the pages of a tree from path by their Link, as a client does, and returns the bodies and the addresses of the pages
// after the first.
func treePages(t *testing.T, h *formattest.Host, path string) (bodies [][]byte, next []*url.URL) {
	t.Helper()
	base := repoBase(t, h)
	for len(bodies) <= MaxListingPages {
		resp := get(t, h, http.MethodGet, path)
		if resp.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", path, resp.Code, resp.Body)
		}
		bodies = append(bodies, resp.Body.Bytes())
		head := get(t, h, http.MethodHead, path)
		if !slices.Equal(head.Header().Values("Link"), resp.Header().Values("Link")) || head.Header().Get("ETag") != resp.Header().Get("ETag") {
			t.Errorf("%s: a HEAD answers Link %q and a GET %q", path, head.Header().Values("Link"), resp.Header().Values("Link"))
		}
		target := nextLink(resp.Header().Values("Link"))
		if target == "" {
			return bodies, next
		}
		rest, ok := strings.CutPrefix(target, base)
		if !ok {
			t.Fatalf("the next page is %s, not on the repository %s", target, base)
		}
		u, err := url.Parse(target)
		if err != nil {
			t.Fatal(err)
		}
		next, path = append(next, u), rest
	}
	t.Fatal("the pages do not end")
	return nil, nil
}

// repoBase is the address of the host's repository, as its Link to a file's token route names it.
func repoBase(t *testing.T, h *formattest.Host) string {
	t.Helper()
	rq, err := h.NewRequest(ctxBackground(), http.MethodGet, "api/models/"+testModel, nil)
	if err != nil {
		t.Fatal(err)
	}
	return repoURL(rq)
}

// entriesOf are the entries of a page's body.
func entriesOf(t *testing.T, body []byte) []Entry {
	t.Helper()
	var out []Entry
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("%v: %.200s", err, body)
	}
	return out
}

// pathsOf are the paths of the pages together, in their order.
func pathsOf(t *testing.T, bodies [][]byte) []string {
	t.Helper()
	var out []string
	for _, b := range bodies {
		for _, e := range entriesOf(t, b) {
			out = append(out, e.Path)
		}
	}
	return out
}

// TestR_HF_005_ATreeLongerThanAPageIsAnsweredInPagesARemoteReads: the tree of a commit whose entries pass the bound of a page is answered
// in pages, each within the bound and with the Link to the next by the commit, also when the request names the branch; the remote of another
// Quader reads each page as it reads its upstream's, and the pages together are the listing. Unit tier, milliseconds; 40 rows without
// content, 8 KB of text, the bound lowered.
func TestR_HF_005_ATreeLongerThanAPageIsAnsweredInPagesARemoteReads(t *testing.T) {
	lowerTreePage(t, 2<<10)
	var want []string
	for i := range 40 {
		want = append(want, fmt.Sprintf("data/train-%05d-of-00040.parquet", i))
	}
	h := localTree(t, want...)

	bodies, next := treePages(t, h, ListingPath(testModel, keptCommit)+"?recursive=true")
	if len(bodies) < 2 {
		t.Errorf("%d entries of %d bytes are one page; a page holds at most %d bytes", len(want), len(bodies[0]), treePageBytes)
	}
	if got := pathsOf(t, bodies); !slices.Equal(got, want) {
		t.Errorf("the pages list %q", got)
	}
	self, err := url.Parse(repoBase(t, h) + ListingPath(testModel, keptCommit) + "?recursive=true")
	if err != nil {
		t.Fatal(err)
	}
	listed := 0
	for i, body := range bodies {
		if len(body) > treePageBytes {
			t.Errorf("page %d has %d bytes, more than %d", i, len(body), treePageBytes)
		}
		var link []string
		if i < len(next) {
			link = []string{"<" + next[i].String() + `>; rel="next"`}
			if q := next[i].Query(); q.Get("recursive") != "true" || q.Get("cursor") != strconv.Itoa(len(pathsOf(t, bodies[:i+1]))) {
				t.Errorf("page %d names the next as %s", i, next[i])
			}
		}
		m := readMeter(t.Context())
		stored, err := convertPage(m, body, link, self)
		if err != nil {
			t.Fatalf("page %d as a remote reads it: %v", i, err)
		}
		cursor, err := walkPage(stored, listed, func(Entry) error { listed++; return nil })
		m.Release()
		if err != nil {
			t.Fatal(err)
		}
		if i < len(next) {
			if cursor != next[i].Query().Get("cursor") {
				t.Errorf("a remote reads the cursor %q of page %d", cursor, i)
			}
			self = next[i]
		}
	}

	byBranch, named := treePages(t, h, "api/models/"+testModel+"/tree/main?recursive=true")
	if got := pathsOf(t, byBranch); !slices.Equal(got, want) {
		t.Errorf("the pages by the branch list %q", got)
	}
	for _, u := range named {
		if !strings.HasSuffix(u.EscapedPath(), "/"+ListingPath(testModel, keptCommit)) {
			t.Errorf("a page by the branch names %s, not the commit's tree", u)
		}
	}
}

// TestR_HF_005_TheChildrenOfAFolderArePagedByTheAnswersEntries: the pages of a tree without recursive, and of one of a folder whose name
// a path escapes, are the one page a larger bound answers, entry for entry; an entry longer than the bound is a page of its own. Unit tier,
// milliseconds; 42 rows without content, 6 KB of text, the bound lowered.
func TestR_HF_005_TheChildrenOfAFolderArePagedByTheAnswersEntries(t *testing.T) {
	var paths []string
	for i := range 20 {
		paths = append(paths, fmt.Sprintf("big set/part-%02d.bin", i))
	}
	for i := range 11 {
		paths = append(paths, fmt.Sprintf("big set/dir-%02d/a.bin", i), fmt.Sprintf("big set/dir-%02d/b.bin", i))
	}
	h := localTree(t, paths...)
	for _, path := range []string{"", "?recursive=false", "/big%20set", "/big%20set?recursive=true", "/big%20set/part-03.bin"} {
		path = ListingPath(testModel, keptCommit) + path
		whole, next := treePages(t, h, path)
		if len(whole) != 1 || len(next) != 0 {
			t.Fatalf("%s: %d pages within the bound", path, len(whole))
		}
		for _, bound := range []int{1, 1 << 10} {
			lowerTreePage(t, bound)
			bodies, _ := treePages(t, h, path)
			if got, want := pathsOf(t, bodies), pathsOf(t, whole); !slices.Equal(got, want) {
				t.Errorf("%s: the pages of %d bytes list %q, want %q", path, bound, got, want)
			}
			if want := len(pathsOf(t, whole)); bound == 1 && len(bodies) != want {
				t.Errorf("%s: %d pages, want one for each of %d entries", path, len(bodies), want)
			}
		}
		treePageBytes = MaxDocumentBytes - 64<<10
	}
}

// TestR_HF_005_ACursorQuaderDidNotWriteIsRefused: a cursor that is no number of entries of the answer before a page answers 400, on a
// listing of several pages and on one of a single page. Unit tier, milliseconds; 12 rows without content.
func TestR_HF_005_ACursorQuaderDidNotWriteIsRefused(t *testing.T) {
	const files = 12
	var paths []string
	for i := range files {
		paths = append(paths, fmt.Sprintf("part-%02d.bin", i))
	}
	h := localTree(t, paths...)
	for _, bound := range []int{1 << 10, treePageBytes} {
		lowerTreePage(t, bound)
		for _, c := range []string{"", "abc", "0", "-1", "%2B3", "03", "99999999999999999999", strconv.Itoa(files), strconv.Itoa(files + 1)} {
			resp := get(t, h, http.MethodGet, ListingPath(testModel, keptCommit)+"?recursive=true&cursor="+c)
			if resp.Code != http.StatusBadRequest || !strings.Contains(resp.Body.String(), "The cursor names no page of this listing.") ||
				resp.Header().Get("Link") != "" {
				t.Errorf("cursor=%s: %d %.200s", c, resp.Code, resp.Body)
			}
		}
		if resp := get(t, h, http.MethodGet, ListingPath(testModel, keptCommit)+"/part-03.bin?cursor=1"); resp.Code != http.StatusBadRequest {
			t.Errorf("a cursor on the tree of a file: %d", resp.Code)
		}
	}
}

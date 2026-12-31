package huggingface

import (
	"bytes"
	"crypto/sha1" //nolint:gosec // Git's object ids
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"iter"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/pjbgf/sha1cd"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/huggingface/rows"
)

// listingOfPaths is a listing of files with the given paths, a path that ends in "/" as the entry of a folder.
func listingOfPaths(paths ...string) *Listing {
	l := &Listing{Commit: keptCommit, byPath: map[string]int{}}
	for _, p := range paths {
		e := Entry{Type: entryFile, OID: strings.Repeat("a", 40), Size: 1, Path: p}
		if folder, ok := strings.CutSuffix(p, "/"); ok {
			e = Entry{Type: entryDirectory, OID: strings.Repeat("b", 40), Path: folder}
		}
		l.byPath[e.Path] = len(l.Entries)
		l.Entries = append(l.Entries, e)
	}
	return l
}

// TestR_HF_005_OnePassOverTheListingAnswersEveryPath: a form of 1,000 paths the listing has no entry of is answered by one pass over the
// listing's entries, which ends at the entry that decides the last of them, and a form of entries alone by none. The answer names each path
// once, in the form's order: a file, a folder with an entry, a folder that only deeper paths name, and no path the commit lacks. Unit
// tier, milliseconds; 5,000 entries made in memory.
func TestR_HF_005_OnePassOverTheListingAnswersEveryPath(t *testing.T) {
	const entries = 5_000
	paths := make([]string, 0, entries)
	for i := range entries {
		paths = append(paths, fmt.Sprintf("d%04d/sub/f.bin", i))
	}
	l := listingOfPaths(paths...)
	read := func(form []string) (answered, visited int) {
		t.Helper()
		var counted iter.Seq[Entry] = func(yield func(Entry) bool) {
			for _, e := range l.Entries {
				if visited++; !yield(e) {
					return
				}
			}
		}
		m := readMeter(t.Context())
		defer m.Release()
		if err := l.pathsInfo(m, form, counted, func(Entry) error { answered++; return nil }); err != nil {
			t.Fatal(err)
		}
		return answered, visited
	}
	form := func(format string) []string {
		out := make([]string, 0, MaxPathsInfoPaths)
		for i := range MaxPathsInfoPaths {
			out = append(out, fmt.Sprintf(format, i))
		}
		return out
	}
	for name, c := range map[string]struct {
		form              []string
		answered, visited int
	}{
		"paths the commit lacks": {form("none%04d"), 0, entries},
		"folders of the start":   {form("d%04d/sub"), MaxPathsInfoPaths, MaxPathsInfoPaths},
		"files":                  {form("d%04d/sub/f.bin"), MaxPathsInfoPaths, 0},
	} {
		if answered, visited := read(c.form); answered != c.answered || visited != c.visited {
			t.Errorf("1,000 %s: %d answered over %d entries, want %d over %d", name, answered, visited, c.answered, c.visited)
		}
	}

	// Folders one inside another, as many as a path has room for: the way up to the one an entry lies below is a few looks from the deepest.
	chain := make([]string, 512)
	encloses := make([]int, len(chain))
	for i := range chain {
		chain[i], encloses[i] = strings.Repeat("a/", i+1), i-1
	}
	jumps := jumpsOver(encloses)
	for common := range 2 * len(chain) {
		at, looks := enclosing(chain, jumps, len(chain)-1, common)
		if at != common/2-1 || looks > 10 {
			t.Fatalf("%d bytes alike: prefix %d after %d looks, want %d after at most 10", common, at, looks, common/2-1)
		}
	}

	l = listingOfPaths("z.txt", "a/", "a/b/c/d.txt", "a-b/x", "a/b.txt", "q/r/s/t")
	for _, c := range []struct{ form, want []string }{
		{[]string{"z.txt", "a", "a/b/c", "a/b", "nope", "a/b", "z.txt"}, []string{"file z.txt", "directory a", "directory a/b/c", "directory a/b"}},
		{[]string{"q/r/s/t/u", "q/r/x", "q", "q/r/s", "a-"}, []string{"directory q", "directory q/r/s"}},
		{[]string{"a/b/", "/a", "a//b", "", ".", "z.txt/"}, nil},
		{nil, nil},
	} {
		var got []string
		m := readMeter(t.Context())
		if err := l.PathsInfo(m, c.form, func(e Entry) error { got = append(got, e.Type+" "+e.Path); return nil }); err != nil {
			t.Fatal(err)
		}
		m.Release()
		if !slices.Equal(got, c.want) {
			t.Errorf("%q: %q, want %q", c.form, got, c.want)
		}
	}
}

// collidingHash is the hash of Git's object ids that reports a collision for every content that holds mark: no content made for one is
// needed.
type collidingHash struct {
	sha1cd.CollisionResistantHash
	mark []byte
	buf  bytes.Buffer
}

func (h *collidingHash) Write(p []byte) (int, error) {
	h.buf.Write(p)
	return h.CollisionResistantHash.Write(p)
}

func (h *collidingHash) CollisionResistantSum(b []byte) ([]byte, bool) {
	sum, collision := h.CollisionResistantHash.CollisionResistantSum(b)
	return sum, collision || bytes.Contains(h.buf.Bytes(), h.mark)
}

// TestR_HF_007_AFileMadeForACollisionIsNotStored: a file in git whose hash reports a collision is refused although its listing names the
// same hash, as Quader's own refusal in a 502, and a commit that holds one answers 400 naming the path and moves no branch; an LFS file of
// the same bytes, which is held to its SHA-256, and a file without the mark are taken (R-HF-007, R-HF-025). Unit tier, milliseconds; files
// of a few dozen bytes.
func TestR_HF_007_AFileMadeForACollisionIsNotStored(t *testing.T) {
	original := newGitHash
	t.Cleanup(func() { newGitHash = original })
	remote := remoteHost(upstream(), formattest.HostOptions{})
	local := localHost(t)
	const mark = "made for a collision"
	newGitHash = func() sha1cd.CollisionResistantHash {
		return &collidingHash{CollisionResistantHash: original(), mark: []byte(mark)}
	}

	marked, plain := []byte(mark+"\n"), []byte("plain\n")
	oid := func(b []byte) string {
		sum := sha1.Sum(append([]byte(fmt.Sprintf("blob %d\x00", len(b))), b...)) //nolint:gosec // Git's object id
		return hex.EncodeToString(sum[:])
	}
	sum := sha256.Sum256(marked)
	page, err := json.Marshal(listingPage{Entries: []Entry{
		{Type: entryFile, OID: oid(marked), Size: int64(len(marked)), Path: "marked.txt"},
		{Type: entryFile, OID: oid(plain), Size: int64(len(plain)), Path: "plain.txt"},
		{Type: entryFile, OID: oid(plain), Size: 1, Path: "marked.bin", LFS: &LFS{OID: hex.EncodeToString(sum[:]), Size: int64(len(marked))}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	rc := formats.RemoteContext{Repo: remote.Repo(), Data: &memStore{docs: []rows.Document{{Path: ListingPath(testModel, keptCommit), Body: page}}}}
	fill := func(file string, data []byte) error {
		_, err := remoteAdapter{}.InspectFill(t.Context(), rc, formats.Path{Path: FilePath(testModel, keptCommit, file)}, formattest.Spool(data))
		return err
	}
	for file, data := range map[string][]byte{"plain.txt": plain, "marked.bin": marked} {
		if err := fill(file, data); err != nil {
			t.Errorf("%s: %v", file, err)
		}
	}
	refused := fill("marked.txt", marked)
	if e, own := errs.RefusalOf(refused); !own || e.Kind != errs.UpstreamFailed || !strings.Contains(e.Detail, "Git hash cannot be trusted") {
		t.Errorf("a remote's file made for a collision: %v, want Quader's refusal in a 502", refused)
	}

	const api = "api/models/" + testModel
	head := func() string {
		return get(t, local, http.MethodGet, api+"/revision/main").Header().Get(headerRepoCommit)
	}
	before := head()
	resp := send(t, local, http.MethodPost, api+"/commit/main", ndjson(headerLine(""), fileLine("plain.txt", string(plain)), fileLine("marked.txt", string(marked))))
	if body := resp.Body.String(); resp.Code != http.StatusBadRequest || !strings.Contains(body, "marked.txt") || !strings.Contains(body, "Git hash cannot be trusted") || head() != before {
		t.Errorf("a commit with a file made for a collision: %d %s, main at %s, want 400 and %s", resp.Code, body, head(), before)
	}
	if resp := send(t, local, http.MethodPost, api+"/commit/main", ndjson(headerLine(""), fileLine("plain.txt", string(plain)))); resp.Code != http.StatusOK {
		t.Errorf("a commit without one: %d %s", resp.Code, resp.Body.String())
	}
}

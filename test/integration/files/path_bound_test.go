//go:build integration

package files

import (
	"math/rand/v2"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/repository"
)

// lettersPath is a path of n bytes of letters and digits, which no index compresses, in segments of 200 whose last has one byte: the
// folder's path is as long as it can be, which a key that held it twice refused first (R-STOR-003).
func lettersPath(n int) string {
	const alphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	r := rand.New(rand.NewPCG(3, 4))
	b := make([]byte, n)
	for i := range b {
		if b[i] = alphabet[r.IntN(len(alphabet))]; i%201 == 200 && i < n-3 {
			b[i] = '/'
		}
	}
	b[n-2] = '/'
	return string(b)
}

// stepsOfTheLongestPath are the steps of a file at a path of exactly the bound, from its upload to the deletion of its folder, and the
// refusals one byte over it, for a caller who may do all of it in a repository with nothing in it.
func stepsOfTheLongestPath(t *testing.T, e *env, r *replica, user, repo string) {
	t.Helper()
	const overlong = "the path is longer than 2048 bytes: it has "
	base := "/files/it/" + repo + "/"
	api := "/api/v1/projects/it/repositories/" + repo
	path := lettersPath(repository.MaxPathBytes)
	top, rest, _ := strings.Cut(path, "/")
	folder := path[:len(path)-2]
	want := func(what string, res response, status int) response {
		t.Helper()
		if res.status != status {
			t.Fatalf("%s: %d %s, want %d", what, res.status, res.body, status)
		}
		return res
	}
	place := func(p string) map[string]any { return map[string]any{"repository": "it/" + repo, "path": p} }
	overBound := func(what string, res response, length string) {
		t.Helper()
		if d, _ := problemOf(t, res, http.StatusBadRequest, "invalid_path")["detail"].(string); !strings.HasSuffix(d, overlong+length) {
			t.Errorf("%s: %q", what, d)
		}
	}

	want("the upload", r.put(user, base+path, "hello"), http.StatusCreated)
	overBound("one byte more", r.put(user, base+path+"b", "hello"), "2049")
	if got := want("the listing", r.get(user, api+"/children?path="+folder), http.StatusOK).json(t)["items"].([]any); len(got) != 1 || got[0].(map[string]any)["path"] != path[len(path)-1:] {
		t.Errorf("its folder lists %v", got)
	}
	want("a link", r.do(user, http.MethodPost, api+"/links?path="+path, nil, r.session(user)...), http.StatusCreated)

	want("the delete", r.do(user, http.MethodDelete, base+path, nil), http.StatusNoContent)
	want("a deleted file", r.get(user, base+path), http.StatusNotFound)
	want("the restore", r.postJSON(user, "/api/v1/trash-can/restorations", map[string]any{"source": place(path)}), http.StatusOK)
	if res := want("the restored file", r.get(user, base+path), http.StatusOK); res.text() != "hello" {
		t.Errorf("the restored file reads %q", res.body)
	}

	// A folder's copy or move keeps the names below it: the target's path decides whether each still fits (R-STOR-019).
	copied := strings.Repeat("c", len(top))
	for _, op := range []string{"copy", "move"} {
		overBound("a "+op, r.postJSON(user, "/api/v1/content/"+op, map[string]any{"source": place(top), "target": place(copied + "d")}), "2049")
	}
	if n := e.number(`SELECT count(*) FROM items WHERE path LIKE 'ccc%'`); n != 0 {
		t.Errorf("the refused copy and move stored %d items", n)
	}
	want("the source after the refusals", r.get(user, base+path), http.StatusOK)
	want("a copy to the bound", r.postJSON(user, "/api/v1/content/copy", map[string]any{"source": place(top), "target": place(copied)}), http.StatusOK)
	want("the copied file", r.get(user, base+copied+"/"+rest), http.StatusOK)
	for _, f := range []string{top, copied} {
		want("the folder's delete", r.do(user, http.MethodDelete, base+f, nil), http.StatusNoContent)
	}
	if n := e.number(`SELECT count(*) FROM items i JOIN repositories r ON r.id = i.repo_id WHERE r.key = $1 AND i.trashed_at IS NULL`, repo); n != 0 {
		t.Errorf("%d live items below the deleted folders", n)
	}
}

// pagesOfALevel fills a folder with 25 names of signs, spaces and an umlaut, every second a folder, and reads it by pages of seven: each
// listing holds its entries once and in the byte order of their paths, whichever index it reads.
func pagesOfALevel(t *testing.T, r *replica, user, repo string) {
	t.Helper()
	const parent = "räume & flure"
	var files, folders []string
	for i, sign := range []string{"!", "#", "%", "&", "'", "(", "+", ",", "-", ".", "0", "=", "A", "Z", "_", "a", "z", "~", "ä", "ö", " x", "-x", ".x", "~x", "äx"} {
		name, file := "n"+sign, "n"+sign
		if i%2 == 1 {
			folders, file = append(folders, name), name+"/f"
		} else {
			files = append(files, name)
		}
		if res := r.put(user, "/files/it/"+repo+"/"+url.PathEscape(parent)+"/"+strings.ReplaceAll(url.PathEscape(file), "%2F", "/"), "x"); res.status != http.StatusCreated {
			t.Fatalf("%q: %d %s", file, res.status, res.body)
		}
	}
	for query, want := range map[string][]string{"": slices.Concat(files, folders), "&folders=false": files, "&files=false": folders} {
		slices.Sort(want)
		var got []string
		address := "/api/v1/projects/it/repositories/" + repo + "/children?limit=7&path=" + url.QueryEscape(parent) + query
		for next := ""; ; {
			res := r.get(user, address+next)
			if res.status != http.StatusOK {
				t.Fatalf("%s: %d %s", query, res.status, res.body)
			}
			page := res.json(t)
			for _, it := range page["items"].([]any) {
				got = append(got, it.(map[string]any)["path"].(string))
			}
			cursor, _ := page["nextCursor"].(string)
			if cursor == "" || len(got) > len(want) {
				break
			}
			next = "&cursor=" + url.QueryEscape(cursor)
		}
		if !slices.Equal(got, want) {
			t.Errorf("the pages of %q hold %q, want %q", query, got, want)
		}
	}
}

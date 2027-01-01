package conan

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conan/conantest"
	"github.com/guided-traffic/quader/internal/formats/conan/rows"
)

// lowered sets a bound to n for the test.
func lowered[T any](t *testing.T, bound *T, n T) {
	t.Helper()
	was := *bound
	*bound = n
	t.Cleanup(func() { *bound = was })
}

// searchOf is the binary search a local answers of a recipe revision with n binaries of the conaninfo.txt info.
func searchOf(t *testing.T, n int, info string) (path string, status int, body string) {
	t.Helper()
	recipe := conantest.Recipe("acme-core/1.0.0", "one")
	revs := []conantest.Revision{recipe}
	for i := range n {
		revs = append(revs, conantest.Binary(recipe, fmt.Sprintf("Os%d", i), "one"))
	}
	h, st := newHost(t, hostOptions(), uploaded(revs...))
	for _, r := range st.revisions {
		if r.key.PackageID != "" {
			r.conaninfo = []byte(info)
		}
	}
	res := read(t, h, recipe.Dir()+"/search")
	return recipe.Dir() + "/search", res.Code, res.Body.String()
}

// manyBinaries are n binaries of one conaninfo.txt.
func manyBinaries(n int, info string) []rows.Binary {
	out := make([]rows.Binary, n)
	for i := range out {
		out[i] = rows.Binary{PackageID: fmt.Sprintf("%040x", i), Conaninfo: []byte(info)}
	}
	return out
}

// fillOf is the reading of an upstream's answer of a path by a remote.
func fillOf(path, body string) error {
	_, err := (remoteAdapter{f: New()}).PrepareFill(context.Background(), formats.RemoteContext{}, formats.Path{Path: path}, "",
		strings.NewReader(body), int64(len(body)))
	return err
}

// TestR_CONAN_017_ARemoteReadsTheBinarySearchALocalAnswers: a local and a remote hold a binary search to one bound of its body, so every
// search a local answers is read by the remote of another Quader, and both refuse a longer one with the bound's size; the remote's other
// answers keep the smaller bound of theirs (Q-CONAN-46). The bounds are lowered to 8 KiB and 2 KiB. Unit, 32 binaries, 20 KB.
func TestR_CONAN_017_ARemoteReadsTheBinarySearchALocalAnswers(t *testing.T) {
	lowered(t, &maxSearchBytes, 8<<10)
	lowered(t, &maxAnswerBytes, 2<<10)
	info := strings.Repeat("compiler=gcc\n", 38) // 494 bytes

	path, status, body := searchOf(t, 12, info)
	if status != http.StatusOK || int64(len(body)) <= maxAnswerBytes {
		t.Fatalf("twelve binaries: %d, %d bytes; want an answer longer than the bound of the others", status, len(body))
	}
	if err := fillOf(path, body); err != nil {
		t.Errorf("a remote refuses the local's answer of %d bytes: %v", len(body), err)
	}
	resp := &http.Response{StatusCode: http.StatusOK, ContentLength: int64(len(body))}
	if err := (remoteAdapter{}).AcceptResponse(formats.Path{Path: path}, resp); err != nil {
		t.Errorf("a remote refuses the announced length of the local's answer: %v", err)
	}
	if got := upstreamCode(fillOf(strings.TrimSuffix(path, segSearch)+segFiles, body)); got != errs.CodeUpstreamItemTooLarge {
		t.Errorf("a list of files of %d bytes: %q, want it past its own bound", len(body), got)
	}

	path, status, body = searchOf(t, 20, info)
	if want := "conan_search_too_large: "; status != http.StatusBadRequest || !strings.HasPrefix(body, want) || !strings.Contains(body, "8 KiB") {
		t.Errorf("twenty binaries: %d %.200s, want them refused by the bound of 8 KiB", status, body)
	}
	long, err := renderBinaries(manyBinaries(20, info))
	if err != nil {
		t.Fatal(err)
	}
	if err := fillOf(path, string(long)); upstreamCode(err) != errs.CodeUpstreamItemTooLarge || !strings.Contains(err.Error(), "8 KiB") {
		t.Errorf("a remote reads an answer of %d bytes: %v, want it refused by the bound of 8 KiB", len(long), err)
	}
}

// TestR_CONAN_006_TheBodyOfABinarySearchIsBounded: what is bounded is the body a client and a remote read, in which a line break of a
// conaninfo.txt takes two bytes (Q-CONAN-46). Unit, one text of 100 line breaks.
func TestR_CONAN_006_TheBodyOfABinarySearchIsBounded(t *testing.T) {
	lowered(t, &maxSearchBytes, 150)
	if _, status, body := searchOf(t, 1, strings.Repeat("\n", 100)); status != http.StatusBadRequest || !strings.HasPrefix(body, "conan_search_too_large: ") {
		t.Errorf("a text of 100 bytes that makes a body of more than 200: %d %.200s, want it refused", status, body)
	}
	if _, status, body := searchOf(t, 1, strings.Repeat("a", 90)); status != http.StatusOK || !strings.HasSuffix(body, `a"}}`) {
		t.Errorf("a body within the bound: %d %.200s", status, body)
	}
}

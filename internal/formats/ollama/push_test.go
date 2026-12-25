package ollama

import (
	"bytes"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/qname"
)

// serve sends a request of the push with a body (nil: none) and the headers.
func (fx *fixture) serve(method, path string, body []byte, headers map[string]string) *formattest.Response {
	fx.t.Helper()
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	r, err := fx.h.Serve(fx.t.Context(), method, path, rd, false, func(r *http.Request) {
		r.ContentLength = int64(len(body))
		for k, v := range headers {
			r.Header.Set(k, v)
		}
	})
	if err != nil {
		fx.t.Fatal(err)
	}
	return r
}

// relative turns an absolute Location of the host into the repository-relative path and query a request is sent to.
func (fx *fixture) relative(loc string) string {
	fx.t.Helper()
	u, err := url.Parse(loc)
	if err != nil || u.Host == "" {
		fx.t.Fatalf("Location %q is not an absolute URL", loc)
	}
	_, rest, ok := strings.Cut(u.Path, "/"+apiRoot+"/")
	if !ok {
		fx.t.Fatalf("Location %q is not below %s/", loc, apiRoot)
	}
	rel := apiRoot + "/" + rest
	if u.RawQuery != "" {
		rel += "?" + u.RawQuery
	}
	return rel
}

// TestR_OLL_008_TheGGUFPathUploadsInPartsAndFinishesWithoutABody: `ollama push`'s sequence: a POST that opens a session and names it in
// both Location headers, three PATCHes with Content-Range <start>-<end> that each answer the next location, and a PUT ?digest=&etag=
// without a body that stores the blob and answers 201 with its digest.
func TestR_OLL_008_TheGGUFPathUploadsInPartsAndFinishesWithoutABody(t *testing.T) {
	fx := newFixture(t)
	data := []byte("GGUF part one|part two|part three")
	parts := [][]byte{data[:13], data[13:22], data[22:]}
	r := fx.serve(http.MethodPost, "v2/team/llama/blobs/uploads/", nil, nil)
	if r.Code != http.StatusAccepted || r.Header().Get("Location") == "" || r.Header().Get("Docker-Upload-Location") != r.Header().Get("Location") {
		t.Fatalf("start: %d %v", r.Code, r.Header())
	}
	next := r.Header().Get("Docker-Upload-Location")
	offset := 0
	for i, p := range parts {
		rng := strconv.Itoa(offset) + "-" + strconv.Itoa(offset+len(p)-1)
		r = fx.serve(http.MethodPatch, fx.relative(next), p, map[string]string{"Content-Range": rng, "X-Redirect-Uploads": "1"})
		offset += len(p)
		if r.Code != http.StatusAccepted || r.Header().Get("Range") != "0-"+strconv.Itoa(offset-1) {
			t.Fatalf("part %d: %d %v %s", i, r.Code, r.Header(), r.Body)
		}
		next = r.Header().Get("Docker-Upload-Location")
	}
	d := digest(data)
	r = fx.serve(http.MethodPut, fx.relative(next+"?"+url.Values{"digest": {d}, "etag": {"abc"}}.Encode()), nil, nil)
	if r.Code != http.StatusCreated || r.Header().Get("Docker-Content-Digest") != d || !strings.HasSuffix(r.Header().Get("Location"), "/v2/team/llama/blobs/"+d) {
		t.Fatalf("finish: %d %v %s", r.Code, r.Header(), r.Body)
	}
	if got := fx.h.LiveItems(BlobPath("team/llama", d)); len(got) != 1 {
		t.Fatalf("the blob is not stored: %v", got)
	}
	// A part that does not start at the length received is 416 with the range the session holds.
	r = fx.serve(http.MethodPost, "v2/team/llama/blobs/uploads/", nil, nil)
	r = fx.serve(http.MethodPatch, fx.relative(r.Header().Get("Location")), []byte("ab"), map[string]string{"Content-Range": "5-6"})
	if r.Code != http.StatusRequestedRangeNotSatisfiable || r.Header().Get("Range") != "0-0" || !strings.Contains(r.Body.String(), codeBlobUploadInvalid) {
		t.Fatalf("a part out of order: %d %v %s", r.Code, r.Header(), r.Body)
	}
}

// TestR_OLL_008_TheTensorPathAsksForEachBlobByItsDigest: a POST ?digest= without a body answers 201 for a blob the name holds, reading
// nothing, and 202 with a session for one it does not, which X-Content-Length declares the length of (R-OLL-010); with a body it is a
// monolithic upload.
func TestR_OLL_008_TheTensorPathAsksForEachBlobByItsDigest(t *testing.T) {
	fx := newFixture(t)
	held := []byte("held tensor")
	putBlobs(fx.h, "team/llama", blob{data: held})
	r := fx.serve(http.MethodPost, "v2/team/llama/blobs/uploads/?digest="+digest(held), nil, map[string]string{"X-Content-Length": "11"})
	if r.Code != http.StatusCreated || r.Header().Get("Docker-Content-Digest") != digest(held) || fx.up.started != 0 {
		t.Fatalf("a held blob: %d %v, %d sessions", r.Code, r.Header(), fx.up.started)
	}
	fresh := []byte("new tensor")
	r = fx.serve(http.MethodPost, "v2/team/llama/blobs/uploads/?digest="+digest(fresh), nil, map[string]string{"X-Content-Length": "x"})
	if r.Code != http.StatusBadRequest || !strings.Contains(r.Body.String(), codeBlobUploadInvalid) || fx.up.started != 0 {
		t.Fatalf("a length that is no number: %d %s", r.Code, r.Body)
	}
	r = fx.serve(http.MethodPost, "v2/team/llama/blobs/uploads/?digest="+digest(fresh), nil, map[string]string{"X-Content-Length": "10"})
	if r.Code != http.StatusAccepted || fx.up.started != 1 || fx.up.declared != int64(len(fresh)) {
		t.Fatalf("a new blob: %d %v, declared %d", r.Code, r.Header(), fx.up.declared)
	}
	r = fx.serve(http.MethodPut, fx.relative(r.Header().Get("Location"))+"?digest="+digest(fresh), fresh, nil)
	if r.Code != http.StatusCreated {
		t.Fatalf("the PUT with the bytes: %d %s", r.Code, r.Body)
	}
	mono := []byte("monolithic")
	r = fx.serve(http.MethodPost, "v2/team/llama/blobs/uploads/?digest="+digest(mono), mono, nil)
	if r.Code != http.StatusCreated || len(fx.h.LiveItems(BlobPath("team/llama", digest(mono)))) != 1 {
		t.Fatalf("a monolithic upload: %d %s", r.Code, r.Body)
	}
}

// TestR_OLL_008_AMountLinksABlobOfAnotherNameOrOpensASession: a mount from a name of the repository that holds the blob answers 201; one
// from a file path, which Ollama copies from a layer's `from`, or from a name without the blob opens a session.
func TestR_OLL_008_AMountLinksABlobOfAnotherNameOrOpensASession(t *testing.T) {
	fx := newFixture(t)
	b := []byte("shared layer")
	putBlobs(fx.h, "team/base", blob{data: b})
	r := fx.serve(http.MethodPost, "v2/team/llama/blobs/uploads/?mount="+digest(b)+"&from=Team/Base", nil, nil)
	if r.Code != http.StatusCreated || len(fx.h.LiveItems(BlobPath("team/llama", digest(b)))) != 1 {
		t.Fatalf("a mount from a name: %d %v %s", r.Code, r.Header(), r.Body)
	}
	for _, from := range []string{"/home/me/.ollama/models/blobs/sha256-ab", "team/empty"} {
		r = fx.serve(http.MethodPost, "v2/team/other/blobs/uploads/?mount="+digest(b)+"&from="+url.QueryEscape(from), nil, nil)
		if r.Code != http.StatusAccepted || r.Header().Get("Docker-Upload-Location") == "" {
			t.Fatalf("a mount from %q: %d %v", from, r.Code, r.Header())
		}
	}
}

// TestR_OLL_008_TheSourceOfAMountIsANameOfTheRepository: the source is the folded name in the repository the request addresses; a file
// path, a bare model and an empty `from` name none. Unit tier, no data.
func TestR_OLL_008_TheSourceOfAMountIsANameOfTheRepository(t *testing.T) {
	repo := qname.Repo{Project: "ai", Key: "models"}
	for from, want := range map[string]string{
		"team/base": "team/base", "Team/Base": "team/base", "/home/me/.ollama/models/blobs/sha256-ab": "", "base": "", "": "", "ai/models/base": "",
	} {
		got, name, cache, ok := MountSource(from, repo)
		if name != want || ok != (want != "") || cache || (ok && got != repo) {
			t.Errorf("MountSource(%q) = %v %q %v %v, want %q", from, got, name, cache, ok, want)
		}
	}
}

// TestR_OLL_008_AWrongDigestStoresNothing: a finish whose bytes hash to another digest, and a monolithic upload of the same, are 400
// DIGEST_INVALID and store nothing.
func TestR_OLL_008_AWrongDigestStoresNothing(t *testing.T) {
	fx := newFixture(t)
	wrong := digest([]byte("other"))
	r := fx.serve(http.MethodPost, "v2/team/llama/blobs/uploads/", nil, nil)
	loc := fx.relative(r.Header().Get("Location"))
	fx.serve(http.MethodPatch, loc, []byte("bytes"), map[string]string{"Content-Range": "0-4"})
	r = fx.serve(http.MethodPut, loc+"?digest="+wrong, nil, nil)
	if r.Code != http.StatusBadRequest || !strings.Contains(r.Body.String(), codeDigestInvalid) {
		t.Fatalf("a session's finish: %d %s", r.Code, r.Body)
	}
	r = fx.serve(http.MethodPost, "v2/team/llama/blobs/uploads/?digest="+wrong, []byte("bytes"), nil)
	if r.Code != http.StatusBadRequest || !strings.Contains(r.Body.String(), codeDigestInvalid) {
		t.Fatalf("a monolithic upload: %d %s", r.Code, r.Body)
	}
	if got := fx.h.LiveItems("team/llama/"); len(got) != 0 {
		t.Fatalf("stored: %v", got)
	}
}

package hfstub

import (
	"crypto/sha1" //nolint:gosec // git's object names
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/stubkit"
)

type harness struct {
	t    *testing.T
	stub *Server
	run  *Running
	c    *http.Client
}

// at is the harness as the subtest t sees it: its helpers report a failure against t and stop t's goroutine (Q-ARCH-1327).
func (h *harness) at(t *testing.T) *harness {
	if h == nil {
		return nil
	}
	c := *h
	c.t = t
	return &c
}

func start(t *testing.T) *harness {
	t.Helper()
	ss, err := stubkit.NewSelfSigned("hfstub", LoopbackHosts...)
	if err != nil {
		t.Fatal(err)
	}
	stub, err := New(Config{ControlToken: "ctl"})
	if err != nil {
		t.Fatal(err)
	}
	run, err := stub.Start("127.0.0.1:0", ss.ServerConfig())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = run.Close() })
	tr := &http.Transport{TLSClientConfig: ss.ClientConfig(), DialContext: run.DialContext}
	t.Cleanup(tr.CloseIdleConnections)
	c := &http.Client{Transport: tr, Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return &harness{t: t, stub: stub, run: run, c: c}
}

type answer struct {
	status int
	header http.Header
	body   []byte
	err    error // a body cut before its end
}

// do sends a request; hdr are pairs of header name and value. An absolute path is sent as it is, else below the Hub's URL.
func (h *harness) do(method, target string, hdr ...string) answer {
	h.t.Helper()
	if !strings.HasPrefix(target, "https://") {
		target = h.run.URL + target
	}
	req, err := http.NewRequestWithContext(h.t.Context(), method, target, nil)
	if err != nil {
		h.t.Fatal(err)
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	resp, err := h.c.Do(req)
	if err != nil {
		h.t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	return answer{status: resp.StatusCode, header: resp.Header, body: body, err: err}
}

func (h *harness) get(target string, hdr ...string) answer {
	h.t.Helper()
	return h.do(http.MethodGet, target, hdr...)
}

// fetch downloads a file of a revision as huggingface_hub does: resolve, then its redirect (a relative one on the Hub, an absolute one
// to the CDN without the credential).
func (h *harness) fetch(model, rev, path string, hdr ...string) (answer, answer) {
	h.t.Helper()
	first := h.get("/"+model+"/resolve/"+rev+"/"+path, hdr...)
	loc := first.header.Get("Location")
	if first.status != http.StatusFound && first.status != http.StatusTemporaryRedirect || loc == "" {
		return first, first
	}
	if strings.HasPrefix(loc, "/") {
		return first, h.get(loc, hdr...)
	}
	return first, h.get(loc)
}

func gitBlob(b []byte) string {
	h := sha1.New() //nolint:gosec // git's object name
	fmt.Fprintf(h, "blob %d\x00", len(b))
	h.Write(b)
	return hex.EncodeToString(h.Sum(nil))
}

func sha256Hex(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// TestR_HF_017_TheStubsFilesAreWhatItsListingsSay: for every model of the corpus, the bytes resolve leads to have the digest the tree
// names (the SHA-256 of an LFS file, the git blob SHA-1 of a file in git), the LFS pointer's git blob is the entry's oid, resolve's
// headers name the commit, the identity and the size of the listing, and the model info names the same files and commit.
func TestR_HF_017_TheStubsFilesAreWhatItsListingsSay(t *testing.T) {
	h := start(t)
	for _, id := range modelNames {
		t.Run(id, func(t *testing.T) {
			h := h.at(t)
			auth := []string{"Authorization", "Bearer " + DefaultToken}
			info := h.get("/api/models/"+id+"?blobs=true", auth...)
			var doc modelInfo
			if err := json.Unmarshal(info.body, &doc); info.status != http.StatusOK || err != nil || len(doc.SHA) != 40 {
				t.Fatalf("model info: %d %s", info.status, info.body)
			}
			tree := h.get("/api/models/"+id+"/tree/"+doc.SHA+"?recursive=true&limit=1000", auth...)
			var entries []treeEntry
			if err := json.Unmarshal(tree.body, &entries); tree.status != http.StatusOK || err != nil {
				t.Fatalf("tree: %d %s", tree.status, tree.body)
			}
			files := 0
			for _, e := range entries {
				if e.Type != "file" {
					continue
				}
				sib := doc.Siblings[files]
				files++
				if sib.RFilename != e.Path || sib.BlobID != e.OID || *sib.Size != e.Size {
					t.Errorf("sibling %+v and tree entry %+v differ", sib, e)
				}
				head, body := h.fetch(id, "main", e.Path, auth...)
				wantETag := e.OID
				if e.LFS != nil {
					wantETag = e.LFS.OID
					if ptr := lfsPointer(e.LFS.OID, e.Size); gitBlob(ptr) != e.OID || len(ptr) != e.LFS.PointerSize {
						t.Errorf("%s: the oid %s is not the git blob of its pointer", e.Path, e.OID)
					}
				}
				named := "X-Linked-Etag"
				if id == ModelGated && e.LFS == nil {
					named = "ETag" // served in place
				}
				if head.header.Get("X-Repo-Commit") != doc.SHA || head.header.Get(named) != strconv.Quote(wantETag) ||
					head.header.Get("X-Linked-Size") != strconv.FormatInt(e.Size, 10) {
					t.Errorf("%s: resolve's headers %v", e.Path, head.header)
				}
				if e.Size == LargeSize {
					continue // TestR_HF_017_TheLargeFileDeclaresGigabytesAndStreamsKilobytes
				}
				if body.status != http.StatusOK || body.err != nil || int64(len(body.body)) != e.Size {
					t.Fatalf("%s: %d, %d bytes, %v", e.Path, body.status, len(body.body), body.err)
				}
				if e.LFS != nil && sha256Hex(body.body) != e.LFS.OID || e.LFS == nil && gitBlob(body.body) != e.OID {
					t.Errorf("%s: the bytes do not have the listing's digest", e.Path)
				}
			}
			if files != len(doc.Siblings) {
				t.Errorf("%d files in the tree, %d siblings", files, len(doc.Siblings))
			}
		})
	}
	c, err := h.stub.Commit(ModelPaged, "main")
	if err != nil {
		t.Fatal(err)
	}
	// The root tree of ModelPaged, recomputed from the entries of its directory a: a commit's directories are git trees.
	if d := c.dir("a"); d == nil || len(d.OID) != 40 || c.dir("a/b/c") == nil {
		t.Errorf("directories of %s: %+v", ModelPaged, c.Dirs)
	}
}

// TestR_HF_017_TheTreeOfThreePages: ModelPaged lists its nine entries over three pages linked by Link rel="next", directories first; a
// non-recursive listing names a directory's children and pages by the directory's own tree; the Link and the cursor have the form the Hub
// gave on 2027-01-02; additional_chat_templates, an unknown cursor and a limit above the largest page are refused as the Hub refuses them;
// paths-info names the paths it has and leaves out the rest.
func TestR_HF_017_TheTreeOfThreePages(t *testing.T) {
	h := start(t)
	next := "/api/models/" + ModelPaged + "/tree/main?recursive=true&expand=false"
	var paths []string
	pages := 0
	for next != "" {
		a := h.get(next)
		var page []treeEntry
		if err := json.Unmarshal(a.body, &page); a.status != http.StatusOK || err != nil {
			t.Fatalf("page %d: %d %s", pages+1, a.status, a.body)
		}
		pages++
		for _, e := range page {
			paths = append(paths, e.Type[:1]+":"+e.Path)
		}
		next = ""
		if link := a.header.Get("Link"); link != "" {
			u, ok := strings.CutSuffix(strings.TrimPrefix(link, "<"), `>; rel="next"`)
			if !ok || !strings.HasPrefix(u, h.run.URL+"/api/models/"+ModelPaged+"/tree/main?") {
				t.Fatalf("Link %q", link)
			}
			next = u
		}
	}
	want := "d:a d:a/b d:a/b/c f:README.md f:a/b/c/three.json f:a/b/c/weights.bin f:a/b/two.json f:a/one.json f:zero.txt"
	if pages != 3 || strings.Join(paths, " ") != want {
		t.Errorf("%d pages: %s", pages, strings.Join(paths, " "))
	}

	var children []treeEntry
	a := h.get("/api/models/" + ModelPaged + "/tree/main/a%2Fb?recursive=false")
	if err := json.Unmarshal(a.body, &children); err != nil || len(children) != 2 || children[0].Path != "a/b/c" || children[1].Path != "a/b/two.json" {
		t.Errorf("the children of a/b: %d %s", a.status, a.body)
	}
	a = h.get("/api/models/" + ModelTiny + "/tree/main/additional_chat_templates?recursive=false&expand=false")
	if a.status != http.StatusNotFound || a.header.Get("X-Error-Code") != "EntryNotFound" ||
		string(a.body) != `{"error":"additional_chat_templates does not exist on \"main\""}` {
		t.Errorf("additional_chat_templates: %d %v %s", a.status, a.header, a.body)
	}
	if a = h.get("/api/models/" + ModelPaged + "/tree/main?recursive=true&cursor=bm8="); a.status != http.StatusBadRequest {
		t.Errorf("an unknown cursor: %d", a.status)
	}
	c, _ := h.stub.Commit(ModelPaged, "main")
	for _, tc := range []struct{ target, last, tree, query string }{
		{"/tree/main?recursive=true&limit=2", "a/b", c.Tree, "expand=false&recursive=true&limit=2&cursor="},
		{"/tree/main/a?expand=true&limit=1", "a/b", c.dir("a").OID, "expand=true&recursive=false&limit=1&cursor="},
	} {
		path, _, _ := strings.Cut(tc.target, "?")
		inner := base64.StdEncoding.EncodeToString([]byte(`{"file_name":"` + tc.last + `","tree_oid":"` + tc.tree + `"}`))
		_, limit, _ := strings.Cut(tc.target, "limit=")
		want := "<" + h.run.URL + "/api/models/" + ModelPaged + path + "?" + tc.query +
			url.QueryEscape(base64.StdEncoding.EncodeToString([]byte(inner+":"+limit))) + `>; rel="next"`
		if got := h.get("/api/models/" + ModelPaged + tc.target).header.Get("Link"); got != want {
			t.Errorf("%s: Link %q, want %q", tc.target, got, want)
		}
	}
	for _, query := range []string{"limit=1001", "expand=true&limit=101"} {
		a := h.get("/api/models/" + ModelPaged + "/tree/main?" + query)
		if a.status != http.StatusBadRequest || a.header.Get("X-Error-Message") != "* Invalid limit for index tree pagination" ||
			string(a.body) != `{"error":"✖ Invalid limit for index tree pagination"}` {
			t.Errorf("%s: %d %v %s", query, a.status, a.header, a.body)
		}
	}
	a = h.get("/api/models/" + ModelPaged + "/tree/main?recursive=true&expand=true&limit=100")
	var expanded []treeEntry
	if err := json.Unmarshal(a.body, &expanded); err != nil || len(expanded) != 9 || expanded[3].LastCommit == nil || len(expanded[3].LastCommit.ID) != 40 {
		t.Errorf("expand: %s", a.body)
	}

	form := url.Values{"paths": {"a/b", "zero.txt", "missing"}}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, h.run.URL+"/api/models/"+ModelPaged+"/paths-info/main", strings.NewReader(form.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := h.c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var info []treeEntry
	if err := json.NewDecoder(resp.Body).Decode(&info); err != nil || len(info) != 2 || info[0].Type != "directory" || info[1].Path != "zero.txt" {
		t.Errorf("paths-info: %d %+v", resp.StatusCode, info)
	}
}

// TestR_HF_017_TheStubsRedirectsAndXetSignals: a file in git answers a 307 to resolve-cache on the same host; an LFS file a 302 to the
// CDN with every Xet signal of the spec (X-Xet-Hash, X-Xet-Refresh-Route, Link rel="xet-auth" and "xet-reconstruction-info"); the tree
// names xetHash, the model info's siblings with blobs=true too; xet-read-token answers its headers and JSON. The CDN serves a range with
// its Xet hash as ETag, and refuses a credential, a changed signature and an expired link.
func TestR_HF_017_TheStubsRedirectsAndXetSignals(t *testing.T) {
	h := start(t)
	c, err := h.stub.Commit(ModelTiny, "main")
	if err != nil {
		t.Fatal(err)
	}
	cfg := h.do(http.MethodHead, "/"+ModelTiny+"/resolve/main/config.json")
	loc := cfg.header.Get("Location")
	if cfg.status != http.StatusTemporaryRedirect || !strings.HasPrefix(loc, "/api/resolve-cache/models/"+ModelTiny+"/"+c.SHA+"/config.json?") ||
		cfg.header.Get("X-Xet-Hash") != "" {
		t.Fatalf("a file in git: %d %v", cfg.status, cfg.header)
	}
	if a := h.get(loc); a.status != http.StatusOK || a.header.Get("ETag") != strconv.Quote(c.file("config.json").OID) {
		t.Errorf("resolve-cache: %d %v", a.status, a.header)
	}

	lfs := h.do(http.MethodHead, "/"+ModelTiny+"/resolve/"+c.SHA+"/model.safetensors")
	f := c.file("model.safetensors")
	tokenRoute := h.run.URL + "/api/models/" + ModelTiny + "/xet-read-token/" + c.SHA
	wantLink := `<` + tokenRoute + `>; rel="xet-auth", <` + casURL + `/v1/reconstructions/` + f.LFS.XetHash + `>; rel="xet-reconstruction-info"`
	cdn := lfs.header.Get("Location")
	if lfs.status != http.StatusFound || !strings.HasPrefix(cdn, h.run.CDNURL+"/xet-bridge-us/") || lfs.header.Get("X-Xet-Hash") != f.LFS.XetHash ||
		lfs.header.Get("X-Xet-Refresh-Route") != tokenRoute || lfs.header.Get("Link") != wantLink {
		t.Fatalf("an LFS file: %d %v", lfs.status, lfs.header)
	}
	for _, p := range []string{"/api/models/" + ModelTiny + "/tree/main", "/api/models/" + ModelTiny + "?blobs=true"} {
		if a := h.get(p); !strings.Contains(string(a.body), `"xetHash":"`+f.LFS.XetHash+`"`) {
			t.Errorf("%s names no xetHash: %s", p, a.body)
		}
	}
	tok := h.get(tokenRoute)
	if tok.status != http.StatusOK || tok.header.Get("X-Xet-Cas-Url") != casURL || tok.header.Get("X-Xet-Access-Token") == "" ||
		!strings.Contains(string(tok.body), `"casUrl":"`+casURL+`"`) {
		t.Errorf("xet-read-token: %d %v %s", tok.status, tok.header, tok.body)
	}

	rng := h.get(cdn, "Range", "bytes=4-")
	if rng.status != http.StatusPartialContent || string(rng.body) != string(f.Body[4:]) || rng.header.Get("ETag") != strconv.Quote(f.LFS.XetHash) {
		t.Errorf("a range of the CDN: %d %v", rng.status, rng.header)
	}
	if a := h.get(cdn, "Authorization", "Bearer "+DefaultToken); a.status != http.StatusBadRequest {
		t.Errorf("the CDN with a credential: %d", a.status)
	}
	if a := h.get(strings.Replace(cdn, "Signature=", "Signature=0", 1)); a.status != http.StatusForbidden {
		t.Errorf("a changed signature: %d", a.status)
	}
	h.stub.cfg.Now = func() time.Time { return time.Now().Add(2 * linkLife) }
	if a := h.get(cdn); a.status != http.StatusForbidden || !strings.Contains(string(a.body), "expired") {
		t.Errorf("an expired link: %d %s", a.status, a.body)
	}
	if n := h.stub.Counts().WithAuth(DefaultCDNHost, "Bearer"); n != 1 {
		t.Errorf("%d requests with a credential reached the CDN, want the one sent on purpose", n)
	}
}

// TestR_HF_017_TheLargeFileDeclaresGigabytesAndStreamsKilobytes: LargeFile is listed with LargeSize bytes; its CDN answer announces
// that length, sends LargeStream bytes and cuts the connection; a range inside those bytes completes.
func TestR_HF_017_TheLargeFileDeclaresGigabytesAndStreamsKilobytes(t *testing.T) {
	h := start(t)
	head, body := h.fetch(ModelLarge, "main", LargeFile)
	if head.header.Get("X-Linked-Size") != strconv.Itoa(LargeSize) {
		t.Fatalf("resolve: %v", head.header)
	}
	if body.status != http.StatusOK || body.header.Get("Content-Length") != strconv.Itoa(LargeSize) || len(body.body) != LargeStream ||
		!errors.Is(body.err, io.ErrUnexpectedEOF) {
		t.Fatalf("the CDN: %d, Content-Length %s, %d bytes, %v", body.status, body.header.Get("Content-Length"), len(body.body), body.err)
	}
	if string(body.body[:4]) != "GGUF" || binary.LittleEndian.Uint32(body.body[4:8]) != 3 {
		t.Errorf("the large file does not start with a GGUF header")
	}
	a := h.get(head.header.Get("Location"), "Range", "bytes=0-15")
	if a.status != http.StatusPartialContent || len(a.body) != 16 || a.err != nil || a.header.Get("Content-Range") != "bytes 0-15/"+strconv.Itoa(LargeSize) {
		t.Errorf("a range inside the streamed bytes: %d %v %v", a.status, a.header, a.err)
	}
}

// TestR_HF_017_TheStubRefusesAsTheHubRefuses: the answers of 2026-12-11 and 2027-01-02 for an unknown, private and gated model, a revision and a file
// the commit lacks, and a credential the Hub does not know; Mode.Gone, Unaccepted and Corrupt; the throttle's 429 with RateLimit.
func TestR_HF_017_TheStubRefusesAsTheHubRefuses(t *testing.T) {
	h := start(t)
	auth := []string{"Authorization", "Bearer " + DefaultToken}
	type want struct {
		status        int
		code, message string
	}
	gatedLogin := "Access to model t/gated is restricted. You must have access to it and be authenticated to access it. Please log in."
	gatedAsk := "Access to model t/gated is restricted and you are not in the authorized list. Visit https://huggingface.co/t/gated to ask for access."
	notAccepted := Mode{Unaccepted: []string{ModelGated}}
	gatedMoved := Mode{Unaccepted: []string{ModelGated}, Moved: map[string]string{"t/gated-old": ModelGated}}
	cases := []struct {
		name   string
		mode   Mode
		target string
		hdr    []string
		want   want
	}{
		{"an unknown model, anonymous", Mode{}, "/api/models/t/nope", nil, want{http.StatusUnauthorized, "", MsgLogin}},
		{"an unknown model, the account", Mode{}, "/api/models/t/nope", auth, want{http.StatusNotFound, "RepoNotFound", MsgRepoNotFound}},
		{"a private model, anonymous", Mode{}, "/api/models/" + ModelPrivate + "/tree/main", nil, want{http.StatusUnauthorized, "", MsgLogin}},
		{"a private model, the account", Mode{}, "/" + ModelPrivate + "/resolve/main/config.json", auth, want{http.StatusTemporaryRedirect, "", ""}},
		{"a gated model's info, anonymous", Mode{}, "/api/models/" + ModelGated, nil, want{http.StatusOK, "", ""}},
		{"a gated model's file, anonymous", Mode{}, "/" + ModelGated + "/resolve/main/config.json", nil, want{http.StatusUnauthorized, "GatedRepo", gatedLogin}},
		{"a gated model's weights, the account", Mode{}, "/" + ModelGated + "/resolve/main/model.safetensors", auth, want{http.StatusFound, "", ""}},
		{"a gated model's file in git, the account", Mode{}, "/" + ModelGated + "/resolve/main/config.json", auth, want{http.StatusOK, "", ""}},
		{"a gated model's tree, anonymous", Mode{}, "/api/models/" + ModelGated + "/tree/main", nil, want{http.StatusOK, "", ""}},
		{"a gated model's refs, anonymous", Mode{}, "/api/models/" + ModelGated + "/refs", nil, want{http.StatusUnauthorized, "GatedRepo", gatedLogin}},
		{"a gated model's refs, the account", Mode{}, "/api/models/" + ModelGated + "/refs", auth, want{http.StatusOK, "", ""}},
		{"the refs of a gated model not accepted", notAccepted, "/api/models/" + ModelGated + "/refs", auth, want{http.StatusForbidden, "GatedRepo", gatedAsk}},
		{"a file a gated model not accepted lacks", notAccepted, "/" + ModelGated + "/resolve/main/nope", auth, want{http.StatusForbidden, "GatedRepo", gatedAsk}},
		{"the Xet token of a gated model not accepted", notAccepted, "/api/models/" + ModelGated + "/xet-read-token/main", auth, want{http.StatusForbidden, "GatedRepo", gatedAsk}},
		{"a file of it by a former name", gatedMoved, "/t/gated-old/resolve/main/config.json", auth, want{http.StatusForbidden, "GatedRepo", gatedAsk}},
		{"its info by a former name", gatedMoved, "/api/models/t/gated-old", auth, want{http.StatusTemporaryRedirect, "", ""}},
		{
			"a gated model the account has not accepted",
			notAccepted,
			"/" + ModelGated + "/resolve/main/config.json", auth,
			want{http.StatusForbidden, "GatedRepo", gatedAsk},
		},
		{"a credential the Hub does not know", Mode{}, "/api/models/" + ModelTiny, []string{"Authorization", "Bearer hf_wrong"}, want{http.StatusUnauthorized, "", MsgBadToken}},
		{"an unknown revision", Mode{}, "/api/models/" + ModelTiny + "/revision/nope", nil, want{http.StatusNotFound, "RevisionNotFound", "Invalid rev id: nope"}},
		{"a file the commit lacks", Mode{}, "/" + ModelTiny + "/resolve/main/tokenizer.model", nil, want{http.StatusNotFound, "EntryNotFound", MsgEntryNotFound}},
		{
			"a model the upstream deleted, the account",
			Mode{Gone: []string{ModelTiny}},
			"/" + ModelTiny + "/resolve/main/config.json", auth,
			want{http.StatusNotFound, "RepoNotFound", MsgRepoNotFound},
		},
		{"whoami-v2, anonymous", Mode{}, "/api/whoami-v2", nil, want{http.StatusUnauthorized, "", MsgLogin}},
		{"whoami-v2, the account", Mode{}, "/api/whoami-v2", auth, want{http.StatusOK, "", ""}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := h.at(t)
			h.stub.SetMode(c.mode)
			defer h.stub.SetMode(Mode{})
			a := h.get(c.target, c.hdr...)
			if a.status != c.want.status || a.header.Get("X-Error-Code") != c.want.code || a.header.Get("X-Error-Message") != c.want.message {
				t.Errorf("%d %q %q, want %+v", a.status, a.header.Get("X-Error-Code"), a.header.Get("X-Error-Message"), c.want)
			}
			if a.status == http.StatusUnauthorized && a.header.Get("WWW-Authenticate") == "" {
				t.Error("a 401 without a challenge")
			}
			if c.want.code == "EntryNotFound" && a.header.Get("X-Repo-Commit") == "" {
				t.Error("EntryNotFound without X-Repo-Commit")
			}
		})
	}

	h.stub.SetMode(Mode{Corrupt: []string{ModelTiny + "/config.json", ModelTiny + "/model.safetensors"}})
	c, _ := h.stub.Commit(ModelTiny, "main")
	for _, p := range []string{"config.json", "model.safetensors"} {
		_, body := h.fetch(ModelTiny, "main", p)
		f := c.file(p)
		if len(body.body) != len(f.Body) || string(body.body) == string(f.Body) || string(body.body[:len(f.Body)-1]) != string(f.Body[:len(f.Body)-1]) {
			t.Errorf("%s corrupt: not one byte changed", p)
		}
	}
	h.stub.SetMode(Mode{})

	if err := h.stub.SetThrottle(stubkit.Throttle{Mode: ThrottleRateLimit, Class: ClassResolvers, RetryAfterSeconds: 7, Nth: 1}); err != nil {
		t.Fatal(err)
	}
	if a := h.get("/api/models/" + ModelTiny); a.status != http.StatusOK || !strings.HasPrefix(a.header.Get("RateLimit"), `"api";r=`) {
		t.Errorf("an API request beside a throttle of resolvers: %d %q", a.status, a.header.Get("RateLimit"))
	}
	a := h.get("/" + ModelTiny + "/resolve/main/config.json")
	if a.status != http.StatusTooManyRequests || a.header.Get("RateLimit") != `"resolvers";r=0;t=7` || a.header.Get("Retry-After") != "" ||
		a.header.Get("RateLimit-Policy") != `"fixed window";"resolvers";q=3000;w=300` {
		t.Errorf("the Hub's rate limit: %d %v", a.status, a.header)
	}
	if a := h.get("/" + ModelTiny + "/resolve/main/config.json"); a.status != http.StatusTemporaryRedirect {
		t.Errorf("after the throttled request: %d", a.status)
	}
}

// TestR_HF_017_TheStubsBranchMovesAndItsControlAPI: a moved branch names a new commit whose config.json changed and whose weights did
// not, the tag and the old commit stay; the counters and the control API.
func TestR_HF_017_TheStubsBranchMovesAndItsControlAPI(t *testing.T) {
	h := start(t)
	first, _ := h.stub.Commit(ModelTiny, "main")
	h.get("/api/models/" + ModelTiny)
	h.get("/api/models/" + ModelTiny + "/refs")
	h.do(http.MethodHead, "/"+ModelTiny+"/resolve/main/config.json")
	counts := h.stub.Counts()
	if counts.OfKind(KindModelInfo, http.MethodGet) != 1 || counts.OfKind(KindRefs, "") != 1 || counts.OfKind(KindResolve, http.MethodHead) != 1 || counts.Total() != 3 {
		t.Fatalf("counts: %+v", counts)
	}
	h.stub.Reset()

	a := h.do(http.MethodPost, "/-/stub/branch", "Authorization", "Bearer ctl")
	if a.status != http.StatusBadRequest {
		t.Errorf("a move without a body: %d", a.status)
	}
	sha, err := h.stub.MoveBranch(ModelTiny, "main")
	if err != nil {
		t.Fatal(err)
	}
	second, _ := h.stub.Commit(ModelTiny, "main")
	tag, _ := h.stub.Commit(ModelTiny, TagTiny)
	if sha == first.SHA || second.SHA != sha || tag.SHA != first.SHA ||
		second.file("config.json").OID == first.file("config.json").OID || second.file("model.safetensors").OID != first.file("model.safetensors").OID {
		t.Fatalf("after the move: %s, tag %s", sha, tag.SHA)
	}
	var info modelInfo
	if a := h.get("/api/models/" + ModelTiny); json.Unmarshal(a.body, &info) != nil || info.SHA != sha {
		t.Errorf("the model info after the move: %s", a.body)
	}
	if a := h.do(http.MethodHead, "/"+ModelTiny+"/resolve/"+first.SHA+"/config.json"); a.header.Get("X-Repo-Commit") != first.SHA {
		t.Errorf("the old commit: %v", a.header)
	}
	if _, err := h.stub.MoveBranch(ModelTiny, "nope"); !errors.Is(err, ErrUnknown) {
		t.Errorf("an unknown branch: %v", err)
	}

	if a := h.get("/-/stub/counts"); a.status != http.StatusUnauthorized {
		t.Errorf("the control API without its token: %d", a.status)
	}
	if a := h.get("/-/stub/models", "Authorization", "Bearer ctl"); a.status != http.StatusOK || !strings.Contains(string(a.body), sha) {
		t.Errorf("the control API's models: %d", a.status)
	}
	h.stub.SetMode(Mode{Down: true})
	if a := h.get("/api/models/" + ModelTiny); a.status != http.StatusServiceUnavailable {
		t.Errorf("down: %d", a.status)
	}
	h.stub.ResetAll()
	if c, _ := h.stub.Commit(ModelTiny, "main"); c.SHA != first.SHA || h.stub.Mode().Down {
		t.Errorf("after ResetAll the corpus is not back: %s", c.SHA)
	}
}

// TestR_HF_051_TheStubsDatasets: each dataset's info names its ID and commit with the dataset's members, cardData beside a card and
// none at the convert ref's commit; its tree, resolve and the redirects lead to bytes of the listing's digests; the Parquet files are the
// bytes pyarrow made (PAR1 at both ends, their SHA-256 pinned); the refs name main and the convert ref, which every route reads as a
// revision; a gated dataset answers its card to anyone and its data file as the Hub did on 2026-12-19; the model of the dataset's ID is
// another repository; a moved branch keeps the convert ref.
func TestR_HF_051_TheStubsDatasets(t *testing.T) {
	h := start(t)
	auth := []string{"Authorization", "Bearer " + DefaultToken}
	for _, pkg := range datasetNames {
		t.Run(pkg, func(t *testing.T) {
			h := h.at(t)
			id := strings.TrimPrefix(pkg, datasetPrefix)
			info := h.get("/api/datasets/"+id, auth...)
			var doc struct {
				ID       string         `json:"id"`
				SHA      string         `json:"sha"`
				Pipeline *string        `json:"pipeline_tag"`
				CardData map[string]any `json:"cardData"`
				Siblings []sibling      `json:"siblings"`
			}
			if err := json.Unmarshal(info.body, &doc); info.status != http.StatusOK || err != nil || doc.ID != id || len(doc.SHA) != 40 ||
				doc.Pipeline != nil || doc.CardData["license"] != "mit" {
				t.Fatalf("dataset info: %d %s", info.status, info.body)
			}
			tree := h.get("/api/datasets/"+id+"/tree/"+doc.SHA+"?recursive=true&limit=1000", auth...)
			var entries []treeEntry
			if err := json.Unmarshal(tree.body, &entries); tree.status != http.StatusOK || err != nil {
				t.Fatalf("tree: %d %s", tree.status, tree.body)
			}
			files := 0
			for _, e := range entries {
				if e.Type != "file" {
					continue
				}
				files++
				first, body := h.fetch(pkg, "main", e.Path, auth...)
				if first.header.Get("X-Repo-Commit") != doc.SHA || body.status != http.StatusOK || int64(len(body.body)) != e.Size ||
					e.LFS != nil && sha256Hex(body.body) != e.LFS.OID || e.LFS == nil && gitBlob(body.body) != e.OID {
					t.Errorf("%s: %d %v, %d bytes not of the listing's digest", e.Path, first.status, first.header, len(body.body))
				}
				if loc := first.header.Get("Location"); e.LFS == nil && pkg != DatasetGated && !strings.HasPrefix(loc, "/api/resolve-cache/datasets/"+id+"/"+doc.SHA+"/") ||
					e.LFS != nil && first.header.Get("X-Xet-Refresh-Route") != h.run.URL+"/api/datasets/"+id+"/xet-read-token/"+doc.SHA {
					t.Errorf("%s: the redirect of a dataset's file %v", e.Path, first.header)
				}
			}
			if files != len(doc.Siblings) {
				t.Errorf("%d files in the tree, %d siblings", files, len(doc.Siblings))
			}
		})
	}

	c, _ := h.stub.Commit(DatasetTickets, "main")
	conv, err := h.stub.Commit(DatasetTickets, ConvertParquet)
	if err != nil || conv.SHA == c.SHA || conv.file(cardFile) != nil {
		t.Fatalf("the convert ref: %v, %s", err, conv.SHA)
	}
	for p, want := range map[string]string{
		TicketsTrain: "4083f59a1bdb0c79fd0c2ba26c249c00b4865cbda26cf017d20f2b2e28835af1", TicketsTest: "5ae4b76af23f38efcc8b6b86a9e4d72ba44dd7ebbdda4d523a264e5c70c9bf05",
	} {
		f := c.file(p)
		if f == nil || f.LFS == nil || f.LFS.SHA256 != want || !strings.HasPrefix(string(f.Body), "PAR1") || !strings.HasSuffix(string(f.Body), "PAR1") {
			t.Errorf("%s is not the Parquet file pyarrow made: %+v", p, f)
		}
	}
	if conv.file(ConvertTrain).LFS.SHA256 != c.file(TicketsTrain).LFS.SHA256 || conv.file(ConvertTest).Size != 777 || c.file(TicketsTrain).Size != 825 {
		t.Error("the convert ref's files do not hold the rows of main")
	}
	var refs struct{ Branches, Tags, Converts []gitRef }
	if a := h.get("/api/datasets/t/tickets/refs"); json.Unmarshal(a.body, &refs) != nil || len(refs.Branches) != 1 || refs.Branches[0].TargetCommit != c.SHA ||
		len(refs.Converts) != 1 || refs.Converts[0] != (gitRef{Name: "parquet", Ref: ConvertParquet, TargetCommit: conv.SHA}) {
		t.Errorf("refs: %s", a.body)
	}
	enc := url.PathEscape(ConvertParquet)
	if a := h.get("/api/datasets/t/tickets/revision/" + enc); !strings.Contains(string(a.body), `"sha":"`+conv.SHA+`"`) ||
		strings.Contains(string(a.body), "cardData") || strings.Contains(string(a.body), "description") {
		t.Errorf("the convert ref's info: %d %s", a.status, a.body)
	}
	if a := h.get("/api/datasets/t/tickets/tree/" + enc + "/default?recursive=true"); !strings.Contains(string(a.body), `"path":"`+ConvertTrain+`"`) {
		t.Errorf("the convert ref's tree: %d %s", a.status, a.body)
	}
	if _, body := h.fetch(DatasetTickets, enc, ConvertTrain); body.status != http.StatusOK || string(body.body) != string(c.file(TicketsTrain).Body) {
		t.Errorf("the convert ref's file: %d", body.status)
	}

	gatedLogin := "Access to dataset t/gated-tickets is restricted. You must have access to it and be authenticated to access it. Please log in."
	for _, tc := range []struct {
		name, target string
		hdr          []string
		mode         Mode
		status       int
		message      string
	}{
		{"the gated card, anonymous", "/" + DatasetGated + "/resolve/main/README.md", nil, Mode{}, http.StatusOK, ""},
		{"the gated data file, anonymous", "/" + DatasetGated + "/resolve/main/" + TicketsTrain, nil, Mode{}, http.StatusUnauthorized, gatedLogin},
		{"the gated data file, the account", "/" + DatasetGated + "/resolve/main/" + TicketsTrain, auth, Mode{}, http.StatusFound, ""},
		{
			"the gated data file, not accepted", "/" + DatasetGated + "/resolve/main/" + TicketsTrain, auth,
			Mode{Unaccepted: []string{DatasetGated}},
			http.StatusForbidden,
			"Access to dataset t/gated-tickets is restricted and you are not in the authorized list. Visit https://huggingface.co/datasets/t/gated-tickets to ask for access.",
		},
		{"the model of the dataset's ID", "/" + ModelTickets + "/resolve/main/config.json", nil, Mode{}, http.StatusTemporaryRedirect, ""},
		{"the dataset has no file of the model", "/" + DatasetTickets + "/resolve/main/config.json", nil, Mode{}, http.StatusNotFound, MsgEntryNotFound},
	} {
		h.stub.SetMode(tc.mode)
		if a := h.do(http.MethodHead, tc.target, tc.hdr...); a.status != tc.status || a.header.Get("X-Error-Message") != tc.message {
			t.Errorf("%s: %d %q", tc.name, a.status, a.header.Get("X-Error-Message"))
		}
	}
	h.stub.SetMode(Mode{})
	var model modelInfo
	if a := h.get("/api/models/" + ModelTickets); json.Unmarshal(a.body, &model) != nil || model.ID != ModelTickets || model.SHA == c.SHA {
		t.Errorf("the model of the dataset's ID: %s", a.body)
	}

	moved, err := h.stub.MoveBranch(DatasetTickets, "main")
	if after, _ := h.stub.Commit(DatasetTickets, ConvertParquet); err != nil || moved == c.SHA || after.SHA != conv.SHA {
		t.Errorf("a moved branch of the dataset: %s %v, the convert ref %s", moved, err, after.SHA)
	}
}

// TestR_HF_002_TheStubsFormerNamesRedirect: a request by a former name answers as the Hub did on 2026-12-26 and 2027-01-02: 307 with a relative Location of
// the same path and query under the current name and a text that names it, by GET and by HEAD, on the API's routes and on resolve, but
// a file of a model by a former name of one segment, which resolve serves as the current name's file; a credential the Hub does not know is refused first; Mode.Moved renames a repository between two requests, whose commits its new name
// serves.
func TestR_HF_002_TheStubsFormerNamesRedirect(t *testing.T) {
	h := start(t)
	for path, want := range map[string]string{
		"/api/models/tiny-legacy":                                             "/api/models/t/tiny",
		"/api/datasets/tickets-legacy/revision/main":                          "/api/datasets/t/tickets/revision/main",
		"/api/datasets/tickets-legacy/tree/main?recursive=true&expand=false":  "/api/datasets/t/tickets/tree/main?recursive=true&expand=false",
		"/api/datasets/tickets-legacy/refs":                                   "/api/datasets/t/tickets/refs",
		"/datasets/tickets-legacy/resolve/main/README.md":                     "/datasets/t/tickets/resolve/main/README.md",
		"/api/datasets/tickets-legacy/revision/" + url.PathEscape("refs/a b"): "/api/datasets/t/tickets/revision/refs%2Fa%20b",
	} {
		a := h.get(path)
		if a.status != http.StatusTemporaryRedirect || a.header.Get("Location") != want || string(a.body) != "Temporary Redirect. Redirecting to "+want ||
			a.header.Get("RateLimit") == "" {
			t.Errorf("GET %s: %d %q %s, want 307 to %s", path, a.status, a.header.Get("Location"), a.body, want)
		}
		if a := h.do(http.MethodHead, path); a.status != http.StatusTemporaryRedirect || a.header.Get("Location") != want || len(a.body) != 0 {
			t.Errorf("HEAD %s: %d %q, want 307 to %s", path, a.status, a.header.Get("Location"), want)
		}
	}
	if a := h.get("/api/models/"+MovedModel, "Authorization", "Bearer unknown"); a.status != http.StatusUnauthorized {
		t.Errorf("an unknown credential: %d, want 401", a.status)
	}

	tiny, _ := h.stub.Commit(ModelTiny, DefaultBranch)
	cfg := tiny.file("config.json")
	if a := h.get("/" + MovedModel + "/resolve/main/config.json"); a.status != http.StatusOK || string(a.body) != string(cfg.Body) ||
		a.header.Get("ETag") != strconv.Quote(cfg.OID) || a.header.Get("X-Repo-Commit") != tiny.SHA || a.header.Get("X-Linked-Etag") != "" {
		t.Errorf("a file by the model's former name of one segment: %d %v", a.status, a.header)
	}
	if a := h.do(http.MethodHead, "/"+MovedModel+"/resolve/main/model.safetensors"); a.status != http.StatusFound ||
		!strings.Contains(a.header.Get("Link"), "/api/models/"+ModelTiny+"/xet-read-token/"+tiny.SHA) {
		t.Errorf("the weights by that name: %d %v", a.status, a.header)
	}

	was, _ := h.stub.Commit(ModelPaged, DefaultBranch)
	h.stub.SetMode(Mode{Moved: map[string]string{ModelPaged: "t/paged-new"}})
	if a := h.get("/api/models/" + ModelPaged + "/refs"); a.status != http.StatusTemporaryRedirect || a.header.Get("Location") != "/api/models/t/paged-new/refs" {
		t.Errorf("a name moved by the mode: %d %q", a.status, a.header.Get("Location"))
	}
	var info modelInfo
	if a := h.get("/api/models/t/paged-new"); a.status != http.StatusOK || json.Unmarshal(a.body, &info) != nil || info.ID != "t/paged-new" || info.SHA != was.SHA {
		t.Errorf("the current name: %d %s", a.status, a.body)
	}
}

// TestR_HF_017_TheTreeOfAGatedRepositoryMasksItsDigests: a caller without access to a gated model or dataset gets the tree with every
// path, git object id and size, and Masked for the SHA-256 and the Xet hash of each LFS file; a caller with access gets the real ones, and
// so does the next request once the account has accepted (the Hub's answers of 2027-01-02). Unit tier, milliseconds, two listings.
func TestR_HF_017_TheTreeOfAGatedRepositoryMasksItsDigests(t *testing.T) {
	h := start(t)
	auth := []string{"Authorization", "Bearer " + DefaultToken}
	tree := func(pkg string, hdr ...string) []treeEntry {
		t.Helper()
		api := "/api/models/" + pkg
		if strings.HasPrefix(pkg, datasetPrefix) {
			api = "/api/" + pkg
		}
		a := h.get(api+"/tree/main?recursive=true&limit=1000", hdr...)
		var out []treeEntry
		if err := json.Unmarshal(a.body, &out); a.status != http.StatusOK || err != nil || len(out) == 0 {
			t.Fatalf("the tree of %s: %d %v %s", pkg, a.status, err, a.body)
		}
		return out
	}
	for _, pkg := range []string{ModelGated, DatasetGated} {
		open := tree(pkg, auth...)
		h.stub.SetMode(Mode{Unaccepted: []string{pkg}})
		closed := map[string][]treeEntry{"anonymous": tree(pkg), "not accepted": tree(pkg, auth...)}
		h.stub.SetMode(Mode{})
		for who, got := range closed {
			lfs := 0
			for i, e := range got {
				want := open[i]
				if want.LFS != nil {
					lfs++
					if want.LFS.OID == Masked || want.XetHash == Masked || len(Masked) != 64 {
						t.Errorf("%s: %s is masked for the account with access", pkg, want.Path)
					}
					want.LFS = &treeLFS{OID: Masked, Size: want.LFS.Size, PointerSize: want.LFS.PointerSize}
					want.XetHash = Masked
				}
				if !reflect.DeepEqual(e, want) {
					t.Errorf("%s, %s: %+v, want %+v", pkg, who, e, want)
				}
			}
			if lfs == 0 || len(got) != len(open) {
				t.Errorf("%s, %s: %d entries of %d, %d in LFS", pkg, who, len(got), len(open), lfs)
			}
		}
		if again := tree(pkg, auth...); !reflect.DeepEqual(again, open) {
			t.Errorf("%s after the account accepted: %+v", pkg, again)
		}
	}
}

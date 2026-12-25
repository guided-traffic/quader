package huggingface

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/huggingface/rows"
)

// send serves a request with a body through a host.
func send(t *testing.T, h *formattest.Host, method, path, body string) *formattest.Response {
	t.Helper()
	resp, err := h.Serve(context.Background(), method, path, strings.NewReader(body), false, func(r *http.Request) { r.ContentLength = int64(len(body)) })
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

// ndjson joins a commit's lines as huggingface_hub writes them, each a JSON object of a key and a value.
func ndjson(lines ...string) string { return strings.Join(lines, "\n") + "\n" }

// fileLine is a regular file's line of a commit.
func fileLine(path, content string) string {
	return `{"key":"file","value":{"path":"` + path + `","content":"` + base64.StdEncoding.EncodeToString([]byte(content)) + `","encoding":"base64"}}`
}

// headerLine is a commit's header with a parentCommit where one is given.
func headerLine(parent string) string {
	if parent == "" {
		return `{"key":"header","value":{"summary":"Upload","description":""}}`
	}
	return `{"key":"header","value":{"summary":"Upload","parentCommit":"` + parent + `"}}`
}

// TestR_HF_025_CommitReaderHoldsTheBodyToItsForm: the NDJSON reader reads the header first and once, a regular file decoded from base64,
// an LFS file by its SHA-256 and size, a deleted file and a deleted folder; it refuses a body without a header, a second header, an
// unknown key, a line or a regular file over its bound, a parentCommit of fewer than 5 or more than 40 hexadecimal characters, and a
// segment .git, a path that breaks the rules of a client's path and a control character other than tab, line feed and carriage return in
// the summary or the description (R-HF-025, R-HF-038, Q-HF-184, Q-HF-186). Unit tier, microseconds; lines of a few dozen bytes, the
// bounds lowered to reach them.
func TestR_HF_025_CommitReaderHoldsTheBodyToItsForm(t *testing.T) {
	read := func(body string) ([]commitOp, commitHeader, error) {
		cr := newCommitReader(strings.NewReader(body))
		cr.maxLine, cr.maxFile = 200, 8
		h, err := cr.Header()
		if err != nil {
			return nil, h, err
		}
		var ops []commitOp
		for {
			op, ok, err := cr.Next()
			if err != nil || !ok {
				return ops, h, err
			}
			ops = append(ops, op)
		}
	}
	oid := strings.Repeat("ab", 32)
	ops, h, err := read(ndjson(
		`{"key":"header","value":{"summary":"Add","description":"why\r\n\tso","parentCommit":"ABCDE"}}`,
		"",
		fileLine("a.txt", "hi"),
		`{"key":"lfsFile","value":{"path":"w/m.bin","algo":"sha256","oid":"`+oid+`","size":12}}`,
		`{"key":"lfsFile","value":{"path":"copy.bin","algo":"sha256","oid":"`+oid+`"}}`,
		`{"key":"deletedFile","value":{"path":"old.txt"}}`,
		`{"key":"deletedFolder","value":{"path":"logs/"}}`,
	))
	if err != nil {
		t.Fatal(err)
	}
	if h.Summary != "Add" || h.Description != "why\r\n\tso" || h.Parent != "abcde" {
		t.Errorf("header %+v", h)
	}
	want := []commitOp{
		{kind: opFile, path: "a.txt", content: []byte("hi")},
		{kind: opLFSFile, path: "w/m.bin", size: 12},
		{kind: opLFSFile, path: "copy.bin", size: -1},
		{kind: opDeleteFile, path: "old.txt"},
		{kind: opDeleteFolder, path: "logs"},
	}
	if len(ops) != len(want) {
		t.Fatalf("%d operations, want %d", len(ops), len(want))
	}
	for i, w := range want {
		g := ops[i]
		if g.kind != w.kind || g.path != w.path || string(g.content) != string(w.content) || (w.kind == opLFSFile && (g.size != w.size || hex.EncodeToString(g.oid[:]) != oid)) {
			t.Errorf("operation %d: %+v, want %+v", i, g, w)
		}
	}

	for name, body := range map[string]string{
		"no header":                  "",
		"a file first":               ndjson(fileLine("a.txt", "hi")),
		"no summary":                 ndjson(`{"key":"header","value":{"summary":" "}}`),
		"a second header":            ndjson(headerLine(""), headerLine("")),
		"an unknown key":             ndjson(headerLine(""), `{"key":"copyFile","value":{"path":"a"}}`),
		"a line over its bound":      ndjson(headerLine(""), fileLine("a.txt", strings.Repeat("x", 200))),
		"a regular file too large":   ndjson(headerLine(""), fileLine("a.txt", "123456789")),
		"four characters of parent":  ndjson(headerLine("abcd")),
		"41 characters of parent":    ndjson(headerLine(strings.Repeat("a", 41))),
		"a parent not hexadecimal":   ndjson(headerLine("abcdz")),
		"a segment .git":             ndjson(headerLine(""), fileLine("x/.git/config", "a")),
		"not base64":                 ndjson(headerLine(""), `{"key":"file","value":{"path":"a","content":"*","encoding":"base64"}}`),
		"another encoding":           ndjson(headerLine(""), `{"key":"file","value":{"path":"a","content":"aGk=","encoding":"utf-8"}}`),
		"an LFS file without sha256": ndjson(headerLine(""), `{"key":"lfsFile","value":{"path":"a","algo":"sha1","oid":"`+oid+`"}}`),
		"a line that is no object":   ndjson(headerLine(""), `[1]`),
		"a line that is no JSON":     ndjson(headerLine(""), `{"key":`),
		"a path with ..":             ndjson(headerLine(""), fileLine("a/../b", "a")),
		"a path with U+202E":         ndjson(headerLine(""), fileLine("invoice\u202efdp.exe", "a")),
		"a deleted path with U+202E": ndjson(headerLine(""), `{"key":"deletedFile","value":{"path":"a\u202eb"}}`),
		"NUL in the summary":         ndjson(`{"key":"header","value":{"summary":"a\u0000b"}}`),
		"NUL in the description":     ndjson(`{"key":"header","value":{"summary":"a","description":"b\u0000"}}`),
		"ESC in the description":     ndjson(`{"key":"header","value":{"summary":"a","description":"\u001b[2J"}}`),
		"an oid of 63 characters":    ndjson(headerLine(""), `{"key":"lfsFile","value":{"path":"a","algo":"sha256","oid":"`+oid[:63]+`"}}`),
	} {
		if _, _, err := read(body); errs.KindOf(err) != errs.Invalid {
			t.Errorf("%s: %v, want 400", name, err)
		}
	}
}

// TestR_HF_023_UploadModeOfAFile: a file goes by LFS above 10,000,000 bytes or with a NUL byte in the first 512 bytes, regular otherwise,
// an empty file included (R-HF-023). Unit tier, microseconds; samples of at most 512 bytes.
func TestR_HF_023_UploadModeOfAFile(t *testing.T) {
	nul := make([]byte, 512)
	for i := range nul {
		nul[i] = 'a'
	}
	nul[511] = 0
	for _, c := range []struct {
		size   int64
		sample []byte
		want   string
	}{
		{0, nil, modeRegular},
		{10_000_000, []byte("text"), modeRegular},
		{10_000_001, []byte("text"), modeLFS},
		{512, nul, modeLFS},
		{511, nul[:511], modeRegular},
	} {
		if got := uploadMode(c.size, c.sample); got != c.want {
			t.Errorf("size %d, sample of %d bytes: %s, want %s", c.size, len(c.sample), got, c.want)
		}
	}
}

// TestR_HF_024_PreuploadAnswersModesAndTheHeadsOIDs: preupload answers every asked path in its order with its upload mode and
// shouldIgnore false, the oid of a path the head holds (the git blob SHA-1 of a regular file, the SHA-256 of an LFS file) to a caller who
// reads it and none to one who does not, 404 for a revision that is no branch, and 400 for a body over its form (R-HF-024). Unit tier,
// milliseconds; the fixture's files of a few dozen bytes.
func TestR_HF_024_PreuploadAnswersModesAndTheHeadsOIDs(t *testing.T) {
	body := `{"files":[{"path":"new.bin","sample":"` + base64.StdEncoding.EncodeToString([]byte{1, 0, 2}) + `","size":3},` +
		`{"path":"config.json","sample":"","size":40},{"path":"model.gguf","sample":"","size":26}]}`
	files := commitFiles(refusedCommit)
	lfs := sha256.Sum256(files[2].data)
	type answer struct {
		Files []preuploadFile `json:"files"`
	}
	for _, c := range []struct {
		name  string
		allow func(formats.Target) error
		want  []preuploadFile
	}{
		{"a reader", nil, []preuploadFile{
			{Path: "new.bin", UploadMode: modeLFS},
			{Path: "config.json", UploadMode: modeRegular, OID: gitOID(files[0].data)},
			{Path: "model.gguf", UploadMode: modeRegular, OID: hex.EncodeToString(lfs[:])},
		}},
		{"a writer who reads no file", func(tg formats.Target) error {
			if tg.Path != InfoPath(testModel) && slices.Contains(tg.Actions, formats.ActionRead) {
				return errs.E(errs.Forbidden, errs.CodeForbidden, "no")
			}
			return nil
		}, []preuploadFile{
			{Path: "new.bin", UploadMode: modeLFS}, {Path: "config.json", UploadMode: modeRegular}, {Path: "model.gguf", UploadMode: modeRegular},
		}},
	} {
		h := formattest.NewHost(Format{}, formattest.HostOptions{Class: formats.Local, Data: &memStore{}, Allow: c.allow, Resolver: proceedResolver{}})
		if err := seedLocal(testModel, keptCommit, refusedCommit)(h); err != nil {
			t.Fatal(err)
		}
		resp := send(t, h, http.MethodPost, "api/models/"+testModel+"/preupload/main", body)
		var got answer
		if err := json.Unmarshal(resp.Body.Bytes(), &got); resp.Code != http.StatusOK || err != nil {
			t.Fatalf("%s: %d %s", c.name, resp.Code, resp.Body.String())
		}
		if len(got.Files) != len(c.want) {
			t.Fatalf("%s: %+v", c.name, got.Files)
		}
		for i := range c.want {
			if got.Files[i] != c.want[i] {
				t.Errorf("%s: file %d %+v, want %+v", c.name, i, got.Files[i], c.want[i])
			}
		}
		if !strings.Contains(resp.Body.String(), `"shouldIgnore":false`) {
			t.Errorf("%s: %s names no shouldIgnore", c.name, resp.Body.String())
		}
	}

	h := localHost(t)
	for path, want := range map[string]int{
		"api/models/" + testModel + "/preupload/v1.0": http.StatusNotFound,
		"api/models/" + testModel + "/preupload/nope": http.StatusNotFound,
		"api/models/acme/nope/preupload/main":         http.StatusNotFound,
	} {
		if resp := send(t, h, http.MethodPost, path, body); resp.Code != want {
			t.Errorf("%s: %d, want %d", path, resp.Code, want)
		}
	}
	for _, bad := range []string{
		`{"files":[{"path":"../x","size":1}]}`, `{"files":[{"path":"a","size":-1}]}`, `[]`,
		`{"files":[{"path":"a","sample":"` + base64.StdEncoding.EncodeToString(make([]byte, 513)) + `","size":1}]}`,
	} {
		if resp := send(t, h, http.MethodPost, "api/models/"+testModel+"/preupload/main", bad); resp.Code != http.StatusBadRequest {
			t.Errorf("%s: %d, want 400", bad, resp.Code)
		}
	}
}

// TestR_HF_022_CreateRepoAndDeleteRepo: create_repo places {organization}/{name}, or the caller's name without an organization, answers
// 200 with the URL and a model whose main holds an empty first commit, 409 with the URL for a model that exists, 400 for a type the
// format does not serve (a dataset's create is TestR_HF_045_CreateRepoAndDeleteRepoByType's), a
// name ending in .git and a private model in a repository others read, 401 to an anonymous caller without an organization; delete_repo
// takes the model with its empty commits, and a second one answers 404 RepoNotFound (R-HF-022, R-HF-036). Unit tier, milliseconds; no
// files.
func TestR_HF_022_CreateRepoAndDeleteRepo(t *testing.T) {
	h := localHost(t)
	resp := send(t, h, http.MethodPost, "api/repos/create", `{"name":"fresh","organization":"acme"}`)
	if resp.Code != http.StatusOK || !strings.Contains(resp.Body.String(), `"url":"`) || !strings.HasSuffix(resp.Body.String(), `acme/fresh"}`) {
		t.Fatalf("create: %d %s", resp.Code, resp.Body.String())
	}
	info := get(t, h, http.MethodGet, "api/models/acme/fresh")
	var doc struct {
		SHA      string            `json:"sha"`
		Siblings []json.RawMessage `json:"siblings"`
	}
	if err := json.Unmarshal(info.Body.Bytes(), &doc); info.Code != http.StatusOK || err != nil || len(doc.SHA) != CommitLength || len(doc.Siblings) != 0 {
		t.Errorf("model info of the new model: %d %s", info.Code, info.Body.String())
	}
	if resp := send(t, h, http.MethodPost, "api/models/acme/fresh/branch/dev", `{}`); resp.Code != http.StatusOK {
		t.Errorf("a branch of the new model: %d %s", resp.Code, resp.Body.String())
	}
	resp = send(t, h, http.MethodPost, "api/repos/create", `{"name":"fresh","organization":"acme"}`)
	if resp.Code != http.StatusConflict || !strings.Contains(resp.Body.String(), `acme/fresh"`) || !strings.Contains(resp.Body.String(), `"url"`) {
		t.Errorf("create again: %d %s, want 409 with the url", resp.Code, resp.Body.String())
	}
	for body, want := range map[string]int{
		`{"name":"x","organization":"acme","type":"space"}`:         http.StatusBadRequest,
		`{"name":"x.git","organization":"acme"}`:                    http.StatusBadRequest,
		`{"name":"a/b","organization":"acme"}`:                      http.StatusBadRequest,
		`{"name":"x","organization":"acme","visibility":"private"}`: http.StatusBadRequest,
		`{"name":"x"}`: http.StatusUnauthorized,
		`[`:            http.StatusBadRequest,
	} {
		if resp := send(t, h, http.MethodPost, "api/repos/create", body); resp.Code != want {
			t.Errorf("create %s: %d %s, want %d", body, resp.Code, resp.Body.String(), want)
		}
	}
	signed := formattest.NewHost(Format{}, formattest.HostOptions{
		Class: formats.Local, Data: &memStore{}, Subject: authz.Subject{ID: "u1", Name: "alice"}, Resolver: proceedResolver{},
	})
	signed.Repo().Visibility.Artifacts = levelPrivate
	if resp := send(t, signed, http.MethodPost, "api/repos/create", `{"name":"mine","visibility":"private"}`); resp.Code != http.StatusOK ||
		!strings.HasSuffix(resp.Body.String(), `alice/mine"}`) {
		t.Errorf("create under the caller's name: %d %s", resp.Code, resp.Body.String())
	}

	for _, id := range []string{"fresh", "tiny"} {
		if resp := send(t, h, http.MethodDelete, "api/repos/delete", `{"name":"`+id+`","organization":"acme"}`); resp.Code != http.StatusOK {
			t.Errorf("delete acme/%s: %d %s", id, resp.Code, resp.Body.String())
		}
		resp := get(t, h, http.MethodGet, "api/models/acme/"+id)
		if resp.Code != http.StatusNotFound || resp.Header().Get(headerErrorCode) != codeRepoNotFound {
			t.Errorf("model info of the deleted acme/%s: %d %s", id, resp.Code, resp.Header().Get(headerErrorCode))
		}
	}
	resp = send(t, h, http.MethodDelete, "api/repos/delete", `{"name":"tiny","organization":"acme"}`)
	if resp.Code != http.StatusNotFound || resp.Header().Get(headerErrorCode) != codeRepoNotFound {
		t.Errorf("delete again: %d %s", resp.Code, resp.Header().Get(headerErrorCode))
	}
	if resp := send(t, h, http.MethodPost, "api/repos/create", `{"name":"tiny","organization":"acme"}`); resp.Code != http.StatusOK {
		t.Errorf("create after delete: %d %s", resp.Code, resp.Body.String())
	}
}

// commitAnswer is the answer of the commit route.
type commitAnswer struct {
	CommitURL string `json:"commitUrl"`
	CommitOID string `json:"commitOid"`
}

// TestR_HF_025_CommitWritesOnTheBranchHead: a commit adds a regular file, takes an LFS file the model stores by its SHA-256, deletes a
// file, keeps the rest, and moves main to the commit Quader mints; a stale or unknown parentCommit answers 412 and writes nothing, a
// prefix of the head is taken; an LFS file the model does not store, a size that differs and a tag answer 400, a deleted path the head
// lacks 404 EntryNotFound; a commit that deletes every file is an empty commit (R-HF-025, R-HF-026). Each commit written is recorded as
// the publish of a version with its files, a refused one is not (package.published, R-HF-022, Q-HF-117). Unit tier, milliseconds; files
// of a few dozen bytes.
func TestR_HF_025_CommitWritesOnTheBranchHead(t *testing.T) {
	h := localHost(t)
	st := h.FormatData(ID).(*memStore)
	seeded := len(st.local().published)
	api := "api/models/" + testModel
	kept := commitFiles(keptCommit)
	lfs := sha256.Sum256(kept[2].data)
	lfsLine := func(path string, size int) string {
		return `{"key":"lfsFile","value":{"path":"` + path + `","algo":"sha256","oid":"` + hex.EncodeToString(lfs[:]) + `","size":` + itoa(size) + `}}`
	}
	resp := send(t, h, http.MethodPost, api+"/commit/main", ndjson(
		headerLine(refusedCommit[:7]), fileLine("notes.txt", "hello"), lfsLine("weights/old.gguf", len(kept[2].data)),
		`{"key":"deletedFile","value":{"path":"config.json"}}`,
	))
	var got commitAnswer
	if err := json.Unmarshal(resp.Body.Bytes(), &got); resp.Code != http.StatusOK || err != nil || len(got.CommitOID) != CommitLength ||
		!strings.HasSuffix(got.CommitURL, testModel+"/commit/"+got.CommitOID) {
		t.Fatalf("commit: %d %s", resp.Code, resp.Body.String())
	}
	tree := get(t, h, http.MethodGet, api+"/tree/main?recursive=true").Body.String()
	for _, p := range []string{`"notes.txt"`, `"weights/old.gguf"`, `"README.md"`, `"model.gguf"`} {
		if !strings.Contains(tree, p) {
			t.Errorf("the tree of main lacks %s: %s", p, tree)
		}
	}
	if strings.Contains(tree, `"config.json"`) {
		t.Errorf("the tree of main keeps the deleted file: %s", tree)
	}
	if r := get(t, h, http.MethodGet, testModel+"/resolve/main/notes.txt"); r.Body.String() != "hello" || r.Header().Get(headerRepoCommit) != got.CommitOID {
		t.Errorf("the new file: %d %q %v", r.Code, r.Body.String(), r.Header())
	}
	if r := get(t, h, http.MethodGet, testModel+"/resolve/main/weights/old.gguf"); r.Body.String() != string(kept[2].data) {
		t.Errorf("the LFS file taken from the store: %d %q", r.Code, r.Body.String())
	}
	if r := get(t, h, http.MethodGet, testModel+"/resolve/main/README.md"); r.Body.String() != string(commitFiles(refusedCommit)[1].data) {
		t.Errorf("the kept file: %d %q", r.Code, r.Body.String())
	}

	for name, c := range map[string]struct {
		body string
		want int
	}{
		"a stale parent":                  {ndjson(headerLine(refusedCommit)), http.StatusPreconditionFailed},
		"an unknown LFS file":             {ndjson(headerLine(""), strings.Replace(lfsLine("x.bin", 26), hex.EncodeToString(lfs[:]), strings.Repeat("0", 64), 1)), http.StatusBadRequest},
		"an LFS file of another size":     {ndjson(headerLine(""), lfsLine("x.bin", 3)), http.StatusBadRequest},
		"a deleted file the head lacks":   {ndjson(headerLine(""), `{"key":"deletedFile","value":{"path":"nope.txt"}}`), http.StatusNotFound},
		"a deleted folder the head lacks": {ndjson(headerLine(""), `{"key":"deletedFolder","value":{"path":"nope"}}`), http.StatusNotFound},
	} {
		if resp := send(t, h, http.MethodPost, api+"/commit/main", c.body); resp.Code != c.want {
			t.Errorf("%s: %d %s, want %d", name, resp.Code, resp.Body.String(), c.want)
		}
	}
	if resp := send(t, h, http.MethodPost, api+"/commit/v1.0", ndjson(headerLine(""))); resp.Code != http.StatusBadRequest {
		t.Errorf("a commit on a tag: %d, want 400", resp.Code)
	}
	if head := get(t, h, http.MethodGet, testModel+"/resolve/main/notes.txt").Header().Get(headerRepoCommit); head != got.CommitOID {
		t.Errorf("a refused commit moved main to %s", head)
	}

	resp = send(t, h, http.MethodPost, api+"/commit/main", ndjson(headerLine(got.CommitOID), `{"key":"deletedFolder","value":{"path":"weights"}}`,
		`{"key":"deletedFile","value":{"path":"notes.txt"}}`, `{"key":"deletedFile","value":{"path":"README.md"}}`,
		`{"key":"deletedFile","value":{"path":"model.gguf"}}`))
	var empty commitAnswer
	if err := json.Unmarshal(resp.Body.Bytes(), &empty); resp.Code != http.StatusOK || err != nil {
		t.Fatalf("the empty commit: %d %s", resp.Code, resp.Body.String())
	}
	info := get(t, h, http.MethodGet, api).Body.String()
	if !strings.Contains(info, `"sha":"`+empty.CommitOID+`"`) || !strings.Contains(info, `"siblings":[]`) {
		t.Errorf("model info after the empty commit: %s", info)
	}
	pub := st.local().published[seeded:]
	if len(pub) != 2 || pub[0].Commit != got.CommitOID || pub[0].Package != testModel || len(pub[0].Files) != 4 || pub[0].Claim != "" ||
		pub[1].Commit != empty.CommitOID || len(pub[1].Files) != 0 {
		t.Errorf("the recorded publishes %+v, want the two commits written, the first with its 4 files", pub)
	}
}

// TestR_HF_025_ACommitSpoolsEachFileOnce: a commit of 200 regular files of one byte each stages 200 bytes in the spool, each file once
// and its body's lines never, and lists the 200 files on main; a body past the upload limit answers 413 and moves nothing, counted as its
// bytes arrive or refused by the Content-Length it declares (R-HF-025, storage.md R-STOR-004). Unit tier,
// milliseconds; 200 lines of about 90 bytes, a limit of 4 KiB.
func TestR_HF_025_ACommitSpoolsEachFileOnce(t *testing.T) {
	h := localHost(t)
	api := "api/models/" + testModel
	lines := []string{headerLine("")}
	for i := range 200 {
		lines = append(lines, fileLine(fmt.Sprintf("many/f%03d.txt", i), string(rune('a'+i%26))))
	}
	before := h.SpooledBytes()
	resp := send(t, h, http.MethodPost, api+"/commit/main", ndjson(lines...))
	var got commitAnswer
	if err := json.Unmarshal(resp.Body.Bytes(), &got); resp.Code != http.StatusOK || err != nil {
		t.Fatalf("the commit of 200 files: %d %s", resp.Code, resp.Body.String())
	}
	if staged := h.SpooledBytes() - before; staged != 200 {
		t.Errorf("the commit of 200 one-byte files staged %d bytes, want 200: each file once, the body not", staged)
	}
	if tree := get(t, h, http.MethodGet, api+"/tree/main/many").Body.String(); strings.Count(tree, `"type":"file"`) != 200 {
		t.Errorf("the tree of main/many lists %d files, want 200", strings.Count(tree, `"type":"file"`))
	}

	bounded := formattest.NewHost(Format{}, formattest.HostOptions{
		Class: formats.Local, Data: &memStore{}, Resolver: proceedResolver{}, MaxUpload: 4 << 10,
	})
	if err := seedLocal(testModel, keptCommit, refusedCommit)(bounded); err != nil {
		t.Fatal(err)
	}
	over := ndjson(append([]string{headerLine("")}, lines[1:60]...)...)
	for name, declared := range map[string]int64{"counted as it arrives": -1, "declared": int64(len(over))} {
		resp, err := bounded.Serve(context.Background(), http.MethodPost, api+"/commit/main", strings.NewReader(over), false,
			func(r *http.Request) { r.ContentLength = declared })
		if err != nil {
			t.Fatal(err)
		}
		if resp.Code != http.StatusRequestEntityTooLarge || resp.Header().Get(headerErrorMessage) == "" {
			t.Errorf("a body of %d bytes past a limit of 4 KiB, %s: %d %s, want 413 with its message", len(over), name, resp.Code, resp.Body.String())
		}
	}
	if head := get(t, bounded, http.MethodGet, testModel+"/resolve/main/README.md").Header().Get(headerRepoCommit); head != refusedCommit {
		t.Errorf("a refused commit moved main to %s", head)
	}
}

// TestR_HF_025_ACommitIsDecidedOnEveryFileItChanges: a caller who may deploy to the model but not its files *.pkl is refused a commit that
// adds, replaces or deletes one, by its path, its folder or as an LFS file, with 403, nothing stored and the head where it was, and the
// preupload that names one; a commit that leaves such a file alone passes, and only the files it changes are decided (R-HF-024, R-HF-025,
// Q-HF-732). Unit tier, milliseconds; files of a few bytes.
func TestR_HF_025_ACommitIsDecidedOnEveryFileItChanges(t *testing.T) {
	excluded := false
	h := formattest.NewHost(Format{}, formattest.HostOptions{
		Class: formats.Local, Data: &memStore{}, Uploads: newMemUploads(1024, 64<<10), Resolver: proceedResolver{},
		Allow: func(tg formats.Target) error {
			if excluded && strings.HasSuffix(tg.Path, ".pkl") && slices.Contains(tg.Actions, formats.ActionDeploy) {
				return errs.E(errs.Forbidden, errs.CodeForbidden, "no")
			}
			return nil
		},
	})
	if err := seedLocal(testModel, keptCommit, refusedCommit)(h); err != nil {
		t.Fatal(err)
	}
	const api = "api/models/" + testModel
	commit := func(lines ...string) *formattest.Response {
		t.Helper()
		return send(t, h, http.MethodPost, api+"/commit/main", ndjson(append([]string{headerLine("")}, lines...)...))
	}
	head := func() string {
		t.Helper()
		return get(t, h, http.MethodGet, testModel+"/resolve/main/README.md").Header().Get(headerRepoCommit)
	}
	if resp := commit(fileLine("old/weights.pkl", "w")); resp.Code != http.StatusOK {
		t.Fatalf("the seed: %d %s", resp.Code, resp.Body.String())
	}
	excluded = true

	at := head()
	lfs := sha256.Sum256(commitFiles(keptCommit)[2].data)
	for name, lines := range map[string][]string{
		"adds one":               {fileLine("a.txt", "a"), fileLine("new.pkl", "n")},
		"replaces one":           {fileLine("old/weights.pkl", "x")},
		"adds one by LFS":        {`{"key":"lfsFile","value":{"path":"lfs.pkl","algo":"sha256","oid":"` + hex.EncodeToString(lfs[:]) + `"}}`},
		"deletes one":            {`{"key":"deletedFile","value":{"path":"old/weights.pkl"}}`},
		"deletes its folder":     {`{"key":"deletedFolder","value":{"path":"old"}}`},
		"adds and drops another": {fileLine("tmp.pkl", "t"), `{"key":"deletedFile","value":{"path":"tmp.pkl"}}`},
	} {
		if resp := commit(lines...); resp.Code != http.StatusForbidden {
			t.Errorf("a commit that %s: %d %s, want 403", name, resp.Code, resp.Body.String())
		}
		if now := head(); now != at {
			t.Fatalf("a commit that %s moved main from %s to %s", name, at, now)
		}
	}

	if resp := commit(fileLine("README.md", "# fixed")); resp.Code != http.StatusOK {
		t.Fatalf("a commit that leaves the excluded file alone: %d %s", resp.Code, resp.Body.String())
	}
	var decided []string
	for _, d := range h.Decisions() {
		if n, ok := parseFile(strings.TrimPrefix(d.Path, "models/")); ok {
			decided = append(decided, n.file)
		}
	}
	if !slices.Equal(decided, []string{"README.md"}) {
		t.Errorf("the commit of README.md decided the files %v, want README.md alone", decided)
	}
	if tree := get(t, h, http.MethodGet, api+"/tree/main?recursive=true").Body.String(); !strings.Contains(tree, `"old/weights.pkl"`) {
		t.Errorf("the listing lost the file the commit does not name: %s", tree)
	}

	ask := func(path string) int {
		t.Helper()
		return send(t, h, http.MethodPost, api+"/preupload/main", `{"files":[{"path":"a.txt","size":1},{"path":"`+path+`","size":1}]}`).Code
	}
	if got := ask("new.pkl"); got != http.StatusForbidden {
		t.Errorf("a preupload that names an excluded path: %d, want 403", got)
	}
	if got := ask("b.txt"); got != http.StatusOK {
		t.Errorf("a preupload of allowed paths: %d, want 200", got)
	}
}

// TestR_HF_025_TheFoldersACommitDeletesWalkABoundedNumberOfFiles: each deletedFolder walks the whole listing, so on a model of ten files
// in ten folders and a bound of 50 files five deletions pass, each folder filled again before the next, and the sixth is refused with the
// bound in its message; a request that has ended ends the operations (R-HF-025, R-HF-038, Q-HF-731). Unit tier, milliseconds; no data
// but the rows.
func TestR_HF_025_TheFoldersACommitDeletesWalkABoundedNumberOfFiles(t *testing.T) {
	h := localHost(t)
	lines := []string{
		headerLine(""), `{"key":"deletedFile","value":{"path":"config.json"}}`, `{"key":"deletedFile","value":{"path":"README.md"}}`,
		`{"key":"deletedFile","value":{"path":"model.gguf"}}`,
	}
	for i := range 10 {
		lines = append(lines, fileLine(fmt.Sprintf("d%d/f", i), "x"))
	}
	if resp := send(t, h, http.MethodPost, "api/models/"+testModel+"/commit/main", ndjson(lines...)); resp.Code != http.StatusOK {
		t.Fatalf("the seed: %d %s", resp.Code, resp.Body.String())
	}
	st := h.FormatData(ID).(*memStore)
	head, err := localBranch(t.Context(), st, h.Ref().ID, testModel, defaultRevision, true)
	if err != nil {
		t.Fatal(err)
	}
	pc := &pendingCommit{id: testModel, branch: defaultRevision, maxWalk: 50}
	turn := func() {
		pc.ops = append(pc.ops, pendingOp{commitOp: commitOp{kind: opDeleteFolder, path: "d0"}}, pendingOp{commitOp: commitOp{kind: opFile, path: "d0/f"}})
	}
	for range 5 {
		turn()
	}
	if listing, _, err := applyOps(t.Context(), st, pc, head); err != nil || len(listing) != 10 {
		t.Fatalf("five folders of ten files: %d files, %v", len(listing), err)
	}
	ended, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, err := applyOps(ended, st, pc, head); !errors.Is(err, context.Canceled) {
		t.Errorf("an ended request: %v, want its context's error", err)
	}
	turn()
	if _, _, err := applyOps(t.Context(), st, pc, head); errs.KindOf(err) != errs.Invalid || !strings.Contains(err.Error(), "more than 50 files") {
		t.Errorf("the sixth folder: %v, want 400 naming the bound", err)
	}
}

// TestR_HF_010_AMessageCutsTheNameItRepeats: a refused path and an unknown key of 100,000 bytes come back cut, in the body and in
// X-Error-Message, a cut inside a character before it; a name of 255 bytes, the longest of a branch, comes back whole (R-HF-010, R-HF-025).
// Unit tier, milliseconds; two lines of 100 KB.
func TestR_HF_010_AMessageCutsTheNameItRepeats(t *testing.T) {
	h := localHost(t)
	long := strings.Repeat("n", 100_000)
	for name, line := range map[string]string{
		"a path": fileLine("../"+long, "a"),
		"a key":  `{"key":"` + long + `","value":{"path":"a"}}`,
	} {
		resp := send(t, h, http.MethodPost, "api/models/"+testModel+"/commit/main", ndjson(headerLine(""), line))
		msg := resp.Header().Get(headerErrorMessage)
		if resp.Code != http.StatusBadRequest || len(msg) > 512 || resp.Body.Len() > 512 || !strings.Contains(msg, `nnn"...`) {
			t.Errorf("%s: %d, a message of %d bytes in a body of %d", name, resp.Code, len(msg), resp.Body.Len())
		}
	}
	whole := strings.Repeat("n", maxQuoted)
	if got := quote(whole); got != `"`+whole+`"` {
		t.Errorf("a name of %d bytes is written as %d", len(whole), len(got))
	}
	if got, want := quote(whole[1:]+"éé"), `"`+whole[1:]+`"...`; got != want {
		t.Errorf("a cut inside a character: %q", got[len(got)-10:])
	}
}

// itoa is strconv.Itoa for the lines of a test.
func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

// TestR_HF_025_AMovedHeadAnswers412: a commit written on a branch whose head is no longer its parent is refused as a moved head, 412,
// which the commit route retries without a parentCommit and answers with one (Q-HF-76). Unit tier, milliseconds; the fixture's files.
func TestR_HF_025_AMovedHeadAnswers412(t *testing.T) {
	h := localHost(t)
	err := commitLocal(context.Background(), h, testModel, otherCommit, keptCommit, defaultRevision)
	if !headMoved(err) || errs.KindOf(err) != errs.PreconditionFailed {
		t.Errorf("a commit on a moved head: %v, want 412 as a moved head", err)
	}
}

// TestR_HF_026_BranchesAndTagsAreCreatedAndDeleted: a branch is created from main or a tag, a tag on a branch with its message; a name
// that is taken answers 409, a name of 40 hexadecimal characters 400, a starting point that is unknown 404; main is not deleted (409); a
// delete of a name that is not of the route's kind answers 404 RevisionNotFound (R-HF-026). Unit tier, milliseconds; no files.
func TestR_HF_026_BranchesAndTagsAreCreatedAndDeleted(t *testing.T) {
	h := localHost(t)
	api := "api/models/" + testModel
	for _, c := range []struct {
		method, path, body string
		want               int
	}{
		{http.MethodPost, api + "/branch/dev", `{}`, http.StatusOK},
		{http.MethodPost, api + "/branch/from-tag", `{"startingPoint":"v1.0"}`, http.StatusOK},
		{http.MethodPost, api + "/branch/dev", `{}`, http.StatusConflict},
		{http.MethodPost, api + "/branch/v1.0", `{}`, http.StatusConflict},
		{http.MethodPost, api + "/branch/" + otherCommit, `{}`, http.StatusBadRequest},
		{http.MethodPost, api + "/branch/x", `{"startingPoint":"nope"}`, http.StatusNotFound},
		{http.MethodPost, api + "/tag/dev", `{"tag":"v2.0","message":"second"}`, http.StatusOK},
		{http.MethodPost, api + "/tag/main", `{"tag":"v2.0"}`, http.StatusConflict},
		{http.MethodPost, api + "/tag/main", `{"tag":"dev"}`, http.StatusConflict},
		{http.MethodPost, api + "/tag/main", `{}`, http.StatusBadRequest},
		{http.MethodDelete, api + "/branch/main", ``, http.StatusConflict},
		{http.MethodDelete, api + "/branch/v1.0", ``, http.StatusNotFound},
		{http.MethodDelete, api + "/tag/dev", ``, http.StatusNotFound},
		{http.MethodDelete, api + "/tag/v1.0", ``, http.StatusOK},
		{http.MethodDelete, api + "/branch/dev", ``, http.StatusOK},
		{http.MethodDelete, api + "/branch/dev", ``, http.StatusNotFound},
	} {
		if resp := send(t, h, c.method, c.path, c.body); resp.Code != c.want {
			t.Errorf("%s %s %s: %d %s, want %d", c.method, c.path, c.body, resp.Code, resp.Body.String(), c.want)
		}
	}
	refs := get(t, h, http.MethodGet, api+"/refs").Body.String()
	for _, want := range []string{`"from-tag"`, `"v2.0"`, `"main"`} {
		if !strings.Contains(refs, want) {
			t.Errorf("refs lack %s: %s", want, refs)
		}
	}
	for _, gone := range []string{`"dev"`, `"v1.0"`} {
		if strings.Contains(refs, gone) {
			t.Errorf("refs keep %s: %s", gone, refs)
		}
	}
	if r := get(t, h, http.MethodGet, testModel+"/resolve/from-tag/config.json"); r.Header().Get(headerRepoCommit) != keptCommit {
		t.Errorf("the branch from the tag points at %s, want %s", r.Header().Get(headerRepoCommit), keptCommit)
	}
}

// TestR_HF_026_ATagsNameAndMessageAreHeldToTheirRules: a tag's name comes in the body and keeps the rules of a name in a URL, so no tag is
// stored that no route can name again; its message holds at most 4 KiB and no control character but tab, line feed and carriage return;
// each refusal is 400 and stores nothing (R-HF-026, R-HF-038, Q-HF-184, Q-HF-186). Unit tier, milliseconds; bodies of up to 4 KiB.
func TestR_HF_026_ATagsNameAndMessageAreHeldToTheirRules(t *testing.T) {
	h := localHost(t)
	api := "api/models/" + testModel
	before := get(t, h, http.MethodGet, api+"/refs").Body.String()
	for _, c := range []struct{ tag, message string }{
		{"v2\u202e0.1", ""},
		{"a/../b", ""},
		{"a//b", ""},
		{"v2/", ""},
		{strings.Repeat("a", 256), ""},
		{"v2", strings.Repeat("m", maxTagMessage+1)},
		{"v2", "a\x00b"},
		{"v2", "\x1b[2J"},
	} {
		body, err := json.Marshal(map[string]string{"tag": c.tag, "message": c.message})
		if err != nil {
			t.Fatal(err)
		}
		if resp := send(t, h, http.MethodPost, api+"/tag/main", string(body)); resp.Code != http.StatusBadRequest {
			t.Errorf("the tag %.20q with a message of %d bytes: %d %s, want 400", c.tag, len(c.message), resp.Code, resp.Body.String())
		}
	}
	if after := get(t, h, http.MethodGet, api+"/refs").Body.String(); after != before {
		t.Errorf("the refs after the refusals: %s, want %s", after, before)
	}
	body, err := json.Marshal(map[string]string{"tag": "v2", "message": strings.Repeat("m", maxTagMessage-3) + "\r\n\t"})
	if err != nil {
		t.Fatal(err)
	}
	if resp := send(t, h, http.MethodPost, api+"/tag/main", string(body)); resp.Code != http.StatusOK {
		t.Errorf("a message of 4 KiB with line breaks: %d %s, want 200", resp.Code, resp.Body.String())
	}
}

// TestR_HF_026_AModelTakesNoNamePastItsBound: a model takes its 10,000th branch or tag and answers the next one 422 with the bound; a
// taken name stays 409, which a client with exist_ok passes; a restore from the trash can that brings a model above the bound is refused
// with the same sentence, one that reaches it is not (R-HF-026, R-HF-036, R-HF-038, Q-HF-185). The store's count is set, not filled. Unit
// tier, milliseconds; the fixture's files.
func TestR_HF_026_AModelTakesNoNamePastItsBound(t *testing.T) {
	const sentence = "holds at most 10000 branches and tags"
	h := localHost(t)
	st, api := h.FormatData(ID).(*memStore), "api/models/"+testModel
	st.names = rows.MaxLocalRefs - 1
	if resp := send(t, h, http.MethodPost, api+"/branch/last", `{}`); resp.Code != http.StatusOK {
		t.Errorf("the last branch: %d %s, want 200", resp.Code, resp.Body.String())
	}
	st.names = rows.MaxLocalRefs
	for path, body := range map[string]string{"/branch/more": `{}`, "/tag/main": `{"tag":"more"}`} {
		resp := send(t, h, http.MethodPost, api+path, body)
		if resp.Code != http.StatusUnprocessableEntity || !strings.Contains(resp.Body.String(), sentence) {
			t.Errorf("%s past the bound: %d %s, want 422 naming it", path, resp.Code, resp.Body.String())
		}
	}
	if resp := send(t, h, http.MethodPost, api+"/branch/last", `{}`); resp.Code != http.StatusConflict {
		t.Errorf("a taken name at the bound: %d %s, want 409", resp.Code, resp.Body.String())
	}
	if refs := get(t, h, http.MethodGet, api+"/refs"); refs.Code != http.StatusOK || strings.Contains(refs.Body.String(), `"more"`) {
		t.Errorf("the refs after the refusals: %d %s", refs.Code, refs.Body.String())
	}

	var paths []string
	for _, c := range []string{keptCommit, refusedCommit} {
		for _, f := range commitFiles(c) {
			paths = append(paths, FilePath(testModel, c, f.path))
		}
	}
	for names, want := range map[int]bool{rows.MaxLocalRefs: true, rows.MaxLocalRefs + 1: false} {
		h := localHost(t)
		if err := h.Remove(context.Background(), nil, "trash", paths...); err != nil {
			t.Fatal(err)
		}
		h.FormatData(ID).(*memStore).names = names
		err := h.Restore(context.Background(), nil, paths[0])
		var e *errs.Error
		if want && err != nil {
			t.Errorf("a restore that reaches the bound: %v", err)
		}
		if !want && (!errors.As(err, &e) || e.Kind != errs.Unprocessable || !strings.Contains(e.Detail, sentence)) {
			t.Errorf("a restore past the bound: %v, want 422 naming it", err)
		}
	}
}

// TestR_HF_036_RestoreOverARecreatedModelAnswersPackageExists: a model that went to the trash and whose ID was created again since is not
// restored over the new one: the restore answers 409 package_exists (R-HF-036). Unit tier, milliseconds; the fixture's files.
func TestR_HF_036_RestoreOverARecreatedModelAnswersPackageExists(t *testing.T) {
	h := localHost(t)
	var paths []string
	for _, c := range []string{keptCommit, refusedCommit} {
		for _, f := range commitFiles(c) {
			paths = append(paths, FilePath(testModel, c, f.path))
		}
	}
	ctx := context.Background()
	if err := h.Remove(ctx, nil, "trash", paths...); err != nil {
		t.Fatal(err)
	}
	if resp := send(t, h, http.MethodPost, "api/repos/create", `{"name":"tiny","organization":"acme"}`); resp.Code != http.StatusOK {
		t.Fatalf("create again: %d %s", resp.Code, resp.Body.String())
	}
	err := h.Restore(ctx, nil, paths[0])
	var e *errs.Error
	if !errors.As(err, &e) || e.Kind != errs.Conflict || e.Code != codePackageExists {
		t.Errorf("restore over the recreated model: %v, want 409 %s", err, codePackageExists)
	}

	h = localHost(t)
	if err := h.Remove(ctx, nil, "trash", paths...); err != nil {
		t.Fatal(err)
	}
	if err := h.Restore(ctx, nil, paths[0]); err != nil {
		t.Errorf("restore of the model nobody created again: %v", err)
	}
	if r := get(t, h, http.MethodGet, "api/models/"+testModel); r.Code != http.StatusOK {
		t.Errorf("model info after the restore: %d", r.Code)
	}
}

// TestR_HF_036_TheRemovalOfAModelsLastFileTakesItsEmptyCommits: create_repo's first commit holds no file; a removal of one commit of two
// that hold files leaves it live, the removal of the last file takes it too, so the model answers 404 RepoNotFound and not a model
// without main (R-HF-036, Q-HF-128). The kit's port trashes no empty commit (TrashedHistories names none), so it goes for good here; the
// integration case holds the trash's way. Unit tier, milliseconds; two files of a few bytes.
func TestR_HF_036_TheRemovalOfAModelsLastFileTakesItsEmptyCommits(t *testing.T) {
	h := localHost(t)
	const id = "acme/three"
	api := "api/models/" + id
	if resp := send(t, h, http.MethodPost, "api/repos/create", `{"name":"three","organization":"acme"}`); resp.Code != http.StatusOK {
		t.Fatalf("create_repo: %d %s", resp.Code, resp.Body.String())
	}
	first := get(t, h, http.MethodGet, api+"/revision/main")
	var root struct{ SHA string }
	if err := json.Unmarshal(first.Body.Bytes(), &root); first.Code != http.StatusOK || err != nil || len(root.SHA) != CommitLength {
		t.Fatalf("the first commit: %d %s", first.Code, first.Body.String())
	}
	var commits []string
	for _, f := range []string{"a.txt", "b.txt"} {
		resp := send(t, h, http.MethodPost, api+"/commit/main", ndjson(headerLine(""), fileLine(f, "hi")))
		var got commitAnswer
		if err := json.Unmarshal(resp.Body.Bytes(), &got); resp.Code != http.StatusOK || err != nil {
			t.Fatalf("the commit of %s: %d %s", f, resp.Code, resp.Body.String())
		}
		commits = append(commits, got.CommitOID)
	}
	remove := func(commit string) {
		t.Helper()
		if err := h.Remove(context.Background(), nil, "trash", FilePath(id, commit, "a.txt"), FilePath(id, commit, "b.txt")); err != nil {
			t.Fatalf("the removal of %s: %v", commit, err)
		}
	}
	remove(commits[0])
	if r := get(t, h, http.MethodGet, api+"/revision/"+root.SHA); r.Code != http.StatusOK {
		t.Errorf("the empty first commit after a removal that leaves a file: %d, want 200", r.Code)
	}
	remove(commits[1])
	if r := get(t, h, http.MethodGet, api); r.Code != http.StatusNotFound || r.Header().Get(headerErrorCode) != codeRepoNotFound {
		t.Errorf("model info after its last file went: %d %s, want 404 %s", r.Code, r.Header().Get(headerErrorCode), codeRepoNotFound)
	}
}

// FuzzR_HF_038_CommitReader: the commit's NDJSON reader never panics and never answers an operation past a refusal, whatever the body
// (R-HF-038, R-ARCH-028). Unit tier: the seeds run as a test in microseconds.
func FuzzR_HF_038_CommitReader(f *testing.F) {
	f.Add([]byte(ndjson(headerLine("abcde"), fileLine("a.txt", "hi"), `{"key":"deletedFolder","value":{"path":"x/"}}`)))
	f.Add([]byte(ndjson(headerLine(""), `{"key":"lfsFile","value":{"path":"m","algo":"sha256","oid":"`+strings.Repeat("0", 64)+`","size":1}}`)))
	f.Add([]byte("{\"key\":\"header\",\"value\":{\"summary\":\"x\"}}\n\n\n{\"key\":"))
	f.Fuzz(func(t *testing.T, body []byte) {
		cr := newCommitReader(strings.NewReader(string(body)))
		cr.maxLine, cr.maxFile = 4096, 1024
		if _, err := cr.Header(); err != nil {
			return
		}
		for range 10_000 {
			op, ok, err := cr.Next()
			if err != nil || !ok {
				return
			}
			if op.kind < opFile || op.kind > opDeleteFolder || checkCommitPath(op.path) != nil {
				t.Fatalf("an operation the reader should have refused: %+v", op)
			}
		}
	})
}

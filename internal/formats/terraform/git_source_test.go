package terraform

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha1" //nolint:gosec // Git's object ids
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/test/gitstub"
)

// gitFiles is the module of the Git cases: a configuration at the root, a submodule's and a script, a few hundred bytes.
var gitFiles = []gitstub.File{
	{Path: "main.tf", Content: "variable \"name\" {}\n"},
	{Path: "README.md", Content: "# storage\n"},
	{Path: "modules/bucket/main.tf", Content: "output \"x\" { value = 1 }\n"},
	{Path: "scripts/run.sh", Content: "#!/bin/sh\n", Executable: true},
}

// gitServer serves one repository at /acme/storage.git with the tag v1.0.0, the annotated tag v1.1.0 and the branch main.
func gitServer(t *testing.T) (*httptest.Server, *gitstub.Repo) {
	t.Helper()
	repo := gitstub.NewRepo(gitFiles, "v1.0.0")
	repo.AnnotatedTag("v1.1.0")
	var s gitstub.Server
	s.Put("/acme/storage.git", repo)
	srv := httptest.NewServer(&s)
	t.Cleanup(srv.Close)
	return srv, repo
}

// post sends a protocol version 2 command to the repository and returns the answer's body.
func post(t *testing.T, base string, body []byte) io.ReadCloser {
	t.Helper()
	req, err := gitRequest(t.Context(), moduleSource{Kind: sourceGit, URL: base + "/acme/storage.git"}, body)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("POST %s: %v %v", req.URL, resp, err)
	}
	return resp.Body
}

// tarListing is the names and modes of a gzip-compressed tar archive, and the content of each file.
func tarListing(t *testing.T, archive []byte) ([]string, map[string]string) {
	t.Helper()
	tr := tar.NewReader(mustGunzip(t, archive))
	var names []string
	files := map[string]string{}
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return names, files
		}
		if err != nil {
			t.Fatal(err)
		}
		names = append(names, h.Name+" "+strconv.FormatInt(h.Mode, 8))
		if h.Typeflag == tar.TypeReg {
			b, _ := io.ReadAll(tr)
			files[h.Name] = string(b)
		}
	}
}

// TestR_TF_017_AGitRefIsResolvedAndItsCommitStoredAsAnArchive: against the smallest smart HTTP server, ls-refs names the commit of a
// tag (an annotated one peeled), a branch and the default branch, a full object id is taken as it is, and a ref that names nothing is
// none; the fetch of the commit gives the archive of its tree, every directory and file with its mode, the script executable, and the
// fetch's body names the commit asked for (R-TF-017, Q-TF-102). Unit with an in-process server; milliseconds, a few hundred bytes.
func TestR_TF_017_AGitRefIsResolvedAndItsCommitStoredAsAnArchive(t *testing.T) {
	srv, repo := gitServer(t)
	commit := repo.Head()
	for ref, want := range map[string]string{"v1.0.0": commit, "v1.1.0": commit, "main": commit, "": commit, "refs/tags/v1.0.0": commit, commit: commit, "nope": ""} {
		body := post(t, srv.URL, lsRefsRequest(ref))
		doc, err := acceptRefs(body)
		if err != nil {
			t.Fatalf("ls-refs of %q: %v", ref, err)
		}
		d, err := parseRefsDocument(doc)
		if err != nil {
			t.Fatalf("the refs document of %q: %v", ref, err)
		}
		got, _, ok := resolveRef(d, ref)
		if (want == "") == ok || got != want {
			t.Errorf("ref %q names %q %v, want %q", ref, got, ok, want)
		}
	}
	if w, ok := wantOf(fetchRequest(commit)); !ok || w != commit {
		t.Errorf("the fetch's body names %q %v, want %s", w, ok, commit)
	}

	var out bytes.Buffer
	if err := gitArchive(t.Context(), post(t, srv.URL, fetchRequest(commit)), &out, commit, defaultGitBounds); err != nil {
		t.Fatalf("the archive of the commit: %v", err)
	}
	names, files := tarListing(t, out.Bytes())
	want := []string{"README.md 644", "main.tf 644", "modules/ 755", "modules/bucket/ 755", "modules/bucket/main.tf 644", "scripts/ 755", "scripts/run.sh 755"}
	if !slices.Equal(names, want) || files["modules/bucket/main.tf"] != gitFiles[2].Content {
		t.Errorf("the archive holds %v, want %v", names, want)
	}

	// The engine's answer: the fetch is a POST whose body the request can read again; the archive replaces the body, without length.
	req, _ := gitRequest(t.Context(), moduleSource{Kind: sourceGit, URL: srv.URL + "/acme/storage.git"}, fetchRequest(commit))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	resp.Request = req
	path := formats.Path{Path: ArchivePath("acme/storage/aws", "1.0.0", ArchiveTarGz)}
	if err := (remoteAdapter{}).AcceptResponse(path, resp); err != nil {
		t.Fatal(err)
	}
	stored, err := io.ReadAll(resp.Body)
	if err != nil || resp.ContentLength != -1 || !bytes.Equal(stored, out.Bytes()) {
		t.Errorf("the archive through AcceptResponse: %v, length %d, equal %v", err, resp.ContentLength, bytes.Equal(stored, out.Bytes()))
	}

	// A commit the server does not have is its ERR, which becomes the archive's 502.
	other := strings.Repeat("ab", 20)
	err = gitArchive(t.Context(), post(t, srv.URL, fetchRequest(other)), io.Discard, other, defaultGitBounds)
	if e := refusedGit(path, err); errs.KindOf(e) != errs.UpstreamFailed || !strings.Contains(e.Error(), "not our ref") {
		t.Errorf("a commit the server lacks: %v, want 502 with the server's word", e)
	}
}

// packOfObjects is a pack of raw objects: each a header, the base of a delta (its offset or id) and the zlib data.
type rawObject struct {
	typ     byte
	data    []byte
	baseOff int    // an offset delta: how far back its base starts
	baseID  []byte // a reference delta
}

func rawPack(objs []rawObject) ([]byte, []int) {
	var buf bytes.Buffer
	buf.WriteString("PACK")
	_ = binary.Write(&buf, binary.BigEndian, uint32(2))
	_ = binary.Write(&buf, binary.BigEndian, uint32(len(objs)))
	offs := make([]int, len(objs))
	for i, o := range objs {
		offs[i] = buf.Len()
		gitstub.WriteHeader(&buf, o.typ, len(o.data))
		switch o.typ {
		case objOfsDelta:
			rel := offs[i] - offs[i-o.baseOff]
			var enc []byte
			enc = append(enc, byte(rel&0x7f))
			for rel >>= 7; rel > 0; rel >>= 7 {
				rel--
				enc = append([]byte{byte(0x80 | rel&0x7f)}, enc...)
			}
			buf.Write(enc)
		case objRefDelta:
			buf.Write(o.baseID)
		}
		gitstub.WriteData(&buf, o.data)
	}
	h := sha1.Sum(buf.Bytes()) //nolint:gosec // Git's pack trailer
	buf.Write(h[:])
	return buf.Bytes(), offs
}

// delta is a delta of a base of n bytes to target: copy the base whole, then insert extra.
func delta(n int, extra string) []byte {
	var b []byte
	b = binary.AppendUvarint(b, uint64(n))
	b = binary.AppendUvarint(b, uint64(n+len(extra)))
	b = append(b, 0x80|0x01|0x10, 0, byte(n)) // copy offset 0, size n (n < 256)
	b = append(b, byte(len(extra)))
	return append(b, extra...)
}

// TestR_TF_017_APacksDeltasAndBoundsAreRead: an offset delta and a reference delta are applied to their bases and named by the id of
// their result, also a reference delta that comes before its base; a pack whose trailer is not its SHA-1, a delta that copies past its
// base, more objects or bytes than the bounds, a symbolic link, a submodule, an entry named .git, a commit the pack lacks and the server's
// message on band 3 are refused, each naming its rule (R-TF-017, Q-TF-102). Unit; microseconds, bytes.
func TestR_TF_017_APacksDeltasAndBoundsAreRead(t *testing.T) {
	ctx := context.Background()
	base := []byte("variable \"a\" {}\n")
	full := func(typ string, data []byte) string { return gitstub.Object{Type: typ, Data: data}.ID() }
	baseID, _ := hex.DecodeString(full("blob", base))
	pack, _ := rawPack([]rawObject{
		{typ: objRefDelta, data: delta(len(base), "# by reference\n"), baseID: baseID},
		{typ: objBlob, data: base},
		{typ: objOfsDelta, data: delta(len(base), "# by offset\n"), baseOff: 1},
	})
	objs, err := readPack(ctx, bytes.NewReader(pack), defaultGitBounds)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{string(base), string(base) + "# by reference\n", string(base) + "# by offset\n"} {
		if o := objs[full("blob", []byte(want))]; o == nil || string(o.data) != want {
			t.Errorf("no blob %q among %d objects", want, len(objs))
		}
	}

	broken := slices.Clone(pack)
	broken[len(broken)-1] ^= 1
	past, _ := rawPack([]rawObject{{typ: objBlob, data: base}, {typ: objOfsDelta, data: append(delta(len(base), "")[:2:2], 0x80|0x01|0x10, 1, byte(len(base))), baseOff: 1}})
	for _, tc := range []struct {
		name string
		pack []byte
		b    gitBounds
		rule string
	}{
		{"a trailer that is not the pack's SHA-1", broken, defaultGitBounds, "trailer"},
		{"a delta that copies past its base", past, defaultGitBounds, "copies from inside its base"},
		{"more objects than the bound", pack, gitBounds{Objects: 2, Bytes: 1 << 20, DeltaDepth: 8, Entries: 10}, "more than 2 objects"},
		{"more bytes than the bound", pack, gitBounds{Objects: 10, Bytes: 40, DeltaDepth: 8, Entries: 10}, "bound of a module's tree"},
		{"no pack", []byte("not a pack"), defaultGitBounds, "starts with PACK"},
	} {
		if _, err := readPack(ctx, bytes.NewReader(tc.pack), tc.b); err == nil || !strings.Contains(err.Error(), tc.rule) {
			t.Errorf("%s: %v, want the rule %q", tc.name, err, tc.rule)
		}
	}

	for _, tc := range []struct {
		name, mode, entry, rule string
	}{
		{"a symbolic link", "120000", "link", "symbolic link"},
		{"a submodule", "160000", "vendor", "submodule"},
		{"an entry named .git", "100644", ".git", "named"},
	} {
		blob := gitstub.Object{Type: "blob", Data: []byte("x")}
		raw, _ := hex.DecodeString(blob.ID())
		tree := gitstub.Object{Type: "tree", Data: append([]byte(tc.mode+" "+tc.entry+"\x00"), raw...)}
		commit := gitstub.Object{Type: "commit", Data: []byte("tree " + tree.ID() + "\n\nm\n")}
		objs, err := readPack(ctx, bytes.NewReader(gitstub.Pack([]gitstub.Object{commit, tree, blob})), defaultGitBounds)
		if err != nil {
			t.Fatal(err)
		}
		if err := treeArchive(ctx, objs, commit.ID(), io.Discard, defaultGitBounds); err == nil || !strings.Contains(err.Error(), tc.rule) {
			t.Errorf("%s: %v, want the rule %q", tc.name, err, tc.rule)
		}
		if err := treeArchive(ctx, objs, strings.Repeat("0", 40), io.Discard, defaultGitBounds); err == nil || !strings.Contains(err.Error(), "asked for") {
			t.Errorf("a commit the pack lacks: %v", err)
		}
	}

	var answer bytes.Buffer
	writePkt(&answer, "packfile\n")
	writePkt(&answer, "\x03fatal: out of memory")
	answer.WriteString(pktFlush)
	p, err := packOf(&answer)
	if err == nil {
		_, err = io.ReadAll(p)
	}
	if err == nil || !strings.Contains(err.Error(), "out of memory") {
		t.Errorf("a message on band 3: %v, want the server's word", err)
	}
}

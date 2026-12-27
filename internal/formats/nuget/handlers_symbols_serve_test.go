package nuget

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/nuget/rows"
	"github.com/guided-traffic/quader/internal/repository"
)

// The key and the checksum of the test assembly of symbols/testdata, as its CodeView and PDB checksum entries name them
// (symbols.TestR_NUGET_021_ThePortablePdbKeyAndChecksumAreTheOnesADebuggerAsksFor reads them from the assembly).
const (
	testdataKey      = "acme.symbols.pdb/b5a2f77ed5ce4919a0f1bf1dd94f925cffffffff/acme.symbols.pdb"
	testdataChecksum = "SHA256:7EF7A2B5CED519E9E0F1BF1DD94F925CB26D3B6035005047E03902814DFE9D87"
)

// codeOfErr is the code of an *errs.Error, "" for any other error.
func codeOfErr(err error) string {
	if e, ok := errs.As(err); ok {
		return e.Code
	}
	return ""
}

// testdataPDB is the Portable PDB of the test symbol package a .NET 10 SDK built (8 KB).
func testdataPDB(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile("symbols/testdata/Acme.Symbols.1.0.0.snupkg")
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	rc, err := zr.Open("lib/net10.0/Acme.Symbols.pdb")
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()
	b, err := io.ReadAll(rc)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestR_NUGET_021_TheKeyAndTheChecksumsOfARequestAreRead: a key is three segments, compared in lower case; a SymbolChecksum
// header lists "<algorithm>:<hex>" entries separated by ";", read without regard to case, without the entries that do not
// read, sorted and without duplicates, and written back as a debugger writes it and as the segment of a cache path.
func TestR_NUGET_021_TheKeyAndTheChecksumsOfARequestAreRead(t *testing.T) {
	for raw, want := range map[string]string{
		"Acme.Widgets.pdb/0123456789ABCDEF0123456789ABCDEFFFFFFFFF/Acme.Widgets.pdb": "acme.widgets.pdb/0123456789abcdef0123456789abcdefffffffff/acme.widgets.pdb",
		"acme.widgets.pd_/0123/acme.widgets.pd_":                                     "acme.widgets.pd_/0123/acme.widgets.pd_",
		"a.pdb/1/a.pdb/extra":                                                        "", "a.pdb/1": "", "a.pdb//a.pdb": "", "a.pdb/../a.pdb": "", "a\\b/1/a": "", "a\x01/1/a": "",
	} {
		got, ok := symbolKeyOf(raw)
		if (want == "") == ok || got != want {
			t.Errorf("symbolKeyOf(%q) = %q, %v; want %q", raw, got, ok, want)
		}
	}
	sums := parseSymbolChecksums(" sha256:00FF ; SHA256:00ff;md5:zz; :00;SHA384:0a;x-y:00;SHA256:aa")
	if got := sums.header(); got != "SHA256:00FF;SHA256:AA;SHA384:0A" {
		t.Errorf("header %q", got)
	}
	seg := sums.segment()
	if seg != "sha256-00ff+sha256-aa+sha384-0a" {
		t.Errorf("segment %q", seg)
	}
	if back, ok := checksumsOfSegment(seg); !ok || back.header() != sums.header() {
		t.Errorf("the segment does not read back: %v %q", ok, back.header())
	}
	for _, bad := range []string{"", "sha256-0F", "sha256-0f+", "sha256:00", "sha256-zz", "-00"} {
		if _, ok := checksumsOfSegment(bad); ok {
			t.Errorf("checksumsOfSegment(%q) read", bad)
		}
	}
	if parseSymbolChecksums("md5:zz") != nil || parseSymbolChecksums("") != nil {
		t.Error("a header without an entry that reads is no header")
	}
	sum, _ := hex.DecodeString("00ff")
	switch {
	case !sums.admits("portable", sum), sums.admits("portable", []byte{1}):
		t.Error("a Portable PDB is served when one listed SHA-256 is its checksum, and only then")
	case !sums.admits("windows", nil), !symbolChecksums(nil).admits("portable", []byte{1}):
		t.Error("a Windows PDB, and a request without checksums, take any file")
	}
}

// TestR_NUGET_021_ALocalRepositoryServesTheFirstPushedFileTheChecksumsAdmit: of the files of a key the one of the symbol package pushed
// first is served, whatever the versions, as an octet stream naming SymbolChecksum in Vary; a checksum picks the PDB it is of, and a
// Windows PDB, which has none, answers in its place; a checksum of no file, a compressed (.pd_) probe and a key of another shape answer 404.
func TestR_NUGET_021_ALocalRepositoryServesTheFirstPushedFileTheChecksumsAdmit(t *testing.T) {
	h := newWriteHost(t, formattest.HostOptions{})
	key := "acme.widgets.pdb/0123456789abcdef0123456789abcdefffffffff/acme.widgets.pdb"
	winKey := "acme.widgets.pdb/0123456789abcdef0123456789abcdef1/acme.widgets.pdb"
	first, later := bytes.Repeat([]byte{0xbb}, 32), bytes.Repeat([]byte{0xaa}, 32)
	for _, v := range []struct {
		version string
		sum     []byte
	}{{"1.0.0", first}, {"1.1.0", later}} {
		h.mustPush(t, "Acme.Widgets", v.version)
		p := "acme.widgets/" + v.version + "/.symbols/lib/net8.0/Acme.Widgets.pdb"
		h.PutItem(p, "application/octet-stream", []byte("BSJB "+v.version))
		h.st.AddSymbolFile(h.Ref().ID, key, rows.SymbolFile{LowerID: "acme.widgets", LowerVersion: v.version, Path: p, Kind: "portable", Checksum: v.sum})
		h.st.AddSymbolFile(h.Ref().ID, winKey, rows.SymbolFile{LowerID: "acme.widgets", LowerVersion: v.version, Path: p, Kind: "windows"})
	}
	ask := func(path, sums string) *formattest.Response {
		return get(t, h.Host, http.MethodGet, "v3/symbols/"+path, func(r *http.Request) {
			if sums != "" {
				r.Header.Set("SymbolChecksum", sums)
			}
		})
	}
	for _, c := range []struct {
		name, path, sums string
		status           int
		body             string
	}{
		{"no checksum: the first push", key, "", 200, "BSJB 1.0.0"},
		{"upper-case key", strings.ToUpper(key[:16]) + key[16:], "", 200, "BSJB 1.0.0"},
		{"the later push's checksum", key, "SHA256:" + hex.EncodeToString(later), 200, "BSJB 1.1.0"},
		{"a checksum of no file", key, "SHA256:" + strings.Repeat("cc", 32), 404, ""},
		{"a checksum of another algorithm", key, "SHA384:" + strings.Repeat("cc", 48), 404, ""},
		{"a Windows PDB is not checked", winKey, "SHA256:" + strings.Repeat("cc", 32), 200, "BSJB 1.0.0"},
		{"a compressed probe", "acme.widgets.pd_/0123456789abcdef0123456789abcdefffffffff/acme.widgets.pd_", "", 404, ""},
		{"no key shape", "acme.widgets.pdb/0123", "", 404, ""},
	} {
		r := ask(c.path, c.sums)
		if r.Code != c.status || (c.body != "" && r.Body.String() != c.body) {
			t.Errorf("%s: %d %q", c.name, r.Code, r.Body.String())
		}
		if r.Header().Get("Vary") != "SymbolChecksum" {
			t.Errorf("%s: Vary %q", c.name, r.Header().Get("Vary"))
		}
		if c.status == 200 && r.Header().Get("Content-Type") != "application/octet-stream" {
			t.Errorf("%s: Content-Type %q", c.name, r.Header().Get("Content-Type"))
		}
	}
}

// TestR_NUGET_022_ARemotesSymbolFileIsDecidedBeforeItIsAskedFor: a remote decides a symbol file at its canonical path, as a read of no
// package (R-NUGET-013). A caller the path is refused gets the 404 of a missing file, or the challenge, and neither the cache nor the
// symbol server is asked; any other caller gets the file.
func TestR_NUGET_022_ARemotesSymbolFileIsDecidedBeforeItIsAskedFor(t *testing.T) {
	const sums = "SHA256:00ff"
	key := "acme.widgets.pdb/0123456789abcdef0123456789abcdefffffffff/acme.widgets.pdb"
	path := SymbolCachePath(key, parseSymbolChecksums(sums))
	for name, c := range map[string]struct {
		refusal error
		status  int
	}{
		"allowed":           {nil, 200},
		"refused":           {errs.NotFoundBecause("refused"), 404},
		"anonymous, denied": {errs.E(errs.Unauthenticated, errs.CodeUnauthenticated, "sign in"), 401},
	} {
		remote := &formattest.MemRemote{Artifacts: map[string][]byte{path: []byte("BSJB")}}
		h := newHost(t, formattest.HostOptions{Class: formats.Remote, Remote: remote, Allow: func(tg formats.Target) error {
			if strings.HasPrefix(tg.Path, ".symbols/") {
				return c.refusal
			}
			return nil
		}})
		r := get(t, h, http.MethodGet, "v3/symbols/"+key, func(r *http.Request) { r.Header.Set("SymbolChecksum", sums) })
		if r.Code != c.status || r.Header().Get("Vary") != "SymbolChecksum" {
			t.Errorf("%s: %d, Vary %q", name, r.Code, r.Header().Get("Vary"))
		}
		if asked := remote.Asked(); (len(asked) == 0) != (c.refusal != nil) {
			t.Errorf("%s: asked for %q", name, asked)
		}
		calls := h.Authorizations()
		if len(calls) != 1 || calls[0].Target.Path != path || calls[0].Target.Package != "" {
			t.Errorf("%s: decided on %+v", name, calls)
		}
	}
}

// TestR_NUGET_022_TheCachePathOfASymbolRequestNamesItsChecksums: a remote caches a key fetched without checksums under
// ".symbols/<key>" and one fetched with checksums under a path of its own that holds them; both read back as the key, carry
// the key's routing name, and become the request to nuget.symbolServerUrl with the lower-cased key and, for the second, the
// checksums in SymbolChecksum. A remote without a symbol server has no symbol file.
func TestR_NUGET_022_TheCachePathOfASymbolRequestNamesItsChecksums(t *testing.T) {
	f := New()
	key := "acme.widgets.pdb/0123456789abcdef0123456789abcdefffffffff/acme.widgets.pdb"
	sums := parseSymbolChecksums("SHA256:00FF")
	repo := &repository.Repository{Config: []byte(`{"nuget":{"symbolServerUrl":"https://symbols.example/download/symbols/"}}`)}
	a := remoteAdapter{f: f}
	for _, c := range []struct {
		sums   symbolChecksums
		path   string
		header string
	}{
		{nil, ".symbols/" + key, ""},
		{sums, ".symbols/acme.widgets.pdb/0123456789abcdef0123456789abcdefffffffff/sha256-00ff/acme.widgets.pdb", "SHA256:00FF"},
	} {
		p := SymbolCachePath(key, c.sums)
		if p != c.path {
			t.Fatalf("cache path %q, want %q", p, c.path)
		}
		if info := f.Classify(formats.Path{Path: p}); info.Kind != formats.Content || info.RoutingName != "acme.widgets" {
			t.Errorf("%s: %+v", p, info)
		}
		req, err := a.UpstreamRequest(context.Background(), formats.RemoteContext{Repo: repo}, formats.Path{Path: p}, "")
		if err != nil {
			t.Fatal(err)
		}
		if got := req.URL.String(); got != "https://symbols.example/download/symbols/"+key {
			t.Errorf("upstream %s", got)
		}
		if got := req.Header.Get("SymbolChecksum"); got != c.header {
			t.Errorf("%s: SymbolChecksum %q", p, got)
		}
		if !a.ExpectsType(formats.Path{Path: p}, "application/octet-stream") || a.ExpectsType(formats.Path{Path: p}, "text/html") {
			t.Errorf("%s: the expected media types", p)
		}
	}
	none := &repository.Repository{Config: []byte(`{"nuget":{}}`)}
	if _, err := a.UpstreamRequest(context.Background(), formats.RemoteContext{Repo: none}, formats.Path{Path: ".symbols/" + key}, ""); errs.KindOf(err) != errs.NotFound {
		t.Errorf("a remote without a symbol server: %v", err)
	}
	for _, bad := range []string{".symbols/a.pdb/1", ".symbols/a.pdb/1/zz/a.pdb", ".symbols/a.pdb/1/sha256-00/b.pdb", ".symbols/A.pdb/1/A.pdb"} {
		if _, err := parseTarget(formats.Path{Path: bad}); err == nil {
			t.Errorf("parseTarget(%q) read", bad)
		}
	}
}

// TestR_NUGET_022_AFileFetchedForChecksumsIsHeldToThem: a Portable PDB fetched for a set of checksums is stored when one of
// them is its checksum and refused with 502 upstream_package_mismatch otherwise, so the cache path of a set of checksums never
// holds a file they do not name; a file that is no Portable PDB is stored as it came; a file fetched without checksums is not
// inspected.
func TestR_NUGET_022_AFileFetchedForChecksumsIsHeldToThem(t *testing.T) {
	a := remoteAdapter{f: New()}
	pdb := testdataPDB(t)
	right := SymbolCachePath(testdataKey, parseSymbolChecksums(testdataChecksum))
	wrong := SymbolCachePath(testdataKey, parseSymbolChecksums("SHA256:"+strings.Repeat("00", 32)))
	if a.InspectsFill(formats.Path{Path: ".symbols/" + testdataKey}) || !a.InspectsFill(formats.Path{Path: right}) {
		t.Fatal("only a file fetched with checksums is inspected")
	}
	inspect := func(p string, body []byte) error {
		_, err := a.InspectFill(context.Background(), formats.RemoteContext{}, formats.Path{Path: p}, formattest.Spool(body))
		return err
	}
	if err := inspect(right, pdb); err != nil {
		t.Errorf("the PDB of the checksum: %v", err)
	}
	if err := inspect(wrong, pdb); codeOfErr(err) != errs.CodeUpstreamPackageMismatch {
		t.Errorf("the PDB of another checksum: %v", err)
	}
	if err := inspect(wrong, []byte("MSCF compressed")); err != nil {
		t.Errorf("a file that is no Portable PDB: %v", err)
	}
	if err := inspect(wrong, []byte("BSJB broken")); codeOfErr(err) != errs.CodeUpstreamPackageMismatch {
		t.Errorf("a Portable PDB that does not read: %v", err)
	}
}

// TestR_NUGET_022_ASymbolServerThatRefusesARequestWithoutChecksumsIsAMiss: nuget.org's symbol server answers 403 to a request
// without SymbolChecksum, which the remote request path reports as 502 upstream_auth_failed; for such a request it is the
// debugger's 404. With checksums, and for every other answer, the error stays.
func TestR_NUGET_022_ASymbolServerThatRefusesARequestWithoutChecksumsIsAMiss(t *testing.T) {
	refused := errs.E(errs.UpstreamFailed, errs.CodeUpstreamAuthFailed, "refused")
	if err := symbolMiss(refused, nil); errs.KindOf(err) != errs.NotFound {
		t.Errorf("without checksums: %v", err)
	}
	if err := symbolMiss(refused, parseSymbolChecksums("SHA256:00")); codeOfErr(err) != errs.CodeUpstreamAuthFailed {
		t.Errorf("with checksums: %v", err)
	}
	other := errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "500")
	if err := symbolMiss(other, nil); codeOfErr(err) != errs.CodeUpstreamError || symbolMiss(nil, nil) != nil {
		t.Errorf("another answer: %v", err)
	}
}

// symbolPlan is the resolver of a virtual repository over the local member it names, for a caller whose grants name packages: the member
// takes part where it is decided anywhere in it (PathInfo.NameFiltered) and not at a path of no package. Each plan names its own
// placeholder in its 404, and the walk of the remote members finds nothing.
type symbolPlan struct {
	formattest.Resolver
	member formats.RepoRef
}

const (
	waitingAnywhere = "upstream/one is not switched on."
	waitingAtPath   = "upstream/two is not switched on."
)

func (r symbolPlan) Plan(_ context.Context, _ *formats.Request, _ formats.Path, info formats.PathInfo) (*formats.VirtualPlan, error) {
	if !info.NameFiltered {
		return &formats.VirtualPlan{Admitted: true, NotFound: waitingAtPath}, nil
	}
	return &formats.VirtualPlan{
		Admitted: true, NotFound: waitingAnywhere, Members: []formats.PlannedMember{{Member: r.member, Tier: formats.TierLocal}},
	}, nil
}

// TestR_NUGET_022_AMembersRefusalIsAMissThroughAVirtualRepository: a key a local member holds of a package the caller may not read there
// gets the status, code and sentence of a key no member holds, whether the member hides what it refuses (404) or not (403), and names the
// placeholder of the key's own path (R-REPO-019 step 4, R-AUTHZ-009 rule 8, R-AUTHZ-017). The member is passed over silently: no refused
// decision is made of it (R-AUTHZ-009 rule 2). A challenge stays one. In-memory host, no file.
func TestR_NUGET_022_AMembersRefusalIsAMissThroughAVirtualRepository(t *testing.T) {
	const held = "acme.widgets.pdb/0123456789abcdef0123456789abcdefffffffff/acme.widgets.pdb"
	missing := strings.ReplaceAll(held, "0123", "4567")
	member := formats.RepoRef{ID: 7, Name: qr("local"), Class: formats.Local, Format: ID}
	for _, c := range []struct {
		name    string
		refusal error
		subject authz.Subject
		status  int
		refused int
	}{
		{"a member that hides what it refuses", authz.NotFound(), kitSubject, http.StatusNotFound, 0},
		{"a member that does not", errs.E(errs.Forbidden, errs.CodeForbidden, "The caller may not read here."), kitSubject, http.StatusNotFound, 0},
		{"a caller without a credential", authz.Unauthenticated(), authz.Subject{Name: "anonymous", Anonymous: true}, http.StatusUnauthorized, 1},
	} {
		h := newWriteHost(t, formattest.HostOptions{
			Class: formats.Virtual, RepoKey: "all", Resolver: symbolPlan{member: member}, Subject: c.subject,
			Allow: func(tg formats.Target) error {
				if tg.Package == "acme.widgets" {
					return c.refusal
				}
				return nil
			},
		})
		*h.Repo() = repository.Assemble(*h.Repo(), []repository.Repository{{ID: "7", Name: member.Name, Class: repository.Local, Format: string(ID)}}, nil, 0)
		h.st.AddSymbolFile(member.ID, held, rows.SymbolFile{
			LowerID: "acme.widgets", LowerVersion: "1.0.0", Path: "acme.widgets/1.0.0/.symbols/lib/net8.0/Acme.Widgets.pdb", Kind: "windows",
		})
		answer := func(key string) (int, string) {
			t.Helper()
			r := get(t, h.Host, http.MethodGet, "v3/symbols/"+key)
			return r.Code, strings.TrimSpace(r.Body.String()) // "<code>: <sentence>"
		}
		status, body := answer(held)
		refused := 0
		for _, d := range h.Decisions() {
			if d.Via == "Authorize" && !d.Allowed {
				refused++
			}
		}
		if status != c.status || refused != c.refused {
			t.Errorf("%s: %d after %d refused decisions, want %d after %d", c.name, status, refused, c.status, c.refused)
		}
		if c.status != http.StatusNotFound {
			continue
		}
		if s, b := answer(missing); s != status || b != body || b != "not_found: "+waitingAtPath {
			t.Errorf("%s: a held key answers %d %q, a missing one %d %q, want one 404 with the sentence of the key's path", c.name, status, body, s, b)
		}
	}
}

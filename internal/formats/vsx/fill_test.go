package vsx

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/vsx/rows"
	"github.com/guided-traffic/quader/internal/formats/vsx/vsix"
	"github.com/guided-traffic/quader/internal/formats/vsx/vsxtest"
)

// spool is a fetched .vsix as the engine spools it.
type spool []byte

func (s spool) Digests() formats.Digests {
	sum := sha256.Sum256(s)
	return formats.Digests{SHA256: sum[:]}
}
func (s spool) Size() int64                         { return int64(len(s)) }
func (s spool) Open() (io.ReadCloser, error)        { return io.NopCloser(bytes.NewReader(s)), nil }
func (s spool) ReaderAt() (io.ReaderAt, error)      { return bytes.NewReader(s), nil }
func (s spool) path(spec vsxtest.Spec) formats.Path { return formats.Path{Path: spec.VSIXPath()} }

// fillHost is a remote whose twin holds what the engine stored of the kit's upstream before a .vsix's fill: the documents, the keys and
// the rows of the page; edit changes the fake upstream first.
func fillHost(t *testing.T, edit func(m *formattest.MemRemote)) (*formattest.Host, formats.RemoteContext) {
	t.Helper()
	up := kitRemote(kitKept, kitRefused)
	if edit != nil {
		edit(up)
	}
	h := testHost(up)
	if err := storedUpstream(up)(h); err != nil {
		t.Fatal(err)
	}
	return h, formats.RemoteContext{Repo: h.Repo(), Data: h.FormatData(ID)}
}

func inspect(t *testing.T, rc formats.RemoteContext, spec vsxtest.Spec, file spool) (*filled, error) {
	t.Helper()
	ins, err := New().Remote().(formats.FillInspector).InspectFill(context.Background(), rc, file.path(spec), file)
	if err != nil {
		return nil, err
	}
	fa, ok := ins.Payload.(*filled)
	if !ok || ins.Package != "kit.core" || ins.Version != spec.Version {
		t.Fatalf("inspection %+v", ins)
	}
	return fa, nil
}

// TestR_VSX_015_TheSignatureOfAFetchedVsixIsCheckedBeforeItIsStored: a signed version whose signature verifies is Verified, a version
// listed without a signature No signature, one whose key is not stored or does not read Key unavailable; a signature over other bytes and a
// .sigzip that holds none refuse the fill with 502 vsx_upstream_signature_invalid. Unit over the twin, .vsix files of under a kilobyte and
// a key of a seed.
func TestR_VSX_015_TheSignatureOfAFetchedVsixIsCheckedBeforeItIsStored(t *testing.T) {
	signed, unsigned := kitSpec(kitKept, ""), kitSpec(kitKept, "linux-x64")
	sigzipPath := signed.Dir() + signed.FileName(".sigzip")
	for _, c := range []struct {
		name string
		spec vsxtest.Spec
		edit func(m *formattest.MemRemote)
		want string
	}{
		{"a signature that verifies", signed, nil, rows.SignatureVerified},
		{"a version listed without a signature", unsigned, nil, rows.SignatureNotSigned},
		{"a key the remote could not fetch", signed, func(m *formattest.MemRemote) { delete(m.Docs, kitKey.Path()) }, rows.SignatureKeyUnavailable},
		{"a key that does not read", signed, func(m *formattest.MemRemote) { m.Docs[kitKey.Path()] = []byte("not a key") }, rows.SignatureKeyUnavailable},
		{"a key of another seed", signed, func(m *formattest.MemRemote) { m.Docs[kitKey.Path()] = vsxtest.NewKey(8).PEM() }, ""},
		{"a signature over other bytes", signed, func(m *formattest.MemRemote) { m.Docs[sigzipPath] = kitKey.Sigzip([]byte("other")) }, ""},
		{"a .sigzip that holds no signature", signed, func(m *formattest.MemRemote) { m.Docs[sigzipPath] = []byte("PK\x05\x06") }, ""},
		{"a signature of 63 bytes", signed, func(m *formattest.MemRemote) { m.Docs[sigzipPath] = vsxtest.SigzipOf(make([]byte, 63)) }, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, rc := fillHost(t, c.edit)
			fa, err := inspect(t, rc, c.spec, spool(vsxtest.VSIX(c.spec)))
			if c.want == "" {
				if e, ok := errs.As(err); !ok || e.Code != errs.CodeVSXUpstreamSignatureInvalid || e.Kind != errs.UpstreamFailed {
					t.Fatalf("%v, want 502 vsx_upstream_signature_invalid", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if fa.signature != c.want {
				t.Errorf("signature %q, want %q", fa.signature, c.want)
			}
			if c.want != rows.SignatureNotSigned && fa.keyID != kitKey.ID {
				t.Errorf("key %q, want %q", fa.keyID, kitKey.ID)
			}
		})
	}
}

// TestR_VSX_015_OnlyAnUpstreamKeySignsAVsix: a remote with vsx.upstreamKeys stores a signed .vsix only when one of them verifies it: the
// upstream's key outside the list is 502 vsx_upstream_key_untrusted although its signature verifies, before the .vsix is fetched too; a key
// the upstream does not serve leaves the listed keys to check with. A version without a signature stays No signature. Unit over the twin,
// .vsix files of under a kilobyte and keys of a seed.
func TestR_VSX_015_OnlyAnUpstreamKeySignsAVsix(t *testing.T) {
	signed, unsigned := kitSpec(kitKept, ""), kitSpec(kitKept, "linux-x64")
	other := vsxtest.NewKey(8)
	noKey := func(m *formattest.MemRemote) { delete(m.Docs, kitKey.Path()) }
	for _, c := range []struct {
		name string
		spec vsxtest.Spec
		pins string
		edit func(m *formattest.MemRemote)
		want string // the signature's state, or the code of the refusal
	}{
		{"the upstream's key is listed", signed, string(kitKey.PEM()), nil, rows.SignatureVerified},
		{"the upstream's key is one of two", signed, string(other.PEM()) + string(kitKey.PEM()), nil, rows.SignatureVerified},
		{"the upstream's key is not listed", signed, string(other.PEM()), nil, errs.CodeVSXUpstreamKeyUntrusted},
		{"the key is not served, a listed one verifies", signed, string(other.PEM()) + string(kitKey.PEM()), noKey, rows.SignatureVerified},
		{"the key is not served, none verifies", signed, string(other.PEM()), noKey, errs.CodeVSXUpstreamKeyUntrusted},
		{"no signature", unsigned, string(other.PEM()), nil, rows.SignatureNotSigned},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, rc := fillHost(t, c.edit)
			member, err := json.Marshal(map[string]string{"upstreamKeys": c.pins})
			if err != nil {
				t.Fatal(err)
			}
			rc.Settings = member
			fa, err := inspect(t, rc, c.spec, spool(vsxtest.VSIX(c.spec)))
			if got := codeOf(err); err != nil && got != c.want || err == nil && fa.signature != c.want {
				t.Errorf("%+v %v, want %s", fa, err, c.want)
			}
		})
	}
	o := remoteOptions()
	o.Remote, o.Document = kitRemote(kitKept, kitRefused), map[string]any{"vsx": map[string]any{"upstreamKeys": string(other.PEM())}}
	h := formattest.NewHost(New(), o)
	rq, err := h.NewRequest(context.Background(), http.MethodGet, signed.VSIXPath(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := New().Remote().BeforeArtifact(context.Background(), h, rq, formats.Path{Path: signed.VSIXPath()}); codeOf(err) != errs.CodeVSXUpstreamKeyUntrusted {
		t.Errorf("before the fetch: %v, want 502 vsx_upstream_key_untrusted", err)
	}
}

// TestR_VSX_014_AVsixThatIsNotTheOneAskedForIsNotStored: a .vsix of another version, of another platform, of another extension and bytes
// that are no .vsix are 502 upstream_package_mismatch; a version whose row went since the gate read it is 503 with Retry-After. Unit over
// the twin, .vsix files of under a kilobyte.
func TestR_VSX_014_AVsixThatIsNotTheOneAskedForIsNotStored(t *testing.T) {
	_, rc := fillHost(t, nil)
	asked := kitSpec(kitKept, "linux-x64")
	for _, c := range []struct {
		name string
		file []byte
	}{
		{"another version", vsxtest.VSIX(kitSpec(kitRefused, "linux-x64"))},
		{"another platform", vsxtest.VSIX(kitSpec(kitKept, "darwin-arm64"))},
		{"the universal .vsix", vsxtest.VSIX(kitSpec(kitKept, ""))},
		{"another extension", vsxtest.VSIX(vsxtest.Spec{Namespace: "kit", Name: "other", Version: kitKept, Platform: "linux-x64"})},
		{"no zip", []byte("<html>not a .vsix</html>")},
	} {
		_, err := inspect(t, rc, asked, spool(c.file))
		if e, ok := errs.As(err); !ok || e.Code != errs.CodeUpstreamPackageMismatch || e.Kind != errs.UpstreamFailed {
			t.Errorf("%s: %v, want 502 upstream_package_mismatch", c.name, err)
		}
		if _, refused := errs.RefusalOf(err); refused != (c.name == "no zip") {
			t.Errorf("%s: %v is read as a reader's refusal: %t (R-CUR-034)", c.name, err, refused)
		}
	}
	// A member above its bound is the upstream's .vsix refused by Quader's bound: the wrapper keeps the leaf's mark (R-CUR-034).
	_, err := inspect(t, rc, asked, spool(vsixWithLargePackage(t)))
	if b, ok := errs.BoundOf(err); codeOf(err) != errs.CodeUpstreamPackageMismatch || !ok || b.Limit != vsix.MaxPackage {
		t.Errorf("a package.json above its bound: %v (bound %+v, %v), want 502 upstream_package_mismatch with the bound", err, b, ok)
	}
	_, empty := fillHost(t, nil)
	empty.Data = newTwin()
	_, err = inspect(t, empty, asked, spool(vsxtest.VSIX(asked)))
	if e, ok := errs.As(err); !ok || e.Kind != errs.Unavailable || e.RetryAfter == 0 {
		t.Errorf("a version no longer listed: %v, want 503 with Retry-After", err)
	}
}

// TestR_VSX_014_TheGateHoldsTheFetchToTheSha256AndStoresTheSignaturesFiles: before a .vsix is fetched the remote reads the version's
// listing, returns the .sha256's digest for the engine to hold the bytes to and has the .sigzip and the key stored; a version no page
// lists is 404 with no fetch, a listed .sha256 the upstream does not serve and a listed signature without a .sigzip are 502. Unit over the
// kit's host, documents of bytes.
func TestR_VSX_014_TheGateHoldsTheFetchToTheSha256AndStoresTheSignaturesFiles(t *testing.T) {
	signed := kitSpec(kitKept, "")
	sha := signed.Dir() + signed.FileName(".sha256")
	sigzipPath := signed.Dir() + signed.FileName(".sigzip")
	gate := func(up *formattest.MemRemote, spec vsxtest.Spec) (formats.Digests, error) {
		h := testHost(up)
		rq, err := h.NewRequest(context.Background(), http.MethodGet, spec.VSIXPath(), nil)
		if err != nil {
			t.Fatal(err)
		}
		return New().Remote().BeforeArtifact(context.Background(), h, rq, formats.Path{Path: spec.VSIXPath()})
	}
	up := kitRemote(kitKept, kitRefused)
	d, err := gate(up, signed)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(vsxtest.VSIX(signed))
	if !bytes.Equal(d.SHA256, sum[:]) {
		t.Errorf("digest %x, want %x", d.SHA256, sum)
	}
	asked := map[string]bool{}
	for _, a := range up.Asked() {
		asked[a] = true
	}
	for _, p := range []string{sha, sigzipPath, kitKey.Path()} {
		if !asked["metadata "+p] {
			t.Errorf("the gate did not read %s: %v", p, up.Asked())
		}
	}
	if _, err := gate(kitRemote(kitKept, kitRefused), kitSpec("9.9.9", "")); errs.KindOf(err) != errs.NotFound {
		t.Errorf("a version no page lists: %v, want 404", err)
	}
	noSHA := kitRemote(kitKept, kitRefused)
	delete(noSHA.Docs, sha)
	noSHA.NegativeMisses = true
	if _, err := gate(noSHA, signed); codeOf(err) != errs.CodeUpstreamError {
		t.Errorf("a listed .sha256 the upstream does not serve: %v, want 502 upstream_error", err)
	}
	noSig := kitRemote(kitKept, kitRefused)
	delete(noSig.Docs, sigzipPath)
	noSig.NegativeMisses = true
	if _, err := gate(noSig, signed); codeOf(err) != errs.CodeVSXUpstreamSignatureInvalid {
		t.Errorf("a listed signature without a .sigzip: %v, want 502 vsx_upstream_signature_invalid", err)
	}
}

// TestR_VSX_013_AFillRecordsTheVersionWithItsPlatformsAndItsCheck: the first platform's fill creates the version with its .vsix as the
// lead, a second platform's joins it; each .vsix carries its platform as a property and its signature's check in its row; a write that is
// no remote's fill is 409. Unit over the kit's host, .vsix files of under a kilobyte.
func TestR_VSX_013_AFillRecordsTheVersionWithItsPlatformsAndItsCheck(t *testing.T) {
	h := testHost(kitRemote(kitKept, kitRefused))
	for _, spec := range []vsxtest.Spec{kitSpec(kitKept, ""), kitSpec(kitKept, "linux-x64")} {
		if err := filledVSIX(spec)(h); err != nil {
			t.Fatal(err)
		}
	}
	vs := h.StoredVersions()
	if len(vs) != 1 || vs[0].Package != "kit.core" || vs[0].Version != kitKept || vs[0].LeadPath != kitSpec(kitKept, "").VSIXPath() {
		t.Fatalf("versions %+v", vs)
	}
	tw := h.FormatData(ID).(*twin)
	f, ok := tw.file(h.Ref().ID, "kit.core", kitKept, "linux-x64")
	if !ok || f.Signature != rows.SignatureNotSigned || f.ItemID == 0 {
		t.Errorf("file row %+v %v", f, ok)
	}
	err := New().OnCommit(context.Background(), nil, formats.CommitEvent{Origin: formats.OriginUpload, Repo: h.Ref()})
	if errs.KindOf(err) != errs.Conflict {
		t.Errorf("an upload: %v, want 409", err)
	}
}

// TestR_VSX_014_InspectHoldsAVsixToItsPath: the upload's Inspect reads a .vsix as the fill does: the one of its path passes with its
// platform, another is 422 content_refused, as is a path that is no .vsix. Unit, .vsix files of under a kilobyte.
func TestR_VSX_014_InspectHoldsAVsixToItsPath(t *testing.T) {
	spec := kitSpec(kitKept, "linux-x64")
	in := func(path string, file []byte) (*formats.Inspection, error) {
		return New().Inspect(context.Background(), formats.InspectInput{
			Path: formats.Path{Path: path}, Body: spool(file), Limits: New().limits(),
		})
	}
	ins, err := in(spec.VSIXPath(), vsxtest.VSIX(spec))
	if err != nil || ins.Package != "kit.core" || ins.Properties[propPlatform] != "linux-x64" {
		t.Fatalf("%+v %v", ins, err)
	}
	for _, c := range []struct{ name, path string }{
		{"another version's .vsix", kitSpec(kitRefused, "linux-x64").VSIXPath()},
		{"no .vsix", spec.Dir() + spec.FileName(".sha256")},
	} {
		if _, err := in(c.path, vsxtest.VSIX(spec)); codeOf(err) != errs.CodeContentRefused {
			t.Errorf("%s: %v, want 422 content_refused", c.name, err)
		}
	}
}

// vsixWithLargePackage is a .vsix whose package.json declares one byte more than its bound: 64 bytes stand for it, never inflated.
func vsixWithLargePackage(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	f, err := w.CreateRaw(&zip.FileHeader{Name: vsix.PackageMember, Method: zip.Deflate, CompressedSize64: 64, UncompressedSize64: vsix.MaxPackage + 1})
	if err == nil {
		_, err = f.Write(make([]byte, 64))
	}
	if err == nil {
		err = w.Close()
	}
	if err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// cutFile is an upstream whose .vsix does not arrive whole.
type cutFile struct{ *formattest.MemRemote }

func (cutFile) FetchOwn(context.Context, *formats.Request, formats.Path, formats.Digests, int64) ([]byte, error) {
	return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The file could not be read.", errs.WithCause(formats.ErrOwnFetchCut))
}

// TestR_VSX_012_AMembersArchiveIsFetchedForTheFormat: the first member asked of a .vsix the remote does not store has the archive fetched
// for the format alone, never as the client's answer (R-STOR-015); one that does not arrive whole is 502 and names the version. The fake
// upstream stores nothing, so both end there. Unit tier, an archive of a few kilobytes in memory.
func TestR_VSX_012_AMembersArchiveIsFetchedForTheFormat(t *testing.T) {
	const member = "vscode/unpkg/kit/core/" + kitKept + "/extension/package.json"
	for _, cut := range []bool{false, true} {
		up := kitRemote(kitKept)
		o := remoteOptions()
		o.Remote, o.Data = up, newTwin()
		if cut {
			o.Remote = cutFile{up}
		}
		resp := restGet(t, formattest.NewHost(New(), o), member)
		if resp.Code != http.StatusBadGateway || !strings.Contains(resp.Body.String(), "The .vsix of kit.core "+kitKept+" could not be stored.") {
			t.Errorf("cut %v: %d %s", cut, resp.Code, resp.Body)
		}
		own := 0
		for _, a := range up.Asked() {
			if strings.HasPrefix(a, "artifact ") {
				t.Errorf("cut %v: the .vsix was asked as an answer: %s", cut, a)
			}
			if strings.HasPrefix(a, "own ") && strings.HasSuffix(a, ".vsix") {
				own++
			}
		}
		if !cut && own != 1 {
			t.Errorf("asked %q, want the .vsix once", up.Asked())
		}
	}
}

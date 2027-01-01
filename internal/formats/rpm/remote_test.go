package rpm

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/rpm/rows"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/openpgp/openpgptest"
)

// remoteWorld is a remote repository over a fake upstream holding the files, with the rpm member given (nil for none).
func remoteWorld(files map[string][]byte, member json.RawMessage) (*formattest.Host, *formattest.MemRemote) {
	docs, arts := map[string][]byte{}, map[string][]byte{}
	for p, b := range files {
		if rp, ok := parsePath(p); ok && (rp.kind == kindPackage || isMetadataFile(rp) && hashedName(rp.file)) {
			arts[p] = b
		} else {
			docs[p] = b
		}
	}
	rm := &formattest.MemRemote{Docs: docs, Artifacts: arts}
	o := hostOptions()
	o.Class, o.RemoteURL, o.Remote = formats.Remote, remoteUpstream, rm
	if member != nil {
		o.Document = map[string]any{"rpm": member}
	}
	h := formattest.NewHost(New(), o)
	bound(h)
	return h, rm
}

func serve(t *testing.T, h *formattest.Host, p string) *formattest.Response {
	t.Helper()
	r, err := h.Serve(context.Background(), http.MethodGet, p, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// TestR_RPM_015_ARemotePassesTheTreeThrough: repomd.xml, its signature, a metadata file, a package and a dot file of the tree are served
// as the upstream holds them, and signing-key.asc serves rpm.upstreamKeys. Milliseconds; a root of four packages of a few hundred bytes.
func TestR_RPM_015_ARemotePassesTheTreeThrough(t *testing.T) {
	a := newRemotePkg("libfoo", "1.0", "1.el10", "x86_64")
	files := tree(upstreamKey(), a)
	files[remoteRoot+"/.treeinfo"] = []byte("[general]\n")
	h, _ := remoteWorld(files, keyMember(upstreamKey()))
	var primary string
	for p := range files {
		if strings.Contains(p, "-primary.") {
			primary = p
		}
	}
	for _, p := range []string{remoteRoot + "/repodata/" + RepoMD, remoteRoot + "/repodata/" + RepoMDSig, primary, a.path(), remoteRoot + "/.treeinfo"} {
		if r := serve(t, h, p); r.Code != http.StatusOK || !bytes.Equal(r.Body.Bytes(), files[p]) {
			t.Errorf("GET %s = %d, %d bytes; want the upstream's %d bytes", p, r.Code, r.Body.Len(), len(files[p]))
		}
	}
	if r := serve(t, h, SigningKeyFile); r.Code != http.StatusOK || !strings.Contains(r.Body.String(), "BEGIN PGP PUBLIC KEY BLOCK") {
		t.Errorf("signing-key.asc = %d %q", r.Code, r.Body.String())
	}
	bare, _ := remoteWorld(files, nil)
	if r := serve(t, bare, SigningKeyFile); r.Code != http.StatusNotFound {
		t.Errorf("signing-key.asc without upstream keys = %d; want 404", r.Code)
	}
}

// TestR_RPM_016_TheSnapshotAndTheDigests: a served repomd.xml is the root's snapshot and enqueues its parse; a hashed metadata file is
// held to its name, its SHA-256 or SHA-512, and the snapshot's checksum, a package to its parsed row; an unhashed metadata file that is not the one the snapshot
// names is refused with 502 upstream_integrity_mismatch. Milliseconds.
func TestR_RPM_016_TheSnapshotAndTheDigests(t *testing.T) {
	a := newRemotePkg("libfoo", "1.0", "1.el10", "x86_64")
	files := tree(upstreamKey(), a)
	h, _ := remoteWorld(files, nil)
	tw := twinOf(h)
	md := remoteRoot + "/repodata/" + RepoMD
	if r := serve(t, h, md); r.Code != http.StatusOK {
		t.Fatalf("repomd.xml = %d %s", r.Code, r.Body.String())
	}
	snap, found, _ := tw.RemoteRoot(context.Background(), nil, h.Ref().ID, remoteRoot)
	if !found || !bytes.Equal(snap.RepoMD, files[md]) || len(tw.remote.parses) != 1 {
		t.Fatalf("the snapshot: found %v, parses %v", found, tw.remote.parses)
	}
	if serve(t, h, md); len(tw.remote.parses) != 1 {
		t.Errorf("an unchanged repomd.xml enqueued %d parses; want 1", len(tw.remote.parses))
	}
	ad := New().remote.(remoteAdapter)
	var primary string
	for p := range files {
		if strings.Contains(p, "-primary.") {
			primary = p
		}
	}
	rq, err := h.NewRequest(context.Background(), http.MethodGet, primary, nil)
	if err != nil {
		t.Fatal(err)
	}
	d, err := ad.BeforeArtifact(context.Background(), h, rq, formats.Path{Path: primary})
	name := strings.TrimPrefix(primary, remoteRoot+"/repodata/")
	if err != nil || hex.EncodeToString(d.SHA256) != name[:64] || !ad.AddressedByDigest(formats.Path{Path: primary}) {
		t.Errorf("the digests of %s: %x %v", primary, d.SHA256, err)
	}
	if d, _ := ad.BeforeArtifact(context.Background(), h, rq, formats.Path{Path: a.path()}); d.SHA256 != nil {
		t.Errorf("a package no row names is held to %x", d.SHA256)
	}
	listed(h, a)
	if d, _ := ad.BeforeArtifact(context.Background(), h, rq, formats.Path{Path: a.path()}); !bytes.Equal(d.SHA256, a.row().Checksum) {
		t.Errorf("a listed package is held to %x; want %x", d.SHA256, a.row().Checksum)
	}
	// An older upstream's repodata/primary.xml.gz carries no digest in its name: PrepareFill holds it to the snapshot.
	old := []byte(`<?xml version="1.0"?><repomd xmlns="http://linux.duke.edu/metadata/repo"><revision>1</revision>` +
		`<data type="primary"><checksum type="sha256">` + strings.Repeat("ab", 32) + `</checksum>` +
		`<location href="repodata/primary.xml.gz"/><size>3</size></data></repomd>`)
	snap.RepoMD = old
	tw.remote.roots[rootKey(h.Ref().ID, remoteRoot)] = snap
	rc := formats.RemoteContext{Repo: h.Repo(), Data: tw}
	_, err = ad.PrepareFill(context.Background(), rc, formats.Path{Path: remoteRoot + "/repodata/primary.xml.gz"}, "", bytes.NewReader([]byte("abc")), 3)
	if e, ok := errs.As(err); !ok || e.Code != errs.CodeUpstreamIntegrityMismatch {
		t.Errorf("an unhashed primary that is not the snapshot's: %v; want upstream_integrity_mismatch", err)
	}
	// openSUSE names its metadata files by their SHA-512 (Q-RPM-64): held to the name as a SHA-256 name is, an artifact of the tree.
	sum512 := strings.Repeat("c4", 64)
	p512 := formats.Path{Path: remoteRoot + "/repodata/" + sum512 + "-primary.xml.zst"}
	d, err = ad.BeforeArtifact(context.Background(), h, rq, p512)
	if err != nil || hex.EncodeToString(d.SHA512) != sum512 || d.SHA256 != nil || !ad.AddressedByDigest(p512) ||
		New().Classify(p512).Kind != formats.Content {
		t.Errorf("a metadata file named by its SHA-512: %x %x %v", d.SHA512, d.SHA256, err)
	}
	if hashedName(strings.Repeat("c4", 48) + "-primary.xml.zst") {
		t.Error("a name of 96 hex digits is taken as a digest")
	}
}

// TestR_RPM_017_TheUpstreamKeysDecide: with rpm.upstreamKeys, a pair the key verifies is stored with its signer; a pair another key
// signed is refused with 502 rpm_upstream_signature_invalid naming that key while none is stored, and leaves the stored pair served,
// its refusal recorded, once one is; without keys the same pair is served. Milliseconds; ed25519 keys made once per run.
func TestR_RPM_017_TheUpstreamKeysDecide(t *testing.T) {
	a := newRemotePkg("libfoo", "1.0", "1.el10", "x86_64")
	good, forged := tree(upstreamKey(), a), tree(otherKey(), a, newRemotePkg("libfoo", "2.0", "1.el10", "x86_64"))
	md := remoteRoot + "/repodata/" + RepoMD

	h, _ := remoteWorld(forged, keyMember(upstreamKey()))
	r := serve(t, h, md)
	if r.Code != http.StatusBadGateway || !strings.HasPrefix(r.Body.String(), errs.CodeRPMUpstreamSignatureInvalid+": ") ||
		!strings.Contains(r.Body.String(), strings.ToUpper(otherKey().fp)) {
		t.Errorf("another key's pair, none stored = %d %q; want 502 naming %s", r.Code, r.Body.String(), otherKey().fp)
	}

	h, rm := remoteWorld(good, keyMember(upstreamKey()))
	if r := serve(t, h, md); r.Code != http.StatusOK {
		t.Fatalf("the upstream key's pair = %d %s", r.Code, r.Body.String())
	}
	snap, _, _ := twinOf(h).RemoteRoot(context.Background(), nil, h.Ref().ID, remoteRoot)
	if !strings.EqualFold(snap.SignedBy, upstreamKey().fp) {
		t.Errorf("signed by %q; want %s", snap.SignedBy, upstreamKey().fp)
	}
	rm.Docs[md], rm.Docs[md+".asc"] = forged[md], forged[md+".asc"]
	if r := serve(t, h, md); r.Code != http.StatusOK || !bytes.Equal(r.Body.Bytes(), good[md]) {
		t.Errorf("another key's pair beside a stored one = %d; want the stored pair", r.Code)
	}
	if r := serve(t, h, md+".asc"); !bytes.Equal(r.Body.Bytes(), good[md+".asc"]) {
		t.Error("the signature served is not the stored pair's")
	}
	other := strings.ToUpper(otherKey().fp)
	if why := heldRoot(h).Refusal; why.Code != errs.CodeRPMUpstreamSignatureInvalid || !strings.Contains(why.Detail, other) || !slices.Equal(why.Keys, []string{other}) {
		t.Errorf("the refusal recorded: %+v; want the code and the key %s", why, other)
	}
	delete(rm.Docs, md+".asc")
	if r := serve(t, h, md); r.Code != http.StatusOK || !bytes.Equal(r.Body.Bytes(), good[md]) {
		t.Errorf("a repomd.xml without signature beside a stored pair = %d; want the stored pair", r.Code)
	}

	h, _ = remoteWorld(forged, nil)
	if r := serve(t, h, md); r.Code != http.StatusOK || !bytes.Equal(r.Body.Bytes(), forged[md]) {
		t.Errorf("without keys = %d; want the upstream's pair", r.Code)
	}
}

// heldRoot is what a remote holds of the tests' root.
func heldRoot(h *formattest.Host) rows.RemoteRoot {
	snap, _, _ := twinOf(h).RemoteRoot(context.Background(), nil, h.Ref().ID, remoteRoot)
	return snap
}

// TestR_RPM_017_ARefusalEndsWithTheStateTheRemoteHolds: a refusal recorded while the upstream sent another key's pair is taken back once
// the upstream answers with the stored pair again, and a change of the keys that verifies the stored pair leaves the time it was stored
// (Q-RPM-27610). Milliseconds; a root of one package of a few hundred bytes.
func TestR_RPM_017_ARefusalEndsWithTheStateTheRemoteHolds(t *testing.T) {
	pkg := newRemotePkg("libfoo", "1.0", "1.el10", "x86_64")
	good, forged := tree(upstreamKey(), pkg), tree(otherKey(), pkg)
	md := remoteRoot + "/repodata/" + RepoMD
	h, rm := remoteWorld(tree(upstreamKey(), pkg), keyMember(upstreamKey()))
	read := func(step string) {
		t.Helper()
		if r := serve(t, h, md); r.Code != http.StatusOK || !bytes.Equal(r.Body.Bytes(), good[md]) {
			t.Fatalf("%s: %d; want the stored pair", step, r.Code)
		}
	}
	read("the first fill")
	stored := heldRoot(h)
	rm.Docs[md], rm.Docs[md+".asc"] = forged[md], forged[md+".asc"]
	read("another key's pair")
	if !heldRoot(h).Refusal.Set() {
		t.Fatal("no refusal is recorded")
	}
	rm.Docs[md], rm.Docs[md+".asc"] = stored.RepoMD, stored.Signature
	read("the stored pair again")
	if snap := heldRoot(h); snap.Refusal.Set() || !snap.RefusedAt.IsZero() {
		t.Errorf("the upstream answers with the stored pair again, the refusal stays: %+v", snap.Refusal)
	}

	keys, err := keysOf(keyMember(upstreamKey(), otherKey()))
	if err != nil {
		t.Fatal(err)
	}
	pair := fetchedPair{repoMD: stored.RepoMD, sig: stored.Signature, repoMDSum: stored.RepoMDSHA256, sigSum: stored.SignatureSHA256, fetchedAt: time.Now().Add(time.Hour)}
	got, _, err := takeSnapshot(context.Background(), twinOf(h), h.Ref().ID, "https://rpm.example.com/", remoteRoot, keys, func(context.Context) (fetchedPair, error) { return pair, nil })
	if err != nil {
		t.Fatal(err)
	}
	if snap := heldRoot(h); !snap.FetchedAt.Equal(stored.FetchedAt) || snap.KeysSHA256 != keys.sum || got.KeysSHA256 != keys.sum {
		t.Errorf("under new keys: stored at %s, want %s and the new keys", snap.FetchedAt, stored.FetchedAt)
	}
}

// TestR_RPM_017_ARevisionIsATimeOrAName: createrepo_c's Unix seconds are the time the upstream wrote the root, a name of the upstream's own
// and a number that is a date's digits are none (Q-RPM-27610). Microseconds, no data.
func TestR_RPM_017_ARevisionIsATimeOrAName(t *testing.T) {
	if at, ok := RevisionTime("1782210000"); !ok || at.Unix() != 1782210000 || at.Location() != time.UTC {
		t.Errorf("1782210000 = %s, %v", at, ok)
	}
	for _, name := range []string{"", "10-stream", "10.3", "20261224", "4102444801", "-1"} {
		if at, ok := RevisionTime(name); ok {
			t.Errorf("%q = %s, want no time", name, at)
		}
	}
}

// TestR_RPM_017_AnExpiredKeyVerifiesTheMetadataOfAnArchive: with rpm.acceptExpiredKeys a remote serves the pair a key that has expired since
// signed while it was valid, and refuses one signed after the key's end; the stored pair of the setting is verified again once the setting
// is off, and refused then with 502 rpm_upstream_signature_invalid (Q-RPM-14500). Milliseconds, a key of 1 KB made by the test, one package.
func TestR_RPM_017_AnExpiredKeyVerifiesTheMetadataOfAnArchive(t *testing.T) {
	created := time.Now().Add(-1000 * 24 * time.Hour)
	vendor := openpgptest.SignerOf(t, "Vendor 2022", "keys@example.com", created, 365*24*time.Hour)
	files := tree(upstreamKey(), newRemotePkg("libfoo", "1.0", "1.el10", "x86_64"))
	md := files[repoMDPath(remoteRoot)]
	fetched := func(signed time.Time) func(context.Context) (fetchedPair, error) {
		p := fetchedPair{repoMD: md, sig: vendor.Detached(t, md, signed), repoMDSum: sha256.Sum256(md)}
		p.sigSum = sha256.Sum256(p.sig)
		return func(context.Context) (fetchedPair, error) { return p, nil }
	}
	inTime, late := fetched(created.Add(30*24*time.Hour)), fetched(created.Add(400*24*time.Hour))
	h, _ := remoteWorld(files, nil)
	take := func(accept bool, fetch func(context.Context) (fetchedPair, error)) error {
		member, err := json.Marshal(map[string]any{"upstreamKeys": vendor.Public, "acceptExpiredKeys": accept})
		if err != nil {
			t.Fatal(err)
		}
		keys, err := keysOf(member)
		if err != nil {
			t.Fatal(err)
		}
		_, _, err = takeSnapshot(context.Background(), twinOf(h), h.Ref().ID, "https://rpm.example.com/", remoteRoot, keys, fetch)
		return err
	}
	for _, c := range []struct {
		name   string
		accept bool
		fetch  func(context.Context) (fetchedPair, error)
		served bool
	}{
		{"signed in time, without the setting", false, inTime, false},
		{"signed late, with the setting", true, late, false},
		{"signed in time, with the setting", true, inTime, true},
		{"the same pair, the setting switched off", false, inTime, false},
		{"the same pair, the setting on again", true, inTime, true},
	} {
		err := take(c.accept, c.fetch)
		if e, ok := errs.As(err); (err == nil) != c.served || (err != nil && (!ok || e.Code != errs.CodeRPMUpstreamSignatureInvalid)) {
			t.Errorf("%s: %v, want it served: %v", c.name, err, c.served)
		}
	}
}

// TestR_RPM_016_ACachedPackageIsAVersion: a package a remote's fill stores is the version its parsed row names, and goes with its file.
// Milliseconds.
func TestR_RPM_016_ACachedPackageIsAVersion(t *testing.T) {
	a := newRemotePkg("libfoo", "1.0", "1.el10", "x86_64")
	h, _ := remoteWorld(tree(upstreamKey(), a), nil)
	listed(h, a)
	if r := serve(t, h, a.path()); r.Code != http.StatusOK {
		t.Fatalf("GET %s = %d", a.path(), r.Code)
	}
	if _, err := h.Fill(context.Background(), formats.Path{Path: a.path()}, MediaType, a.body, nil); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	vs, _, err := h.Packages().Versions(ctx, h.Ref(), "libfoo")
	if err != nil || len(vs) != 1 || vs[0].Version != a.evr {
		t.Fatalf("the versions: %+v %v; want %s", vs, err, a.evr)
	}
	rq, err := h.NewRequest(ctx, http.MethodGet, a.path(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.Remove(ctx, rq, "delete", a.path()); err != nil {
		t.Fatal(err)
	}
	if vs, _, _ := h.Packages().Versions(ctx, h.Ref(), "libfoo"); len(vs) != 0 {
		t.Errorf("the version stayed with its file gone: %+v", vs)
	}
}

// TestR_RPM_018_TheShadowingLookupReadsTheVirtualsRoots: a name is served when a parsed row of a root the virtual lists names it, or the
// parse left out a package of it; a
// root without rows leaves the answer unknown and asks the parse to fetch it; a virtual that lists no root serves none of the remote.
// Microseconds.
func TestR_RPM_018_TheShadowingLookupReadsTheVirtualsRoots(t *testing.T) {
	a := newRemotePkg("libfoo", "1.0", "1.el10", "x86_64")
	h, _ := remoteWorld(tree(upstreamKey(), a), nil)
	ad := New().remote.(remoteAdapter)
	via := func(paths ...string) json.RawMessage {
		b, _ := json.Marshal(map[string]any{"paths": paths}) //nolint:errchkjson // a map of strings encodes
		return b
	}
	ask := func(name string, paths ...string) (bool, bool) {
		served, known, err := formattest.NameFacts(ad.ServesName(context.Background(), h, formats.NameQuery{Remote: h.Ref(), ViaSettings: via(paths...), Name: name}))
		if err != nil {
			t.Fatal(err)
		}
		return served, known
	}
	if served, known := ask("libfoo"); served || !known {
		t.Errorf("no paths: served %v known %v; want false true", served, known)
	}
	if served, known := ask("libfoo", remoteRoot); served || known || len(twinOf(h).remote.parses) != 1 {
		t.Errorf("an unparsed root: served %v known %v, parses %v", served, known, twinOf(h).remote.parses)
	}
	if r := serve(t, h, remoteRoot+"/repodata/"+RepoMD); r.Code != http.StatusOK {
		t.Fatal(r.Code)
	}
	listed(h, a)
	if served, known := ask("libfoo", remoteRoot); !served || !known {
		t.Errorf("a listed name: served %v known %v", served, known)
	}
	if served, known := ask("other", remoteRoot); served || !known {
		t.Errorf("an unlisted name: served %v known %v", served, known)
	}
	twinOf(h).remote.leftOut = map[string][]string{rootKey(h.Ref().ID, remoteRoot): {"odd"}}
	if served, known := ask("odd", remoteRoot); !served || !known {
		t.Errorf("a name the parse left out: served %v known %v", served, known)
	}
}

// TestR_RPM_018_TheRowsParsedBeforeAreNamedForARenewedRoot: a name no row lists rests on the repomd.xml of each root of the scope. Where the
// remote took a later one whose primary is not parsed, or stores one of which it has no snapshot, the answer is not known and names the
// roots behind with the time of their rows; none where one of them never had rows or its time is not known. A renewal is asked for by the
// roots of the documents (R-RPM-018, R-REPO-048). Microseconds, no upstream.
func TestR_RPM_018_TheRowsParsedBeforeAreNamedForARenewedRoot(t *testing.T) {
	const other = "10/AppStream/x86_64/os"
	h, _ := remoteWorld(nil, nil)
	tw, ad, id := twinOf(h), New().remote.(remoteAdapter), h.Ref().ID
	q := formats.NameQuery{Remote: h.Ref(), ViaSettings: json.RawMessage(`{"paths":["` + remoteRoot + `","` + other + `"]}`), Name: "absent"}
	docs := []formats.Path{{Path: repoMDPath(remoteRoot)}, {Path: repoMDPath(other)}}
	tw.remote.roots = map[string]rows.RemoteRoot{}
	for _, root := range []string{remoteRoot, other} {
		tw.remote.roots[rootKey(id, root)] = rows.RemoteRoot{Root: root, RepoMDSHA256: [32]byte{1}}
		tw.parsed(id, root)
	}
	first := tw.remote.parsedAt[rootKey(id, remoteRoot)]
	behind := []formats.FormerList{{Path: docs[0], ParsedAt: first}}
	ask := func(what string, known bool, former []formats.FormerList) {
		t.Helper()
		a, err := ad.ServesName(t.Context(), h, q)
		if err != nil || a.Served || a.Known != known || !slices.Equal(a.Rests, docs) || !slices.Equal(a.Former, former) {
			t.Errorf("%s: %+v, %v; want known %v, resting on %v, with the former lists %v", what, a, err, known, docs, former)
		}
	}
	ask("both roots parsed", true, nil)

	tw.remote.later = []string{remoteRoot}
	ask("a repomd.xml without a snapshot", false, behind)
	if !slices.Equal(tw.remote.renewals, []string{remoteRoot}) {
		t.Errorf("the renewals %v, want the one of %s", tw.remote.renewals, remoteRoot)
	}
	tw.remote.later = nil

	k := rootKey(id, remoteRoot)
	r := tw.remote.roots[k]
	r.RepoMDSHA256 = [32]byte{2}
	tw.remote.roots[k] = r
	ask("a snapshot whose primary is not parsed", false, behind)
	if n := len(tw.remote.parses); n == 0 || !slices.Equal(tw.remote.parses[n-1], []string{remoteRoot}) {
		t.Errorf("the parses asked for: %v, want the last one of %s alone", tw.remote.parses, remoteRoot)
	}
	delete(tw.remote.parsedAt, k)
	ask("a root whose rows have no time", false, nil)

	tw.remote.renewals = nil
	if err := ad.RenewNames(t.Context(), h, q, docs); err != nil || !slices.Equal(tw.remote.renewals, []string{remoteRoot, other}) {
		t.Errorf("the roots asked to be renewed: %v, %v; want those of both documents", tw.remote.renewals, err)
	}
}

// TestR_RPM_018_AnOfflineRemoteServesOnlyWhatItStores: an offline remote that stores no index of a root the virtual lists does not serve
// a name and asks for no parse, one that holds a package file of the name does; a stored primary without rows, in whichever form, leaves
// the answer unknown until its parse, beside a root nothing is stored of as well; the parsed rows then decide. The same remote online is
// unknown throughout. A parse that ends between the lookup's two reads is found by its rows (R-REPO-048 step 3). Microseconds.
func TestR_RPM_018_AnOfflineRemoteServesOnlyWhatItStores(t *testing.T) {
	const other = "10/AppStream/x86_64/os"
	a := newRemotePkg("libfoo", "1.0", "1.el10", "x86_64")
	h, _ := remoteWorld(tree(upstreamKey(), a), nil)
	tw := twinOf(h)
	ask := func(name string, offline bool) string {
		t.Helper()
		served, known, err := formattest.NameFacts(New().remote.(remoteAdapter).ServesName(context.Background(), h, formats.NameQuery{
			Remote: h.Ref(), ViaSettings: json.RawMessage(`{"paths":["` + remoteRoot + `","` + other + `"]}`), Name: name, Offline: offline,
		}))
		switch {
		case err != nil:
			t.Fatal(err)
		case served:
			return "served"
		case known:
			return "not served"
		}
		return "unknown"
	}
	want := func(when, name string, offline bool, answer string) {
		t.Helper()
		if got := ask(name, offline); got != answer {
			t.Errorf("%s, %s, offline %v: %s, want %s", when, name, offline, got, answer)
		}
	}
	want("nothing stored", "libfoo", true, "not served")
	if n := len(tw.remote.parses); n != 0 {
		t.Errorf("an offline remote that stores nothing was asked for %d parses", n)
	}
	want("nothing stored", "libfoo", false, "unknown")
	tw.remote.held = []string{"libheld"}
	want("a held package file", "libheld", true, "served")

	if r := serve(t, h, remoteRoot+"/repodata/"+RepoMD); r.Code != http.StatusOK {
		t.Fatal(r.Code)
	}
	want("a repomd.xml whose primary is not stored", "libfoo", true, "not served")
	tw.remote.stored = primariesOf(remoteRoot, tw.remote.roots[rootKey(h.Ref().ID, remoteRoot)].RepoMD)
	if len(tw.remote.stored) == 0 {
		t.Fatal("the tree's repomd.xml names no primary")
	}
	before := len(tw.remote.parses)
	want("a stored primary not parsed", "libfoo", true, "unknown")
	if n := tw.remote.parses[before:]; len(n) != 1 || strings.Join(n[0], ",") != remoteRoot {
		t.Errorf("the parses asked for: %v, want the one of %s", n, remoteRoot)
	}
	want("a stored primary not parsed", "absent", true, "unknown")

	listed(h, a)
	want("a parsed primary", "libfoo", true, "served")
	want("a parsed primary", "absent", true, "not served")
	want("a parsed primary, the other root unread", "absent", false, "unknown")
}

// offlineUpstream is an offline remote's upstream: the documents it stores, not_cached_offline for every other.
type offlineUpstream struct {
	discover.Upstream
	docs map[string][]byte
}

func (offlineUpstream) Settings() json.RawMessage { return nil }

func (offlineUpstream) Base() *url.URL {
	return &url.URL{Scheme: "https", Host: "rpm.example.com", Path: "/"}
}

func (u offlineUpstream) Document(_ context.Context, p, _ string) ([]byte, bool, error) {
	if b, ok := u.docs[p]; ok {
		return b, true, nil
	}
	return nil, false, errs.E(errs.NotFound, errs.CodeNotCachedOffline, "The remote is offline.")
}

// TestR_RPM_016_AnOfflineRemotesMissIsNoAnswerOfItsUpstream: a root whose repomd.xml.asc the offline remote does not store keeps serving
// its stored snapshot, and a root of which it stores nothing fails with an error that is no 404 of the upstream. Microseconds.
func TestR_RPM_016_AnOfflineRemotesMissIsNoAnswerOfItsUpstream(t *testing.T) {
	files := tree(upstreamKey(), newRemotePkg("libfoo", "1.0", "1.el10", "x86_64"))
	h, _ := remoteWorld(files, nil)
	md := remoteRoot + "/repodata/" + RepoMD
	if r := serve(t, h, md); r.Code != http.StatusOK {
		t.Fatal(r.Code)
	}
	up := offlineUpstream{docs: map[string][]byte{md: files[md]}}
	got, err := SnapshotRoot(context.Background(), twinOf(h), up, h.Ref().ID, remoteRoot)
	if err != nil || !bytes.Equal(got, files[md]) {
		t.Errorf("the stored root offline: %d bytes, %v; want its repomd.xml", len(got), err)
	}
	if err := FetchRoot(context.Background(), twinOf(h), up, h.Ref().ID, "other"); err == nil || errs.IsUpstreamNotFound(err) {
		t.Errorf("a root the offline remote does not store: %v; want an error that says nothing of the upstream", err)
	}
}

// TestR_REPO_048_TheNameScopeIsWhatTheNameServerReads: the scope the shadowing check compares, by the setting the descriptor declares
// (catalog.Facts.NameScope), is the one a question reads: no root for a repository that sets none. No data.
func TestR_REPO_048_TheNameScopeIsWhatTheNameServerReads(t *testing.T) {
	r := catalog.NewRegistry()
	r.Register(formats.CatalogEntry(New()))
	e, _ := r.Lookup(string(ID))
	for _, member := range []string{"", `{"paths":["10/AppStream","10/BaseOS"]}`} {
		want := append([]string{}, scopeRoots(formats.NameQuery{ViaSettings: json.RawMessage(member)})...)
		if got := e.ScopeOf(json.RawMessage(member))["paths"]; !slices.Equal(got, want) || got == nil {
			t.Errorf("%s: compared %q, read %q", member, got, want)
		}
	}
}

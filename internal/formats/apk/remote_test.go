package apk

import (
	"bytes"
	"context"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/apk/adb"
	"github.com/guided-traffic/quader/internal/formats/apk/advisorykey"
	"github.com/guided-traffic/quader/internal/formats/apk/apkindex"
	"github.com/guided-traffic/quader/internal/formats/apk/apktest"
	"github.com/guided-traffic/quader/internal/formats/apk/dirindex"
	"github.com/guided-traffic/quader/internal/formats/apk/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/formattest/crafted"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// The remote's own rules beside the kit (R-APK-015, R-APK-016, R-APK-017): every case reads indexes of three packages and packages of
// about 600 bytes; the keys are made once per run.

const remoteDir = "v3.25/main/x86_64"

func codeOf(err error) string {
	if e, ok := errs.As(err); ok {
		return e.Code
	}
	return ""
}

func prepare(t *testing.T, path string, doc []byte, settings json.RawMessage) (*indexFill, error) {
	t.Helper()
	p, err := remoteAdapter{f: New()}.PrepareFill(t.Context(), formats.RemoteContext{Settings: settings}, formats.Path{Path: path}, "", bytes.NewReader(doc), int64(len(doc)))
	if err != nil {
		return nil, err
	}
	fill, _ := p.Data.(*indexFill)
	return fill, nil
}

// TestR_APK_016_AnIndexIsStoredOnlyIfAnUpstreamKeyVerifiesIt: a v2 and a v3 index that a key of apk.upstreamKeys signs is prepared with
// its rows and the keys' sum; one another key signs, one of a remote without keys and one that does not parse are refused with 502
// before anything is stored, the signature's refusal naming the key the index names.
func TestR_APK_016_AnIndexIsStoredOnlyIfAnUpstreamKeyVerifiesIt(t *testing.T) {
	a, b := newRemotePkg("libfoo", "1.0-r0", "x86_64"), newRemotePkg("libbar", "2.0-r0", "x86_64")
	trusted := keyMember(upstreamKey())
	for _, c := range []struct {
		name string
		path string
		doc  []byte
	}{
		{"v2", remoteDir + "/" + IndexV2, indexV2("x86_64", upstreamKey(), a, b)},
		{"v3", remoteDir + "/" + IndexV3, indexV3(upstreamKey(), a, b)},
	} {
		fill, err := prepare(t, c.path, c.doc, trusted)
		if err != nil || fill == nil || len(fill.entries) != 2 || fill.record.Dir != remoteDir || fill.record.KeysSHA256 != sha256Of([]byte(SettingsOf(trusted).UpstreamKeys)) {
			t.Fatalf("%s signed by the upstream's key: %+v, %v", c.name, fill, err)
		}
	}

	otherID, err := adb.KeyID(&otherKey().PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, path string
		doc        []byte
		settings   json.RawMessage
		code, says string
	}{
		{"v2 of another key", remoteDir + "/" + IndexV2, indexV2("x86_64", otherKey(), a), trusted, errs.CodeAPKUpstreamSignatureInvalid, "upstream.rsa.pub"},
		{"v3 of another key", remoteDir + "/" + IndexV3, indexV3(otherKey(), a), trusted, errs.CodeAPKUpstreamSignatureInvalid, hex.EncodeToString(otherID[:])},
		{"a remote without keys", remoteDir + "/" + IndexV2, indexV2("x86_64", upstreamKey(), a), nil, errs.CodeAPKUpstreamSignatureInvalid, "no apk.upstreamKeys"},
		{"no index", remoteDir + "/" + IndexV2, []byte("\x1f\x8b\x08\x00 not an index"), trusted, errs.CodeUpstreamError, ""},
	} {
		_, err := prepare(t, c.path, c.doc, c.settings)
		if codeOf(err) != c.code || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: %v, want %s naming %q", c.name, err, c.code, c.says)
		}
	}
}

// fillOf inspects a fetched package file of the directory against the twin's rows, under the upstream's key.
func fillOf(t *testing.T, tw *twin, file string, body []byte) error {
	t.Helper()
	return fillUnder(t, tw, keyMember(upstreamKey()), file, body)
}

// fillUnder is fillOf of a remote whose settings are member.
func fillUnder(t *testing.T, tw *twin, member json.RawMessage, file string, body []byte) error {
	t.Helper()
	in := crafted.Input{Name: file, Size: int64(len(body)), Open: func() io.ReadCloser { return io.NopCloser(bytes.NewReader(body)) }, ReaderAt: bytes.NewReader(body)}
	rc := formats.RemoteContext{Repo: &repository.Repository{ID: "1"}, Data: tw, Settings: member}
	_, err := remoteAdapter{f: New()}.InspectFill(t.Context(), rc, formats.Path{Path: remoteDir + "/" + file}, formattest.SpoolOf(in))
	return err
}

// TestR_APK_015_AFetchedPackageIsTheOneItsIndexLists: a package whose identity a stored index of its directory lists for its name and
// version passes; one with the same name and version and other bytes, one its file name does not name and one that is no package are
// refused with 502 apk_identity_mismatch, so nothing is stored. One no index lists any more is tried again: the gate found it listed.
func TestR_APK_015_AFetchedPackageIsTheOneItsIndexLists(t *testing.T) {
	tw := newTwin()
	listedPkg := newRemotePkg("libfoo", "1.0-r0", "x86_64")
	path := remoteDir + "/" + IndexV2
	if err := tw.PutRemoteIndex(t.Context(), nil, 1, vouched(path, remoteDir), entriesOf(path, remoteDir, infosOf([]remotePkg{listedPkg}))); err != nil {
		t.Fatal(err)
	}
	if err := fillOf(t, tw, FileName("libfoo", "1.0-r0"), listedPkg.body); err != nil {
		t.Fatalf("the listed package: %v", err)
	}
	forged := apktest.Build(apktest.Spec{Name: "libfoo", Version: "1.0-r0", Arch: "x86_64", Data: "other bytes\n"})
	for name, c := range map[string]struct {
		file string
		body []byte
	}{
		"other bytes":       {FileName("libfoo", "1.0-r0"), forged},
		"another file name": {FileName("libfoo", "1.1-r0"), listedPkg.body},
		"no package at all": {FileName("libfoo", "1.0-r0"), []byte("not a package")},
	} {
		if err := fillOf(t, tw, c.file, c.body); codeOf(err) != errs.CodeAPKIdentityMismatch {
			t.Errorf("%s: %v, want %s", name, err, errs.CodeAPKIdentityMismatch)
		}
	}
	if err := fillOf(t, tw, FileName("libbaz", "1.0-r0"), apktest.Package("libbaz", "1.0-r0", "x86_64")); codeOf(err) != errs.CodeUnavailable {
		t.Errorf("no index lists it: %v, want %s", err, errs.CodeUnavailable)
	}
}

// v3Package is an unsigned v3 package without data: the smallest file apk's schema pckg allows, its values written one after another.
func v3Package(name, version, origin, description string) []byte {
	payload := make([]byte, 8) // the header, whose second word is the root
	put := func(typ uint32, count int, body []byte) uint32 {
		payload = append(payload, make([]byte, (4-len(payload)%4)%4)...)
		off := uint32(len(payload))                                                         //nolint:gosec // G115: a test's block of a megabyte
		payload = append(binary.LittleEndian.AppendUint32(payload, uint32(count)), body...) //nolint:gosec // G115: as above
		return typ<<28 | off
	}
	text := func(s string) uint32 {
		if s == "" {
			return 0
		}
		return put(0xa, len(s), []byte(s))
	}
	object := func(fields ...uint32) uint32 {
		var b []byte
		for _, f := range fields {
			b = binary.LittleEndian.AppendUint32(b, f)
		}
		return put(0xe, len(fields)+1, b)
	}
	info := object(text(name), text(version), 0, text(description), text("x86_64"), text("MIT"), text(origin))
	binary.LittleEndian.PutUint32(payload[4:], object(info))
	file := binary.LittleEndian.AppendUint32([]byte("ADB.pckg"), uint32(len(payload)+4)) //nolint:gosec // G115: as above
	file = append(file, payload...)
	return append(file, make([]byte, (8-(len(payload)+4)%8)%8)...)
}

// TestR_APK_015_APackageAnUploadWouldRefuseForItsEntryIsMarked: a package the upstream's index names whose entry is larger than an upload's
// may be is stored with the property apk.unread, the code of the upload's refusal, and a row that names the file and holds none of its texts
// but an origin that is a package's name, by which the advisories still find it (R-APK-023); so is one with a line longer than apk reads. One
// within the rule is recorded whole (Q-APK-16631). Unit tier, 1 MB built in the test.
func TestR_APK_015_APackageAnUploadWouldRefuseForItsEntryIsMarked(t *testing.T) {
	large := strings.Repeat("d", dirindex.MaxEntryBytes)
	line := apktest.Build(apktest.Spec{
		Name: "libcrypto3", Version: "3.5.0-r0", Arch: "x86_64", Origin: "openssl", Depends: []string{"musl"},
		Info: []string{"maintainer = " + strings.Repeat("m", apkindex.MaxLineBytes)},
	})
	path := remoteDir + "/" + FileName("libcrypto3", "3.5.0-r0")
	for _, c := range []struct {
		name           string
		body           []byte
		origin, unread string
		key            string // what the advisories match the stored file by
	}{
		{"an entry above the bound", v3Package("libcrypto3", "3.5.0-r0", "openssl", large), "openssl", errs.CodeTooLarge, "v3.25/openssl"},
		{"an entry within it", v3Package("libcrypto3", "3.5.0-r0", "openssl", "small"), "openssl", "", "v3.25/openssl"},
		{"an origin that is no name", v3Package("libcrypto3", "3.5.0-r0", "a "+large, "small"), "", errs.CodeTooLarge, "v3.25/libcrypto3"},
		{"a line longer than apk reads", line, "openssl", errs.CodeTooLarge, "v3.25/openssl"},
	} {
		in, err := readPackage(bytes.NewReader(c.body), New().Descriptor().Limits, nil)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		o := remoteHost()
		o.Class, o.RemoteURL = formats.Remote, "https://apk.upstream.test/"
		h := formattest.NewHost(New(), o)
		if err := listed(h, remoteDir, remotePkg{body: c.body, info: in.info}); err != nil {
			t.Fatal(err)
		}
		ins, err := remoteAdapter{f: New()}.InspectFill(t.Context(), formats.RemoteContext{Repo: h.Repo(), Data: twinOf(h), Settings: keyMember(upstreamKey())}, formats.Path{Path: path}, formattest.Spool(c.body))
		if err != nil {
			t.Fatalf("%s: InspectFill: %v", c.name, err)
		}
		cm, err := h.Fill(t.Context(), formats.Path{Path: path}, MediaType, c.body, ins)
		if err != nil {
			t.Fatalf("%s: the fill: %v", c.name, err)
		}
		props, row := h.ItemProperties(cm.Item.ID), twinOf(h).rows[cm.Item.ID]
		if props["apk.unread"] != c.unread || props["apk.name"] != "libcrypto3" || props["apk.version"] != "3.5.0-r0" ||
			props["apk.arch"] != "x86_64" || props["apk.path"] != "v3.25/main" || props["apk.origin"] != c.origin {
			t.Errorf("%s: the properties %v", c.name, props)
		}
		if k, ok := advisorykey.KeyOf("", row.Dir, row.Name, row.Origin); !ok || k != c.key {
			t.Errorf("%s: the advisories match it by %q, want %q", c.name, k, c.key)
		}
		want := in.row(formats.CommitEvent{Item: cm.Item, Repo: h.Ref(), Size: int64(len(c.body)), Digests: formats.Digests{SHA256: row.SHA256[:]}}, mustPath(t, path))
		if c.unread != "" {
			want.Origin, want.BuildTime, want.ProviderPriority = c.origin, 0, 0
			want.Description, want.URL, want.License, want.Maintainer, want.Commit = "", "", "", "", ""
			want.Depends, want.Provides, want.InstallIf, want.Replaces = []string{}, []string{}, []string{}, []string{}
		}
		if row.SHA256 != sha256.Sum256(c.body) || !reflect.DeepEqual(row, want) {
			t.Errorf("%s: the row %.300v, want %.300v", c.name, row, want)
		}
	}
}

func mustPath(t *testing.T, p string) apkPath {
	t.Helper()
	ap, ok := parsePath(p)
	if !ok {
		t.Fatalf("%s is no path of the layout", p)
	}
	return ap
}

// TestR_APK_015_NoChecksumPolicyButTheDefaultApplies: every package is held to its index's identity whatever the policy says, so ignore
// and pass-through are not applicable, and require is not either: an index names no digest of a package's file, and the engine would
// refuse every package before its fetch (Q-APK-78). The repository validation's 422 for each is its own test's; that the gate announces
// no SHA-256 is the kit's check 28. Unit tier, microseconds.
func TestR_APK_015_NoChecksumPolicyButTheDefaultApplies(t *testing.T) {
	if d := New().Descriptor(); !d.ChecksumAlwaysVerified || !d.VerifyAnnouncedDigests || !d.ChecksumRequireUnsupported {
		t.Errorf("ChecksumAlwaysVerified %t, VerifyAnnouncedDigests %t, ChecksumRequireUnsupported %t, want all three",
			d.ChecksumAlwaysVerified, d.VerifyAnnouncedDigests, d.ChecksumRequireUnsupported)
	}
}

// TestR_APK_016_AKeyChangeReverifiesTheStoredIndex: a stored index whose record names other keys than the remote's is verified again
// when it is served (Q-APK-37): with keys that verify it the record takes their sum and the index is served; with keys that do not,
// the answer is 502 apk_upstream_signature_invalid.
func TestR_APK_016_AKeyChangeReverifiesTheStoredIndex(t *testing.T) {
	doc := indexV2("x86_64", upstreamKey(), newRemotePkg("libfoo", "1.0-r0", "x86_64"))
	path := remoteDir + "/" + IndexV2
	serve := func(member json.RawMessage) (*formattest.Response, *twin) {
		tw := newTwin()
		if err := tw.PutRemoteIndex(t.Context(), nil, 1, rows.RemoteIndex{Path: path, Dir: remoteDir, DocSHA256: sha256Of(doc), KeysSHA256: [32]byte{1}}, nil); err != nil {
			t.Fatal(err)
		}
		o := hostOptions()
		o.Data, o.Class, o.RemoteURL = tw, formats.Remote, "https://apk.upstream.test/"
		o.Document = map[string]any{"apk": member}
		o.Remote = &formattest.MemRemote{Docs: map[string][]byte{path: doc}}
		res, err := formattest.NewHost(New(), o).Serve(context.Background(), http.MethodGet, path, nil, false)
		if err != nil {
			t.Fatal(err)
		}
		return res, tw
	}
	trusted := keyMember(otherKey(), upstreamKey())
	res, tw := serve(trusted)
	if res.Code != http.StatusOK || !bytes.Equal(res.Body.Bytes(), doc) || tw.indexes[path].KeysSHA256 != sha256Of([]byte(SettingsOf(trusted).UpstreamKeys)) {
		t.Fatalf("keys that verify it: %d %s, record %x", res.Code, res.Body.String(), tw.indexes[path].KeysSHA256)
	}
	res, tw = serve(keyMember(otherKey()))
	if res.Code != http.StatusBadGateway || !strings.Contains(res.Body.String(), errs.CodeAPKUpstreamSignatureInvalid) || tw.indexes[path].KeysSHA256 != [32]byte{1} {
		t.Fatalf("keys that do not verify it: %d %s", res.Code, res.Body.String())
	}
}

// rotated is a remote whose upstream signs with another key since the stored documents were fetched: asked past its stored ones, it has the
// new ones from then on.
type rotated struct {
	*formattest.MemRemote
	fresh map[string][]byte
	since []time.Time
}

func (r *rotated) MetadataSince(ctx context.Context, rq *formats.Request, p formats.Path, variant string, since time.Time) (*formats.RemoteDocument, error) {
	r.since = append(r.since, since)
	r.Docs[p.Path] = r.fresh[p.Path]
	return r.Metadata(ctx, rq, p, variant)
}

// TestR_APK_016_AStoredIndexTheNewKeysDoNotVerifyIsFetchedAgain: after a change of the keys a stored index the new ones do not verify is
// asked for again, past the change, and served as the upstream has it now; where that is no better the answer is 502 (Q-APK-22661). A
// virtual repository does the same for a member its caller may fill, whose next request asks nothing, and asks nothing for a member the
// caller may not fill. Unit tier, indexes of one package, milliseconds.
func TestR_APK_016_AStoredIndexTheNewKeysDoNotVerifyIsFetchedAgain(t *testing.T) {
	foo, bar := newRemotePkg("libfoo", "1.0-r0", "x86_64"), newRemotePkg("libbar", "2.0-r0", "x86_64")
	changed := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	for _, name := range []string{IndexV2, IndexV3} {
		path := remoteDir + "/" + name
		index := func(key *rsa.PrivateKey, p remotePkg) []byte {
			if name == IndexV2 {
				return indexV2("x86_64", key, p)
			}
			return indexV3(key, p)
		}
		stale, fresh := index(upstreamKey(), foo), index(otherKey(), bar)
		upstream := func(serves []byte) *rotated {
			return &rotated{MemRemote: &formattest.MemRemote{Docs: map[string][]byte{path: stale}}, fresh: map[string][]byte{path: serves}}
		}

		up := upstream(fresh)
		o := hostOptions()
		o.Class, o.RemoteURL, o.Remote = formats.Remote, "https://apk.upstream.test/", up
		o.Document = map[string]any{"apk": keyMember(otherKey())}
		if r := must(get(formattest.NewHost(New(), o), path)); r.Code != http.StatusOK || !bytes.Equal(r.Body.Bytes(), fresh) || len(up.since) != 1 {
			t.Errorf("%s of a remote: %d %.200s, asked again %d times", name, r.Code, r.Body.String(), len(up.since))
		}
		up = upstream(stale)
		o.Data, o.Remote = newTwin(), up
		if r := must(get(formattest.NewHost(New(), o), path)); r.Code != http.StatusBadGateway || !strings.Contains(r.Body.String(), errs.CodeAPKUpstreamSignatureInvalid) || len(up.since) != 1 {
			t.Errorf("%s of an upstream that signs as before: %d %.200s, asked again %d times", name, r.Code, r.Body.String(), len(up.since))
		}

		for _, mayFill := range []bool{true, false} {
			up = upstream(fresh)
			h := virtualOver(t, up, changed, mayFill)
			for range 2 {
				r := must(get(h, path))
				if !mayFill {
					if r.Code != http.StatusBadGateway || len(up.since) != 0 {
						t.Errorf("%s of a virtual whose caller may not fill the member: %d %.200s, asked again %d times", name, r.Code, r.Body.String(), len(up.since))
					}
					continue
				}
				if r.Code != http.StatusOK {
					t.Fatalf("%s of a virtual: %d %.200s", name, r.Code, r.Body.String())
				}
				if _, names := mergedEntries(t, r.Body.Bytes(), name == IndexV3); len(names) != 1 || !strings.HasPrefix(names[0], "libbar-2.0-r0@") {
					t.Errorf("%s of a virtual lists %q, want what the upstream serves now", name, names)
				}
				if len(up.since) != 1 || !up.since[0].Equal(changed.Add(keysSpread)) {
					t.Errorf("%s of a virtual asked again past %v, want once past the change of the keys", name, up.since)
				}
			}
		}
	}
}

// virtualOver is a virtual repository over one remote member whose settings last changed at changed and that trusts otherKey.
func virtualOver(t *testing.T, up formats.RemoteFetcher, changed time.Time, mayFill bool) *formattest.Host {
	t.Helper()
	member := formats.RepoRef{ID: 12, Name: qname.Repo{Project: "it", Key: "apk-remote"}, Class: formats.Remote, Format: ID}
	config, err := json.Marshal(map[string]any{"apk": keyMember(otherKey())})
	if err != nil {
		t.Fatal(err)
	}
	o := hostOptions()
	o.Class, o.RepoKey, o.Remote, o.Resolver = formats.Virtual, "apk-all", up, storedPlan{member: member, mayFill: mayFill}
	o.Members = []repository.Repository{{
		ID: "12", Name: member.Name, Class: member.Class, Format: string(ID), Lifecycle: repository.Active, Version: 2, Config: config, UpdatedAt: changed,
	}}
	return formattest.NewHost(New(), o)
}

// TestR_APK_017_TheConnectionTestVerifiesTheProbesIndex: the stage Signature verifies the probe's index with the form's keys (R-APK-017,
// Q-ARCH-1335) and names the key that signed it; another key fails it naming the key the index names, and an answer that is no index
// fails it as unreadable.
func TestR_APK_017_TheConnectionTestVerifiesTheProbesIndex(t *testing.T) {
	ra := remoteAdapter{f: New()}
	doc := indexV2("x86_64", upstreamKey(), newRemotePkg("libfoo", "1.0-r0", "x86_64"))
	a := formats.ProbeAnswer{Address: "https://apk.upstream.test/" + ProbePath, Status: http.StatusOK, Body: doc}
	id, err := adb.KeyID(&upstreamKey().PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	v := ra.ProbeVerify(a, keyMember(otherKey(), upstreamKey()))
	facts := map[string]string{}
	for _, f := range v.Facts {
		facts[f.Name] = f.Value
	}
	if v.Code != "" || facts[factSignedBy] != "upstream.rsa.pub (RSA 2048)" || facts[factKeyID] != hex.EncodeToString(id[:]) || facts[factPackages] != "1" || len(facts) != 3 {
		t.Fatalf("the right key: %+v", v)
	}
	if v := ra.ProbeVerify(a, keyMember(otherKey())); v.Code != errs.CodeAPKUpstreamSignatureInvalid || !strings.Contains(v.Message, "upstream.rsa.pub") {
		t.Fatalf("another key: %+v", v)
	}
	if v := ra.ProbeVerify(formats.ProbeAnswer{Address: a.Address, Status: http.StatusOK, Body: []byte("<html>")}, keyMember(upstreamKey())); v.Code != probeIndexUnreadable {
		t.Fatalf("a page: %+v", v)
	}
	if ra.ProbeBodyBytes() < int64(len(doc)) {
		t.Fatal("the probe reads less than an index")
	}
}

// TestR_APK_019_AFirstPublishHasTheNamedDirectoriesRead: a name's first publish has to have read the upload's own directory and those the
// remote names (apk.directories, else its preset's, else Alpine's), whichever directory it goes to, and where the remote names none itself
// the default ones of the upload's architecture too: NameIndexes names the indexes of each with the first the remote stores, on which the
// answer rests, the name is open until then and served once any stored index lists it. An offline remote and a question without a path ask
// for none (R-APK-019, R-REPO-048, Q-APK-8190). Milliseconds, a few rows in memory.
func TestR_APK_019_AFirstPublishHasTheNamedDirectoriesRead(t *testing.T) {
	const (
		own             = "acme/tools/x86_64"
		upload          = own + "/mine-1.0-r0.apk"
		main, community = "latest-stable/main/x86_64", "latest-stable/community/x86_64"
		arm             = "v3.25/main/aarch64"
		mainArm         = "latest-stable/main/aarch64"
		communityArm    = "latest-stable/community/aarch64"
		alpine, other   = "https://cdn.alpinelinux.org/", "https://apk.example.org/"
	)
	ra := remoteAdapter{}
	store := func(t *testing.T, h *formattest.Host, dir, file string) {
		t.Helper()
		if err := twinOf(h).PutRemoteIndex(t.Context(), nil, 1, rows.RemoteIndex{Path: dir + "/" + file, Dir: dir},
			[]rows.RemoteEntry{{IndexPath: dir + "/" + file, Dir: dir, Name: "libfoo", Version: "1.0-r0"}}); err != nil {
			t.Fatal(err)
		}
	}
	// check asks for q's directories, each with the stored index its answer rests on or as unread, and for its name, which is known exactly
	// when none is unread, or as known says.
	check := func(t *testing.T, h *formattest.Host, q formats.NameQuery, known bool, dirs ...string) {
		t.Helper()
		q.Remote = formats.RepoRef{ID: 1}
		var want []formats.IndexSet
		var rests []formats.Path
		for _, d := range dirs {
			d, stored, _ := strings.Cut(d, "=")
			set := formats.IndexSet{Paths: []formats.Path{{Path: d + "/" + IndexV2}, {Path: d + "/" + IndexV3}, {Path: d + "/" + IndexOpenWrt}}}
			if stored != "" {
				set.Stored = d + "/" + stored
				rests = append(rests, formats.Path{Path: set.Stored})
			}
			want = append(want, set)
		}
		got, err := ra.NameIndexes(t.Context(), h, q)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("the index sets: %v %v, want %v", got, err, want)
		}
		if q.Name == "" {
			q.Name = "mine"
		}
		if a, err := ra.ServesName(t.Context(), h, q); err != nil || a.Served || a.Known != known || !slices.Equal(a.Rests, rests) {
			t.Errorf("%+v, %v; want not served, known %v, resting on %v", a, err, known, rests)
		}
	}
	two := json.RawMessage(`{"directories":["v3.25/main/aarch64","edge/testing/x86_64"]}`)
	const repository = "https://apk.example.org/v3.25/main/"
	one := json.RawMessage(`{"directories":["x86_64"]}`)
	none := json.RawMessage(`{"directories":["../x","a//b","-/keys"]}`)
	edge := json.RawMessage(`{"directories":["edge/testing/x86_64"]}`)
	kept := json.RawMessage(`{"mirror":{"directories":["edge/testing/x86_64"]}}`)
	openwrt := []string{
		own, "releases/25.12.6/packages/x86_64/base", "releases/25.12.6/packages/x86_64/luci", "releases/25.12.6/packages/x86_64/packages",
		"releases/25.12.6/packages/x86_64/routing", "releases/25.12.6/packages/x86_64/telephony", "releases/25.12.6/packages/x86_64/video",
		"releases/25.12.6/targets/x86/64/packages",
	}
	for what, c := range map[string]struct {
		q     formats.NameQuery
		known bool
		dirs  []string
	}{
		"the preset's directories":           {formats.NameQuery{Upstream: alpine, Path: upload}, false, []string{own, main, community}},
		"the remote's own list":              {formats.NameQuery{Upstream: alpine, RemoteSettings: two, Path: upload}, false, []string{own, "v3.25/main/aarch64", "edge/testing/x86_64"}},
		"a mirror's list alone":              {formats.NameQuery{Upstream: alpine, RemoteSettings: kept, Path: upload}, false, []string{own, main, community}},
		"OpenWrt's feeds":                    {formats.NameQuery{Upstream: "https://downloads.openwrt.org/", Path: upload}, false, openwrt},
		"an address of no preset":            {formats.NameQuery{Upstream: other, Path: upload}, false, []string{own, main, community}},
		"a question that names no address":   {formats.NameQuery{Path: upload}, false, []string{own, main, community}},
		"an upload for another architecture": {formats.NameQuery{Upstream: alpine, Path: arm + "/mine-1.0-r0.apk"}, false, []string{arm, main, community, mainArm, communityArm}},
		"one for it beside an own list":      {formats.NameQuery{Upstream: alpine, RemoteSettings: edge, Path: arm + "/mine-1.0-r0.apk"}, false, []string{arm, "edge/testing/x86_64"}},
		"one into a default directory of it": {formats.NameQuery{Upstream: other, Path: mainArm + "/mine-1.0-r0.apk"}, false, []string{mainArm, main, community, communityArm}},
		"one for it beside OpenWrt's feeds": {
			formats.NameQuery{Upstream: "https://downloads.openwrt.org/", Path: arm + "/mine-1.0-r0.apk"}, false, append([]string{arm}, openwrt[1:]...),
		},
		"an upload into a named directory":   {formats.NameQuery{Upstream: alpine, Path: community + "/mine-1.0-r0.apk"}, false, []string{community, main}},
		"a remote that is offline":           {formats.NameQuery{Upstream: alpine, Path: upload, Offline: true}, true, nil},
		"a configuration change, of no path": {formats.NameQuery{Upstream: alpine}, true, nil},
		"a path that is no package file's":   {formats.NameQuery{Upstream: alpine, Path: "-/keys/a.rsa.pub"}, false, nil},
		"a directory of one segment":         {formats.NameQuery{Upstream: repository, RemoteSettings: one, Path: "acme/x86_64/mine-1.0-r0.apk"}, false, []string{"acme/x86_64", "x86_64"}},
		"an upload into it":                  {formats.NameQuery{Upstream: repository, RemoteSettings: one, Path: "x86_64/mine-1.0-r0.apk"}, false, []string{"x86_64"}},
		"a list no entry of which is a directory": {
			formats.NameQuery{Upstream: other, RemoteSettings: none, Path: upload}, false, []string{own, main, community},
		},
		"an own directory of seven names, as written": {
			formats.NameQuery{Upstream: alpine, Path: "A/b/C/d/E/f/x86_64/mine-1.0-r0.apk"}, false, []string{"A/b/C/d/E/f/x86_64", main, community},
		},
	} {
		t.Run(what, func(t *testing.T) { check(t, newHost(t), c.q, c.known, c.dirs...) })
	}
	t.Run("a stored index settles its directory", func(t *testing.T) {
		h, q := newHost(t), formats.NameQuery{Upstream: alpine, Path: upload}
		store(t, h, main, IndexV3)
		check(t, h, q, false, own, main+"="+IndexV3, community)
		listed := q
		listed.Remote, listed.Name = formats.RepoRef{ID: 1}, "libfoo"
		if served, known, err := formattest.NameFacts(ra.ServesName(t.Context(), h, listed)); err != nil || !served || !known {
			t.Errorf("a name another directory lists: served %v, known %v, %v; want served", served, known, err)
		}
		store(t, h, community, IndexV2)
		store(t, h, own, IndexOpenWrt)
		check(t, h, q, true, own+"="+IndexOpenWrt, main+"="+IndexV3, community+"="+IndexV2)
		store(t, h, main, IndexV2)
		check(t, h, q, true, own+"="+IndexOpenWrt, main+"="+IndexV2, community+"="+IndexV2)
	})
}

// TestR_APK_019_TheShadowingCheckReadsWhatARemoteMemberHolds: a first publish's shadowing check (R-REPO-048) finds a name a remote
// member's stored index lists or whose package it stored, and no other; the answer is always known.
func TestR_APK_019_TheShadowingCheckReadsWhatARemoteMemberHolds(t *testing.T) {
	h := newHost(t)
	tw := twinOf(h)
	if err := tw.PutRemoteIndex(context.Background(), nil, 1, rows.RemoteIndex{Path: testDir + "/" + IndexV2},
		[]rows.RemoteEntry{{IndexPath: testDir + "/" + IndexV2, Dir: testDir, Name: "libfoo", Version: "1.0-r0"}}); err != nil {
		t.Fatal(err)
	}
	if err := tw.PutPackage(context.Background(), nil, rows.Package{RepoID: 1, ItemID: 7, Name: "tool", Version: "2.0-r0", State: rows.StateLive}); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]bool{"libfoo": true, "tool": true, "mine": false} {
		served, known, err := formattest.NameFacts(remoteAdapter{}.ServesName(context.Background(), h, formats.NameQuery{Remote: formats.RepoRef{ID: 1}, Name: name}))
		if err != nil || !known || served != want {
			t.Errorf("%s: served %v, known %v, %v; want served %v and known", name, served, known, err, want)
		}
	}
}

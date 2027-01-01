package rpm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/formattest/crafted"
	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
	"github.com/guided-traffic/quader/internal/formats/rpm/rows"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmfile"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmtest"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// conformance is the fixture of the kit over the local class (R-RPM-001, R-RPM-014): an upload goes through the PUT route into the
// in-memory twin of the data port and is read back through the GET route; a delete, the trash and its restore move the rows
// (R-RPM-013); an attached document is written and read back (R-RPM-011). A root's metadata are the index build's, which the kit's
// host does not run. The remote class (R-RPM-015 to R-RPM-017) passes a fake upstream's root through, held to its parsed rows; a virtual
// repository's member paths and merged metadata need members the kit's host does not have (integration rpmvirtual).
func conformance() formattest.Fixture {
	const lib = "libfoo"
	seed := func(steps ...func(h *formattest.Host) error) func(h *formattest.Host) error {
		return func(h *formattest.Host) error {
			for _, s := range steps {
				if err := s(h); err != nil {
					return err
				}
			}
			return nil
		}
	}
	do := func(fn func(h *formattest.Host) error) func(context.Context, *formattest.Host) error {
		return func(_ context.Context, h *formattest.Host) error { return fn(h) }
	}
	// remove removes files as the item store does, for a reason: "delete", "trash" (R-RPM-013).
	remove := func(reason string, paths ...string) func(context.Context, *formattest.Host) error {
		return func(ctx context.Context, h *formattest.Host) error {
			rq, err := h.NewRequest(ctx, http.MethodGet, paths[0], nil)
			if err != nil {
				return err
			}
			return h.Remove(ctx, rq, reason, paths...)
		}
	}
	file := func(v, arch string) string { return "el10/" + lib + "-" + v + "-1.el10." + arch + ".rpm" }
	up := func(v, arch string) func(h *formattest.Host) error {
		return uploaded(file(v, arch), pkg(lib, v, "1.el10", arch))
	}
	held := seed(up("1.0", "x86_64"), up("1.1", "x86_64"))
	comps := []byte(`<?xml version="1.0" encoding="UTF-8"?>` + "\n<comps><group><id>core</id></group></comps>\n")
	withComps := seed(held, func(h *formattest.Host) error {
		r, err := put(h, "comps.xml", comps)
		if err == nil && r.Code != http.StatusCreated {
			err = fmt.Errorf("upload comps.xml: %d %s", r.Code, r.Body.String())
		}
		return err
	})
	versions := []string{"0.9-1", "1.0~rc1-1", "1.0-1", "1.0-2", "1.0^git1-1", "1:0.1-1"}
	// The remote (R-RPM-015, R-RPM-016): a root of the fake upstream with two versions of the library, its devel package and a tool.
	kept, refused := newRemotePkg(lib, "1.0", "1.el10", "x86_64"), newRemotePkg(lib, "2.0", "1.el10", "x86_64")
	devel, tool := newRemotePkg(lib+"-devel", "1.0", "1.el10", "x86_64"), newRemotePkg("tool", "2.1", "1.el10", "noarch")
	upstreamTree := tree(upstreamKey(), kept, refused, devel, tool)
	repoMDAt, treeInfo := remoteRoot+"/repodata/"+RepoMD, remoteRoot+"/.treeinfo"
	upstreamTree[treeInfo] = []byte("[general]\nfamily = Rocky Linux\n")
	upstreamMem := func() *formattest.MemRemote {
		docs, arts := map[string][]byte{}, map[string][]byte{}
		for p, b := range upstreamTree {
			if rp, ok := parsePath(p); ok && (rp.kind == kindPackage || isMetadataFile(rp) && hashedName(rp.file)) {
				arts[p] = b
			} else {
				docs[p] = b
			}
		}
		return &formattest.MemRemote{Docs: docs, Artifacts: arts}
	}
	stocked := func(h *formattest.Host) error {
		listed(h, kept, refused, devel, tool)
		bound(h)
		return nil
	}
	// other stores a package of another name: uploaded into a local repository, cached by a remote's fill (commitFill).
	other := func(h *formattest.Host) error {
		const p = "el10/tool-2.0-1.el10.noarch.rpm"
		if h.Ref().Class == formats.Remote {
			_, err := h.Fill(context.Background(), formats.Path{Path: p}, MediaType, pkg("tool", "2.0", "1.el10", "noarch"), nil)
			return err
		}
		return uploaded(p, pkg("tool", "2.0", "1.el10", "noarch"))(h)
	}
	return formattest.Fixture{
		Host:        hostOptions,
		OptionNames: optionNames(),
		Rejects: []string{
			"el10//x.rpm", "el10/../x.rpm", ".hidden/x.rpm", "-x/x.rpm", "el10/x.rpm/", "el10/repodata/sub/x.xml",
			strings.Repeat("a", 256) + "/x.rpm", strings.Repeat("a/", 17) + "x.rpm", "el 10/x.rpm", "members/" + formats.MemberTag(2) + "/.x.rpm",
		},
		Paths: []formattest.PathCase{
			{Path: file("1.0", "x86_64"), Want: formats.PathInfo{Kind: formats.Content, Package: lib, Version: "1.0-1.el10"}},
			{Path: "el10/src/" + lib + "-1.0-1.el10.src.rpm", Want: formats.PathInfo{Kind: formats.Content, Package: lib, Version: "1.0-1.el10"}},
			{Path: "f43/foo-bar-2^20240101git1-1.fc43.x86_64.rpm", Want: formats.PathInfo{Kind: formats.Content, Package: "foo-bar", Version: "2^20240101git1-1.fc43"}},
			{Path: "vendor/google-chrome-stable_current_x86_64.rpm", Want: formats.PathInfo{Kind: formats.Content}},
			{Path: "hello.rpm", Want: formats.PathInfo{Kind: formats.Content}},
			{Path: "repodata/" + RepoMD, Want: formats.PathInfo{Kind: formats.PathMetadata}},
			{Path: "el10/x86_64/repodata/" + RepoMDSig, Want: formats.PathInfo{Kind: formats.PathMetadata}},
			{Path: "el10/x86_64/repodata/" + RepoMDKey, Want: formats.PathInfo{Kind: formats.PathComputed}},
			{Path: "repodata/" + strings.Repeat("ab", 32) + "-primary.xml.zst", Want: formats.PathInfo{Kind: formats.Content}},
			{Path: "repodata/comps.xml", Want: formats.PathInfo{Kind: formats.PathMetadata}},
			{Path: SigningKeyFile, Want: formats.PathInfo{Kind: formats.PathComputed}},
			{Path: "el10/notes.txt", Want: formats.PathInfo{Kind: formats.PathMetadata}},
		},
		Names: []formattest.NameCase{
			{Spellings: []string{lib}},
			{Spellings: []string{"Foo"}},
			{Spellings: []string{"g++"}},
			{Spellings: []string{"python3.12-libs"}},
		},
		OtherPackage: &formattest.OtherPackage{Name: "tool", Seed: other},
		Inspect:      inspectRPM(file("1.0", "x86_64")),
		Content: []formattest.ContentCase{
			{Name: "a package file", Path: file("1.0", "x86_64"), Seed: held},
			{Name: "a package file, HEAD", Method: http.MethodHead, Path: file("1.0", "x86_64"), Seed: held},
			{Name: "a package file the repository does not hold", Path: file("9.0", "x86_64"), Seed: held, Status: http.StatusNotFound},
			{Name: "a root's repomd.xml", Path: "repodata/" + RepoMD, Seed: held, Status: http.StatusNotFound},
			{Name: "a root's metadata file", Path: "repodata/" + strings.Repeat("ab", 32) + "-primary.xml.zst", Seed: held, Status: http.StatusNotFound},
			{Name: "the key file of a root", Path: "repodata/" + RepoMDKey, Seed: held},
			{Name: "a root's group file", Path: "comps.xml", Seed: withComps},
			{Name: "a root's group file, HEAD", Method: http.MethodHead, Path: "comps.xml", Seed: withComps},
			{Name: "a root's advisories it does not hold", Path: "updateinfo.xml", Seed: withComps, Status: http.StatusNotFound},
			{Name: "the repository's key", Path: SigningKeyFile, Seed: held},
			{Name: "the repository's key, HEAD", Method: http.MethodHead, Path: SigningKeyFile, Seed: held},
			{Name: "a member path outside a virtual repository", Path: "el10/members/" + formats.MemberTag(2) + "/" + lib + "-1.0-1.el10.x86_64.rpm", Seed: held, Status: http.StatusNotFound},
			{Name: "a tree's .treeinfo through a remote", Path: treeInfo, Remote: &formattest.ContentRemote{URL: remoteUpstream, Upstream: upstreamMem}},
		},
		NoContent: map[string]string{
			routeRepoMDGet:   "a root's metadata are the index build's (R-RPM-012, the job rpm-index of internal/formatdata/rpm), which the kit's host does not run; integration rpmlocal reads them",
			routeRepodataGet: "a root's metadata are the index build's (R-RPM-012, the job rpm-index of internal/formatdata/rpm), which the kit's host does not run; integration rpmlocal reads them",
			routeMemberGet:   "a package file of a member is served through a virtual repository, whose members the kit's host does not have; test/integration/rpmvirtual serves it",
		},
		NoRevision: map[string]string{
			routeDocumentPut: "an attached document is no package and no version (R-RPM-011): it changes its root's metadata, not a package's revision",
			routeDocumentDel: "an attached document is no package and no version (R-RPM-011): it changes its root's metadata, not a package's revision",
		},
		Changes: []formattest.ChangeCase{
			{Name: "a first version (OnCommit)", Package: lib, Do: do(up("1.0", "x86_64"))},
			{Name: "a second version (OnCommit)", Package: lib, Seed: up("1.0", "x86_64"), Do: do(up("1.1", "x86_64"))},
			{
				Name: "a version's file of another architecture (OnCommit)", Package: lib, Seed: up("1.0", "x86_64"),
				Do: do(up("1.0", "aarch64")),
			},
			{Name: "the deletion of a version (OnItemsRemoved)", Package: lib, Seed: held, Do: remove("delete", file("1.0", "x86_64"))},
			{Name: "a version to the trash (OnItemsRemoved)", Package: lib, Seed: held, Do: remove("trash", file("1.1", "x86_64"))},
			{
				Name: "the deletion of a package file through its route (OnItemsRemoved)", Package: lib, Seed: held,
				Do: do(func(h *formattest.Host) error {
					r, err := h.Serve(context.Background(), http.MethodDelete, file("1.0", "x86_64"), nil, false)
					if err == nil && r.Code != http.StatusNoContent {
						err = fmt.Errorf("delete: status %d: %s", r.Code, r.Body.String())
					}
					return err
				}),
			},
			{
				Name: "the restore of a version from the trash (OnItemsRestored)", Package: lib,
				Seed: seed(held, func(h *formattest.Host) error { return remove("trash", file("1.0", "x86_64"))(context.Background(), h) }),
				Do:   func(ctx context.Context, h *formattest.Host) error { return h.Restore(ctx, nil, file("1.0", "x86_64")) },
			},
		},
		// Check 39 (storage.md Q-STOR-8750): a package no row names, whose header the reader refused. The version it was stored as, its file
		// name's, is its header's; the format keeps no row of a cached file.
		Held: "the package a read returns holds what was charged for it (Q-RPM-207)",
		Reread: &formattest.RereadFixture{
			Path: file("1.0", "x86_64"), Taken: pkg(lib, "1.0", "1.el10", "x86_64"), Unread: []byte("no package"),
			Rows: func(h *formattest.Host) any { return len(twinOf(h).rows) },
		},
		NameAnswers: &formattest.NamesFixture{ // check 42
			Seed: func(h *formattest.Host) error {
				tw := twinOf(h)
				tw.remote.roots = map[string]rows.RemoteRoot{rootKey(h.Ref().ID, remoteRoot): {Root: remoteRoot}}
				tw.parsed(h.Ref().ID, remoteRoot)
				return nil
			},
			Query:  formats.NameQuery{Name: "mine", ViaSettings: json.RawMessage(`{"paths":["` + remoteRoot + `"]}`)},
			Stored: []string{repoMDPath(remoteRoot)},
			Unread: &formattest.UnreadNames{
				Seed: func(h *formattest.Host) error { // parsed before, and its repomd.xml renewed since
					tw := twinOf(h)
					tw.remote.roots = map[string]rows.RemoteRoot{rootKey(h.Ref().ID, remoteRoot): {Root: remoteRoot}}
					tw.remote.later = []string{remoteRoot}
					return nil
				},
				Queued: func(h *formattest.Host) int { tw := twinOf(h); return len(tw.remote.parses) + len(tw.remote.renewals) },
			},
		},
		Scripts:    scriptsFixture(), // check 40
		Signatures: signatureCases(),
		GateCases: []formattest.GateCase{
			{Name: "a package is an artifact", Seed: held, Path: file("1.0", "x86_64"), Want: formats.GateArtifact, Attested: true},
			{Name: "a signed package is an artifact", Seed: uploaded(signedPath, signedFixture()), Path: signedPath, Want: formats.GateArtifact, Attested: true},
			{
				Name: "a root's metadata are nothing of their own", Path: "el10/repodata/" + RepoMD, Want: formats.GateNone,
				Seed: func(h *formattest.Host) error {
					h.PutItem("el10/repodata/"+RepoMD, "application/xml", []byte("<repomd/>"))
					return nil
				},
			},
		},
		View: &formattest.ViewFixture{
			Versions: versions, Package: lib,
			// Every string has a place in rpm's order; an upload and the reader of a primary hold the parts to their lengths.
			LongestVersion: "4294967295:" + strings.Repeat("a1", repodata.MaxVersionBytes/2) + "-" + strings.Repeat("a1", repodata.MaxVersionBytes/2),
			NoPrereleases:  "dnf installs the highest version a root lists, a ~rc1 one included (formats/rpm.md R-RPM-004)",
			Lines: map[string]formattest.Line{
				"0.9-1": {Major: "0", Minor: "9", Patch: "0"}, "1.0~rc1-1": {Major: "1", Minor: "0", Patch: "0"},
				"1.0-1": {Major: "1", Minor: "0", Patch: "0"}, "1.0-2": {Major: "1", Minor: "0", Patch: "0"},
				"1.0^git1-1": {Major: "1", Minor: "0", Patch: "0"}, "1:0.1-1": {Major: "0", Minor: "1", Patch: "0", Line: "1"},
			},
			NoDependencies: "a requirement names a capability (a file, a library, a provide), not a package of the format (formats/rpm.md R-RPM-026)",
			Runs:           runCases(),
			Seed: func(h *formattest.Host) error {
				for i, v := range versions {
					e := evrParts(v)
					body := rpmtest.Build(rpmtest.Spec{Name: lib, Version: e[1], Release: e[2], Arch: "noarch", Epoch: uint32(len(e[0])), HasEpoch: e[0] != ""})
					if err := uploaded(fmt.Sprintf("v%d/%s", i, fileName(lib, e[1], e[2], "noarch")), body)(h); err != nil {
						return err
					}
				}
				return nil
			},
		},
		// The exposure rules (checks 29 and 35, R-RPM-029): ranges of rpm's comparisons over the View fixture's versions; the local root's
		// repomd.xml and the primary it names, published by the twin's build over the View fixture's packages, and a virtual
		// repository's, whose index build the kit's host does not run, published with two member paths.
		Exposure: &formattest.ExposureFixture{
			Ranges: []formattest.ExposureRange{
				{Range: "<1.0", In: []string{"0.9-1", "1.0~rc1-1"}, Out: []string{"1.0-1", "1.0^git1-1", "1:0.1-1"}},
				{Range: ">=1.0-2", In: []string{"1.0-2", "1.0^git1-1", "1:0.1-1"}, Out: []string{"1.0-1", "0.9-1"}},
				{Range: "=1.0", In: []string{"1.0-1", "1.0-2"}, Out: []string{"1.0~rc1-1", "1.0^git1-1"}},
				{Range: ">=1:0 <2:0", In: []string{"1:0.1-1"}, Out: []string{"1.0-2", "2:0.1-1"}},
			},
			Refused: []string{
				"", "1.0", "<", "< 1.0", ">=1.0  <2", ">=1.0 ", "~1.0", ">=a:1.0", ">=:1.0", ">=1.0-", ">=1.0-1-2", ">=-1", ">=1.0/2",
				">=1.0 " + strings.Repeat("<9.9 ", 60),
			},
			Documents: []string{"repodata/" + RepoMD},
			Hidden:    "1.0^git1-1",
			Seed:      publish(time.Unix(1_700_000_000, 0)),
			Reach:     reachPrimary,
			Virtual: &formattest.ExposedVirtual{
				// The two members the metadata's paths name by their tags.
				Edit: func(o *formattest.HostOptions) {
					for _, id := range []string{"2", "3"} {
						o.Members = append(o.Members, repository.Repository{
							ID: id, Name: qname.Repo{Project: "it", Key: "rpm-member-" + id}, Class: formats.Local, Format: string(ID),
							Lifecycle: repository.Active, Version: 1,
						})
					}
				},
				Package: lib, Versions: []string{"1.0-1", "2.0-1"}, Hidden: "2.0-1", Documents: []string{"el10/repodata/" + RepoMD},
				Seed: published("el10", time.Unix(1_700_000_000, 0),
					[]string{"members/" + formats.MemberTag(2) + "/" + lib + "-1.0-1.noarch.rpm", "members/" + formats.MemberTag(3) + "/" + lib + "-2.0-1.noarch.rpm"},
					rpmtest.Spec{Name: lib, Version: "1.0", Release: "1"}, rpmtest.Spec{Name: lib, Version: "2.0", Release: "1"}),
			},
		},
		Remote: &formattest.RemoteFixture{
			Upstream: remoteUpstream, Settings: keyMember(upstreamKey()),
			Identity: "an RPM upstream's metadata hold no address and are signed: they are passed through byte for byte (R-RPM-015, Q-RPM-18)",
			Docs: []formattest.RemoteDoc{
				{Name: "a root's repomd.xml", Path: repoMDAt, Body: upstreamTree[repoMDAt]},
				{Name: "its signature", Path: repoMDAt + ".asc", Body: upstreamTree[repoMDAt+".asc"]},
				{Name: "a tree's .treeinfo", Path: treeInfo, Body: upstreamTree[treeInfo]},
			},
		},
		// The delivery rules of a remote (check 23, R-CUR-004): a package file is decided by the version its root's rows list; the
		// upstream's signed repomd.xml is passed through unchanged, as a Debian remote passes its InRelease (Q-CUR-9).
		Delivery: &formattest.DeliveryFixture{
			Remote:   upstreamMem,
			Upstream: remoteUpstream, Package: lib, Refused: refused.evr, Kept: kept.evr,
			Passthrough: []string{repoMDAt, repoMDAt + ".asc"},
			Artifact:    refused.path(), KeptArtifact: kept.path(),
			NoHeld: "a remote serves its upstream's signed metadata unchanged, which Quader cannot change without breaking the upstream's " +
				"signature: a package the upstream dropped stays downloadable by its path, and a virtual repository over the remote, whose " +
				"metadata Quader signs, keeps listing it (R-RPM-019, package RPM-8)",
			Seed: stocked,
		},
		UnsentProbes: map[string]string{
			"HEAD rpm.member.get": "member paths are the layout of another Quader's virtual repository, not of the Delivery fixture's upstream; " +
				"TestR_RPM_015_AMemberPathOfTheUpstreamIsAPathOfTheRemote holds the HEAD of one",
		},
		Catalogue: &formattest.CatalogueFixture{Cases: []formattest.CatalogueCase{{
			Name: "a remote with a parsed root", Base: remoteUpstream + "/", Limit: 1,
			Search: lib, Level: strings.Split(remoteRoot, "/"), Package: lib, Absent: "absent-package", Malformed: "-dash",
			Seed: stocked,
		}}},
		Skip: map[formattest.Check]string{
			formattest.CheckMerge: "the core merges no path: the job rpm-index merges the members' metadata into one signed document for every " +
				"caller, which the format cuts at the request to what a remote member caches for a caller who may not fill it " +
				"(R-RPM-019, R-RPM-021, Q-RPM-96, Q-RPM-98)",
			formattest.CheckWiki: "no wiki content: a package's description is shown as the version's facts (R-RPM-026)",
		},
	}
}

// evrParts splits a test version "[<epoch>:]<version>-<release>" whose epoch, when written, is a run of the digit 1 as long as the
// epoch's value.
func evrParts(v string) [3]string {
	var out [3]string
	if i := strings.IndexByte(v, ':'); i >= 0 {
		out[0], v = v[:i], v[i+1:]
	}
	i := strings.LastIndexByte(v, '-')
	out[1], out[2] = v[:i], v[i+1:]
	return out
}

// inspectRPM are the crafted uploads of check 6 (R-RPM-003): no RPM at all, the bounds of the signature header and the header, and a
// package whose name rpm would refuse.
func inspectRPM(path string) []formattest.InspectCase {
	good := rpmtest.Build(rpmtest.Spec{})
	p, err := rpmfile.Read(context.Background(), bytes.NewReader(good))
	if err != nil {
		panic(err)
	}
	h := int(p.HeaderStart)
	set := func(at int, v uint32) []byte {
		b := bytes.Clone(good)
		b[at], b[at+1], b[at+2], b[at+3] = byte(v>>24), byte(v>>16), byte(v>>8), byte(v)
		return b
	}
	cases := []struct {
		name string
		data []byte
	}{
		{"not an RPM package", []byte("this is not an RPM package")},
		{"a truncated lead", good[:40]},
		{"a signature header of 1 MiB", set(rpmfile.LeadBytes+12, 1<<20)},
		{"one more index entry than 1M", set(h+8, rpmfile.MaxIndexEntries+1)},
		{"a header of 33 MiB", set(h+12, 33<<20)},
		{"a truncated header", good[:h+20]},
		{"a name rpm refuses", rpmtest.Build(rpmtest.Spec{Name: "-dash"})},
	}
	out := make([]formattest.InspectCase, 0, len(cases))
	for _, c := range cases {
		data := c.data
		out = append(out, formattest.InspectCase{Name: c.name, Path: path, MediaType: MediaType, Input: crafted.Input{
			Name: c.name, Size: int64(len(data)), Open: func() io.ReadCloser { return io.NopCloser(bytes.NewReader(data)) },
			ReaderAt: bytes.NewReader(data),
		}})
	}
	return out
}

// TestR_RPM_001_Conformance runs the conformance kit over the format (R-RPM-001, R-ARCH-010): the routes and their examples, the error
// shape, the crafted packages of check 6, the package rows of an upload, the trash and the restore, the view. About a second; packages
// of a few hundred bytes.
func TestR_RPM_001_Conformance(t *testing.T) {
	formattest.Run(t, New(), conformance())
}

// FuzzR_ARCH_028_Match: Match never resolves a path that is not clean and never panics.
func FuzzR_ARCH_028_Match(f *testing.F) { formattest.FuzzMatch(f, New()) }

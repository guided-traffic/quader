package deb

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/test/debstub/debgen"
)

// upload stores a generated package of hello in the suite through the upload route of the Host, the way a client does.
func upload(version, suite string) func(h *formattest.Host) error {
	return func(h *formattest.Host) error {
		d, err := debgen.Build(debgen.Hello("hello", version, "amd64"))
		if err != nil {
			return err
		}
		return uploadDeb(h, "hello", version, suite, "amd64", d.Bytes)
	}
}

// uploadBoth stores the version of hello in the suite for amd64 and for arm64: two files of one version, each of which holds it alone.
func uploadBoth(version, suite string) func(h *formattest.Host) error {
	return func(h *formattest.Host) error {
		for _, arch := range []string{"amd64", "arm64"} {
			d, err := debgen.Build(debgen.Hello("hello", version, arch))
			if err != nil {
				return err
			}
			if err := uploadDeb(h, "hello", version, suite, arch, d.Bytes); err != nil {
				return err
			}
		}
		return nil
	}
}

// uploadOther stores libxml2-utils 2.9.14-1 in the suite stable, the package check 21 seeds beside every case's own (R-BAS-086); the
// package is generated once.
func uploadOther(t testing.TB) func(h *formattest.Host) error {
	d, err := debgen.Build(debgen.Hello("libxml2-utils", "2.9.14-1", "amd64"))
	if err != nil {
		t.Fatal(err)
	}
	return func(h *formattest.Host) error {
		return uploadDeb(h, "libxml2-utils", "2.9.14-1", "stable", "amd64", d.Bytes)
	}
}

// uploadDeb stores a package file of the architecture in the suite through the upload route of the Host.
func uploadDeb(h *formattest.Host, name, version, suite, arch string, deb []byte) error {
	q := url.Values{"distribution": {suite}, "component": {"main"}}
	r, err := h.Serve(context.Background(), http.MethodPut, "upload/"+name+"_"+version+"_"+arch+".deb", bytes.NewReader(deb), false,
		func(r *http.Request) { r.URL.RawQuery = q.Encode() })
	if err == nil && r.Code != http.StatusCreated && r.Code != http.StatusOK {
		err = fmt.Errorf("upload %s %s: status %d: %s", name, version, r.Code, r.Body.String())
	}
	return err
}

// armoredKey is the block the fixture's port serves as the repository's public key (R-DEB-018).
const armoredKey = "-----BEGIN PGP PUBLIC KEY BLOCK-----\n\nAAAA\n-----END PGP PUBLIC KEY BLOCK-----\n"

// PublicCertificates is the one operation of the port a built handler reads here: signing-key.asc (handlers_keys.go).
func (twinPort) PublicCertificates(context.Context, int64) ([]byte, [32]byte, error) {
	return []byte(armoredKey), sha256.Sum256([]byte(armoredKey)), nil
}

// noShadow lets a first upload of a name proceed: the shadowing check has nothing to ask in a repository without remote members.
type noShadow struct{ formattest.Resolver }

func (noShadow) ShadowCheck(context.Context, *formats.Request, string) (formats.ShadowOutcome, error) {
	return formats.ShadowOutcome{Proceed: true}, nil
}

func seed(steps ...func(h *formattest.Host) error) func(h *formattest.Host) error {
	return func(h *formattest.Host) error {
		for _, s := range steps {
			if err := s(h); err != nil {
				return err
			}
		}
		return nil
	}
}

func poolPath(version string) string { return "pool/h/hello/hello_" + version + "_amd64.deb" }

// conformanceChanges are the writes of check 9: an upload, the same bytes in a second suite, the deletion through the route, and the
// removal and the restore through the items.
func conformanceChanges() []formattest.ChangeCase {
	const name = "hello"
	do := func(fn func(h *formattest.Host) error) func(context.Context, *formattest.Host) error {
		return func(_ context.Context, h *formattest.Host) error { return fn(h) }
	}
	remove := func(reason, version string) func(context.Context, *formattest.Host) error {
		return func(ctx context.Context, h *formattest.Host) error {
			rq, err := h.NewRequest(ctx, http.MethodDelete, poolPath(version), nil)
			if err != nil {
				return err
			}
			return h.Remove(ctx, rq, reason, poolPath(version))
		}
	}
	return []formattest.ChangeCase{
		{Name: "a first upload (OnCommit)", Package: name, Do: do(upload("1.0-1", "stable"))},
		{Name: "a later version (OnCommit)", Package: name, Seed: upload("1.0-1", "stable"), Do: do(upload("1.1-1", "stable"))},
		{Name: "the same bytes in a second suite (OnCommit)", Package: name, Seed: upload("1.0-1", "stable"), Do: do(upload("1.0-1", "testing"))},
		{
			Name: "the removal of a package file through the items (OnItemsRemoved)", Package: name,
			Seed: seed(upload("1.0-1", "stable"), upload("1.1-1", "stable")), Do: remove("delete", "1.0-1"),
		},
		{
			Name: "the deletion of a package file through its route (OnItemsRemoved)", Package: name,
			Seed: seed(upload("1.0-1", "stable"), upload("1.1-1", "stable")),
			Do: do(func(h *formattest.Host) error {
				r, err := h.Serve(context.Background(), http.MethodDelete, poolPath("1.0-1"), nil, false)
				if err == nil && r.Code != http.StatusNoContent {
					err = fmt.Errorf("delete: status %d: %s", r.Code, r.Body.String())
				}
				return err
			}),
		},
		{
			Name: "the restore of a package file from the trash (OnItemsRestored)", Package: name,
			Seed: seed(upload("1.0-1", "stable"), upload("1.1-1", "stable"), func(h *formattest.Host) error {
				return h.Remove(context.Background(), nil, "trash", poolPath("1.0-1"))
			}),
			Do: func(ctx context.Context, h *formattest.Host) error { return h.Restore(ctx, nil, poolPath("1.0-1")) },
		},
	}
}

// conformance is the fixture of the kit over the format with the local class built (T-17's plan, WP3): the index and key routes
// answer 501 until the work packages of the index builder and of the keys build them, so those routes are listed as not built, each with
// its reason, and the work package that builds the operation removes the entry (the kit refuses a skip the format contradicts).
func conformance(t testing.TB) formattest.Fixture {
	byHash := fmt.Sprintf("dists/stable/main/binary-amd64/by-hash/SHA256/%x", sha256.Sum256(packagesDoc("1.0-1")))
	const generated = "the files are generated items that only the publication port writes, which the kit's host does not have; test/integration/deblocal serves them"
	const remoteOnly = "the route serves the remote class, which the kit's local host does not address: the answers are covered against a remote engine and the counting stub in test/integration/debremote"
	versions := []string{"1.0-1", "1.0-2", "1.1-1"}
	// The pool of the Delivery fixture's upstream: real package files, which the fill of check 28 reads (R-DEB-036).
	pool := map[string][]byte{}
	for _, v := range []string{"1.0", "2.0"} {
		d, err := debgen.Build(debgen.Hello("hello", v, "amd64"))
		if err != nil {
			t.Fatal(err)
		}
		pool["pool/main/h/hello/hello_"+v+"_amd64.deb"] = d.Bytes
	}
	return formattest.Fixture{
		Reread:  rereadFixture(),  // check 39
		Scripts: scriptsFixture(), // check 40
		NameAnswers: &formattest.NamesFixture{ // check 42
			Edit: func(o *formattest.HostOptions) {
				o.Data = &namesPort{answer: rows.NameAnswer{Known: true, Releases: []string{"dists/stable/InRelease"}}}
			},
			Seed:   func(*formattest.Host) error { return nil },
			Query:  formats.NameQuery{Name: "mine"},
			Stored: []string{"dists/stable/InRelease"},
			Unread: &formattest.UnreadNames{
				Edit:   func(o *formattest.HostOptions) { o.Data = &namesPort{} },
				Queued: func(h *formattest.Host) int { p := h.FormatData(ID).(*namesPort); return p.ensured + len(p.renewed) },
			},
		},
		Signatures: signatureCases(t),
		GateCases:  gateCases(),
		Rejects:    []string{"pool/%2e%2e/x", "../pool/h/hello/hello_2.10-3_amd64.deb", "dists/stable/InRelease%00"},
		Paths: []formattest.PathCase{
			{Path: "dists/stable/main/binary-amd64/Packages.gz", Want: formats.PathInfo{Kind: formats.PathMetadata}},
			{Path: "dists/stable/InRelease", Want: formats.PathInfo{Kind: formats.PathMetadata}},
		},
		Host: func() formattest.HostOptions {
			return formattest.HostOptions{Data: twinPort{twinStore: newTwin()}, Resolver: noShadow{}}
		},
		Names:   []formattest.NameCase{{Spellings: []string{"hello"}}, {Spellings: []string{"libxml2-utils"}}},
		Inspect: inspectDeb("pool/h/hello/hello_1.0-1_amd64.deb"),

		// The package beside every content case's own, for check 21 (R-BAS-086): no case reads it.
		OtherPackage: &formattest.OtherPackage{Name: "libxml2-utils", Seed: uploadOther(t)},

		Content: []formattest.ContentCase{
			{Name: "release document", Path: "dists/stable/InRelease", Status: http.StatusNotFound},
			{Name: "index", Path: "dists/stable/main/binary-amd64/Packages.gz", Status: http.StatusNotFound},
			{Name: "by-hash file", Path: "dists/stable/main/binary-amd64/by-hash/SHA256/" + strings.Repeat("0", 64), Status: http.StatusNotFound},
			{Name: "package file", Path: poolPath("1.0-1"), Seed: upload("1.0-1", "stable")},
			{Name: "package file of a version of two architectures", Path: poolPath("1.0-2"), Seed: uploadBoth("1.0-2", "stable")},
			{Name: "package file that is not stored", Path: poolPath("9.9-9"), Status: http.StatusNotFound},
			{Name: "signing key", Path: "signing-key.asc", Status: http.StatusOK},
			{Name: "release document of a flat directory", Path: "binary/InRelease", Status: http.StatusNotFound},
			{Name: "index of a flat directory", Path: "binary/Packages.gz", Status: http.StatusNotFound},
			{Name: "member path outside a virtual repository", Path: "members/0123456789abcdef/pool/h/hello/hello_1.0-1_amd64.deb", Status: http.StatusNotFound},
			{Name: "package file below dists/", Path: "dists/stable/pool/hello_1.0_all.deb", Status: http.StatusNotFound},
			{Name: "package file of a flat directory", Path: "binary/hello_1.0_all.deb", Status: http.StatusNotFound},
		},
		NoContent: map[string]string{
			routeMemberGet: "a package file of a member is served through a virtual repository, whose members the kit's host does not have; test/integration/debvirtual serves it",
			routeDists:     generated, routeByHash: generated,
			routeFlatRelease: remoteOnly, routeFlatIndex: remoteOnly, routeFlatFile: remoteOnly, routeDistsFile: remoteOnly,
		},
		// A virtual repository's own indexes are generated items of its own, which the build stores in it; a package file is served by the
		// member's path the merged index names (R-DEB-027).
		Planned: &formattest.PlannedFixture{
			Seed: func(h *formattest.Host) error {
				h.PutItem("dists/stable/InRelease", "text/plain", []byte(kitRelease))
				h.PutItem("dists/stable/main/binary-amd64/Packages", "text/plain", packagesDoc("1.0-1"))
				h.PutItem(byHash, "text/plain", packagesDoc("1.0-1"))
				return nil
			},
			Content: []formattest.ContentCase{
				{Name: "release document of the virtual repository", Path: "dists/stable/InRelease"},
				{Name: "index of the virtual repository", Path: "dists/stable/main/binary-amd64/Packages"},
				{Name: "index of the virtual repository by its digest", Path: byHash},
				{Name: "package file by the member's path", Path: "members/" + formats.MemberTag(1) + "/" + poolPath("1.0-1"), Seed: upload("1.0-1", "stable")},
			},
		},
		// Check 28 (R-REPO-065, Q-DEB-122): the HEAD of a pool file is the fixture's Artifact; the others are other layouts of an
		// upstream.
		UnsentProbes: map[string]string{
			"HEAD deb.flat.file": "a flat repository is another layout of an upstream than the Delivery fixture's pool; " +
				"TestR_REPO_065_WhatAProbeOfAnAPTArchiveIs holds the HEAD of its file",
			"HEAD deb.dists.file": "package files below dists/ are another layout of an upstream than the Delivery fixture's pool; " +
				"TestR_DEB_022_APackageFileBelowDistsIsDelivered holds the HEAD of one",
			"HEAD deb.members.get": "member paths are the layout of another Quader's virtual repository, not of the Delivery fixture's pool; " +
				"TestR_DEB_022_AMemberPathOfTheUpstreamIsAPathOfTheRemote holds the HEAD of one",
		},
		Remote: &formattest.RemoteFixture{
			Upstream: "https://deb.upstream.test", Identity: "an APT archive's documents hold no address of the upstream: they are passed through byte for byte (R-DEB-019)",
			Docs: []formattest.RemoteDoc{
				{Name: "release", Path: "dists/stable/InRelease", Body: []byte(kitRelease)},
				{Name: "index", Path: "dists/stable/main/binary-amd64/Packages.gz", Body: []byte("\x1f\x8b\x08\x00opaque")},
			},
		},
		// The delivery rules of a remote (check 23, R-DEB-036, Q-CUR-9): the refused version's package file answers the refusal. A Debian
		// remote passes its upstream's signed InRelease and indexes byte for byte, so it has no document that leaves a version out or
		// refuses a package: its InRelease is a Passthrough document that answers the upstream's bytes under the rules, and the filtered view
		// is a virtual repository's merge (delivery_test.go).
		Catalogue: catalogueFixture(),
		Delivery: &formattest.DeliveryFixture{
			Remote: func() *formattest.MemRemote {
				return &formattest.MemRemote{Docs: map[string][]byte{"dists/stable/InRelease": []byte(kitRelease)}, Artifacts: maps.Clone(pool)}
			},
			Package: "hello", Refused: "2.0", Kept: "1.0",
			Passthrough: []string{"dists/stable/InRelease"},
			NoQueries:   "the one query asks for an index by its path (exchangeIndex), which names no package",
			Artifact:    "pool/main/h/hello/hello_2.0_amd64.deb", KeptArtifact: "pool/main/h/hello/hello_1.0_amd64.deb",
			NoHeld: "a remote serves its upstream's signed release and indexes unchanged (Q-CUR-9), which Quader cannot change without breaking " +
				"the upstream's signature: a package the upstream dropped stays downloadable by its pool path, and a virtual repository over the " +
				"remote, whose index Quader signs, keeps listing it (R-DEB-025, test/integration/debvirtual)",
			// A pool file is decided by the version its parsed index lists, never by its file name (R-DEB-036); the plan of a version
			// reads the rows through the format's bound data port, and the gate announces the SHA-256 a row lists, the one of the file
			// the upstream serves (check 28, R-CUR-011, R-DEB-022).
			Seed: func(h *formattest.Host) error {
				tw := h.FormatData(ID).(twinPort).twinStore
				tw.host = h
				for _, v := range []string{"1.0", "2.0"} {
					p := "pool/main/h/hello/hello_" + v + "_amd64.deb"
					tw.listed(rows.Entry{
						Package: "hello", Version: v, Architecture: "amd64", Path: p, SHA256: sha256.Sum256(pool[p]), Size: int64(len(pool[p])),
					})
				}
				if f, ok := h.Format().(*Format); ok {
					f.Bind(h, nil, nil)
				}
				return nil
			},
		},
		Changes: conformanceChanges(),
		View: &formattest.ViewFixture{
			Versions: versions, Package: "hello",
			// The dpkg order has no pre-release and APT installs the highest version its pinning allows (api-and-ui.md Q-API-434).
			NoPrereleases: "Debian has no notion of a pre-release version",
			// The owner's answer "a" to O3 of W-82 (ADR-331).
			NoVersionLine: "the upstream part of a Debian version is free text (2024a, a date 20230311): its leading numbers are no reliable major and minor",
			// How APT reads a relation's constraint (R-API-086, Q-API-490): dpkg's order; v "" a name provided without a version.
			Ranges: []formattest.RangeCase{
				{Range: ">= 2.0", Version: "2.10-3", Want: formats.RangeHolds},
				{Range: "<< 2.0", Version: "2.0~rc1", Want: formats.RangeHolds},
				{Range: "= 2.10-3", Version: "1:2.10-3", Want: formats.RangeOutside},
				{Range: "", Version: "2.10-3", Want: formats.RangeHolds},
				{Range: ">= 1.0", Version: "", Want: formats.RangeOutside},
				{Range: "2.0", Version: "2.0", Want: formats.RangeUnknown},
			},
			Runs: runCases(),
			Seed: func(h *formattest.Host) error {
				for _, v := range versions {
					if err := upload(v, "stable")(h); err != nil {
						return err
					}
				}
				return nil
			},
		},
		OptionNames: optionNames(),
		// The merge of a virtual repository's indexes is the job's; the adapter applies its rule to documents (Q-DEB-38): the first member in
		// the order of the tiers keeps a package, version and architecture, and its Filename becomes the member path (R-DEB-025).
		Merge: &formattest.MergeFixture{
			NoHold: "the served index is the job's, which publishes nothing it cannot merge whole and keeps what a member holds " +
				"(Q-REPO-271, R-DEB-025); no request serves this merge",
			Cases: []formattest.MergeCase{{
				Name: "two members that list a version in common", Path: "dists/stable/main/binary-amd64/Packages",
				Parts: []formats.MemberDocument{
					{Member: formats.RepoRef{ID: 2, Name: qname.Repo{Project: "it", Key: "deb-local"}}, Tier: formats.TierLocal, Position: 0, Doc: packagesDoc("1.0", "2.0")},
					{Member: formats.RepoRef{ID: 3, Name: qname.Repo{Project: "it", Key: "debian"}}, Tier: formats.TierRemote, Position: 1, Doc: packagesDoc("2.0", "3.0")},
				},
				Sources: []string{formats.MemberTag(2), formats.MemberTag(3)},
			}},
			Versions: func(doc []byte) []string {
				var out []string
				for _, p := range strings.Split(string(doc), "\n\n") {
					if v := fieldOf(p, "Version"); v != "" {
						out = append(out, v)
					}
				}
				return out
			},
			VersionSource: func(merged []byte, version string) string {
				for _, p := range strings.Split(string(merged), "\n\n") {
					if fieldOf(p, "Version") == version {
						parts := strings.Split(fieldOf(p, "Filename"), "/")
						if len(parts) > 2 {
							return parts[1]
						}
					}
				}
				return ""
			},
		},
	}
}

// TestR_ARCH_010_Conformance runs the conformance kit over the format.
func TestR_ARCH_010_Conformance(t *testing.T) {
	formattest.Run(t, New(), conformance(t))
}

// FuzzR_ARCH_028_Match: Match never resolves a path that is not clean, but for the "./" of a flat repository at the root (Q-DEB-39), and
// never panics.
func FuzzR_ARCH_028_Match(f *testing.F) { formattest.FuzzMatch(f, New(), rootFlatPrefix) }

// packagesDoc is a Packages document with one paragraph per version of the package hello.
func packagesDoc(versions ...string) []byte {
	var b strings.Builder
	for i, v := range versions {
		if i > 0 {
			b.WriteString("\n")
		}
		fmt.Fprintf(&b, "Package: hello\nVersion: %s\nArchitecture: amd64\nFilename: pool/h/hello/hello_%s_amd64.deb\nSize: 1\nSHA256: %s\n", v, v, strings.Repeat("a", 64))
	}
	return []byte(b.String())
}

func fieldOf(paragraph, name string) string {
	for _, l := range strings.Split(paragraph, "\n") {
		if v, ok := strings.CutPrefix(l, name+": "); ok {
			return v
		}
	}
	return ""
}

// kitRelease is an upstream's InRelease as the remote passes it, byte for byte (R-DEB-019).
const kitRelease = "-----BEGIN PGP SIGNED MESSAGE-----\n\nOrigin: test\n-----BEGIN PGP SIGNATURE-----\n\nAAAA\n-----END PGP SIGNATURE-----\n"

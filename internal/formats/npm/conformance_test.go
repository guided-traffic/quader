package npm

import (
	"bytes"
	"context"
	"crypto/sha1" //nolint:gosec // dist.shasum is a SHA-1
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/npm/name"
	"github.com/guided-traffic/quader/internal/formats/npm/npmtest"
	"github.com/guided-traffic/quader/internal/formats/npm/rows"
)

// publishDoc is the body of a publish of name@version with a generated tarball.
func publishDoc(t testing.TB, name, version, tag string) []byte {
	t.Helper()
	tg := tgzFor(t, name, version)
	s512, s1 := sha512.Sum512(tg), sha1.Sum(tg) //nolint:gosec // see the import
	file := fmt.Sprintf("%s-%s.tgz", name, version)
	doc := map[string]any{
		"_id": name, "name": name, "dist-tags": map[string]string{tag: version},
		"versions": map[string]any{version: map[string]any{
			"name": name, "version": version,
			"dist": map[string]any{"integrity": "sha512-" + base64.StdEncoding.EncodeToString(s512[:]), "shasum": hex.EncodeToString(s1[:])},
		}},
		"_attachments": map[string]any{file: map[string]any{
			"content_type": "application/octet-stream", "data": base64.StdEncoding.EncodeToString(tg), "length": len(tg),
		}},
	}
	b, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func tgzFor(t testing.TB, name, version string) []byte {
	t.Helper()
	pj, _ := json.Marshal(map[string]string{"name": name, "version": version})
	return tgz(t, map[string]string{
		"package/package.json": string(pj), "package/index.js": "module.exports = 1\n",
		// The README is wiki content: check 15 looks for this text in what a caller who may not read the wiki gets.
		"package/README.md": "readme of " + name + " " + version + "\n",
	})
}

// conformance is the fixture of the npm format for the kit (R-ARCH-010). Every check
// runs and none is skipped: the remote documents of check 4, the member documents of
// check 5 and the view of check 11 are below. What the kit does not check is listed
// with its reason: the write routes that change no package row (NoRevision) and the
// content routes that only refuse in the kit (NoContent).
func conformance(t *testing.T) formattest.Fixture {
	// The twin reads packages.rev_seq of the Host the kit builds for a case, so the
	// revision of a rendered document is the one the Host holds; every Seed binds it.
	var twin *npmtest.Store
	bind := func(h *formattest.Host) { twin.Revisions = func(name string) int64 { return int64(h.RevSeq(name)) } }
	publish := func(name, version string) func(h *formattest.Host) error {
		return func(h *formattest.Host) error {
			bind(h)
			return serveOK(h, http.MethodPut, name, publishDoc(t, name, version, "latest"), 201)
		}
	}
	publishAll := func(name string, versions ...string) func(h *formattest.Host) error {
		return func(h *formattest.Host) error {
			for _, v := range versions {
				if err := publish(name, v)(h); err != nil {
					return err
				}
			}
			return nil
		}
	}
	// revOf is the _rev a client would send for the package now.
	revOf := func(h *formattest.Host, name string) (string, error) {
		row, ok, err := h.Packages().Package(context.Background(), h.Ref(), name)
		if err != nil {
			return "", err
		}
		if !ok {
			return "", fmt.Errorf("package %s does not exist", name)
		}
		return Rev(h.Ref().ID, row.Ref.ID, row.Ref.RevSeq), nil
	}
	unpublish := func(method, path, body string) func(h *formattest.Host) error {
		return func(h *formattest.Host) error {
			rev, err := revOf(h, "lodash")
			if err != nil {
				return err
			}
			return serveOK(h, method, strings.ReplaceAll(path, "{rev}", rev), []byte(body), 200)
		}
	}
	otherDoc := publishDoc(t, "underscore", "1.13.6", "latest")
	const deferredRead = "an endpoint npm defines and quader does not implement answers every reader 404 or 501 (R-NPM-043)"
	return formattest.Fixture{
		Held:        "the list of files a read returns holds what was charged for it (Q-NPM-33570)",
		WikiSamples: []string{"readme of lodash 4.17.20", "readme of lodash 4.17.21"},
		Signatures:  signatureCases(t, bind),
		GateCases:   gateCases(),
		Forms:       map[string][]string{"Accept": {"application/vnd.npm.install-v1+json"}}, // check 12: the abbreviated document
		Host: func() formattest.HostOptions {
			twin = npmtest.New()
			return formattest.HostOptions{
				Data: twin, Resolver: noShadow{},
				Subject:  authz.Subject{Kind: "user", ID: "11111111-1111-1111-1111-111111111111", Name: "alice"},
				Verdicts: vouchAll{},
			}
		},
		Rejects: []string{
			"a/../b", "%2e%2e/etc/passwd", "@a%2f%2e%2e", "a%2525b", "lodash/-/..%2f..%2fx.tgz", "a%00b", "a%5cb", "@acme", "@/ui",
		},
		Paths: []formattest.PathCase{
			{Path: "", Want: formats.PathInfo{Kind: formats.PathComputed}},
			{Path: "lodash", Want: formats.PathInfo{Kind: formats.PathMetadata, Package: "lodash"}},
			{Path: "@acme%2fui", Want: formats.PathInfo{Kind: formats.PathMetadata, Package: "@acme/ui"}},
			{Path: "@acme/ui/1.2.0", Want: formats.PathInfo{Kind: formats.PathMetadata, Package: "@acme/ui", Version: "1.2.0"}},
			{Path: "@acme/ui/latest", Want: formats.PathInfo{Kind: formats.PathMetadata, Package: "@acme/ui"}},
			{Path: "@acme/ui/-/ui-1.2.0.tgz", Want: formats.PathInfo{Kind: formats.Content, Package: "@acme/ui", Version: "1.2.0"}},
			{Path: "@acme%2fui/-/ui-1.2.0.sigstore", Want: formats.PathInfo{Kind: formats.Content, Package: "@acme/ui", Version: "1.2.0"}},
			{Path: "lodash/-/other-1.0.0.tgz", Want: formats.PathInfo{Kind: formats.Content, Package: "lodash"}},
			{Path: "-/ping", Want: formats.PathInfo{Kind: formats.PathVolatile}},
			{Path: "a/b/c", Want: formats.PathInfo{Kind: formats.PathMetadata}},
		},
		Inspect: formattest.InspectTarGz("lodash/-/lodash-1.0.0.tgz", "package/package.json"),
		Content: []formattest.ContentCase{
			{Name: "the registry URL", Path: "", Status: 200},
			{Name: "a package document", Path: "lodash", Status: 200, Seed: publish("lodash", "4.17.21")},
			// npm publishes and asks for a scoped package's document with the "/" of its name encoded in one segment.
			{Name: "a scoped package document", Path: "@acme%2fui", Status: 200, Seed: func(h *formattest.Host) error {
				bind(h)
				return serveOK(h, http.MethodPut, "@acme%2fui", publishDoc(t, "@acme/ui", "1.0.0", "latest"), 201)
			}},
			// Two versions in one document, its tags and a version named by its tag.
			{Name: "a package document of two versions", Path: "lodash", Status: 200, Seed: publishAll("lodash", "4.17.20", "4.17.21")},
			{Name: "the dist-tags of two versions", Path: "-/package/lodash/dist-tags", Status: 200, Seed: publishAll("lodash", "4.17.20", "4.17.21")},
			{Name: "a single version of two by its tag", Path: "lodash/latest", Status: 200, Seed: publishAll("lodash", "4.17.20", "4.17.21")},
			{Name: "an unknown package", Path: "lodash", Status: 404},
			{Name: "a single version", Path: "lodash/4.17.21", Status: 200, Seed: publish("lodash", "4.17.21")},
			{Name: "a single version by its tag", Path: "lodash/latest", Status: 200, Seed: publish("lodash", "4.17.21")},
			{Name: "a version the package does not hold", Path: "lodash/9.9.9", Status: 404, Seed: publish("lodash", "4.17.21")},
			{Name: "a tarball", Path: "lodash/-/lodash-4.17.21.tgz", Status: 200, Seed: publish("lodash", "4.17.21")},
			{Name: "a tarball that is not stored", Path: "lodash/-/lodash-1.0.0.tgz", Status: 404, Seed: publish("lodash", "4.17.21")},
			{Name: "the tarball of an unpublished version", Path: "lodash/-/lodash-4.17.20.tgz", Status: 404, Seed: func(h *formattest.Host) error {
				if err := publishAll("lodash", "4.17.20", "4.17.21")(h); err != nil {
					return err
				}
				return unpublish(http.MethodPut, "lodash/-rev/{rev}", `{"versions":{"4.17.21":{}}}`)(h)
			}},
			{
				// npm unpublish: the client's DELETE of a tarball after the PUT that dropped its version, which check 13 holds to delete on
				// the file (the rev in the path is not read).
				Name: "the unpublish of a tarball whose version is gone", Method: http.MethodDelete, Path: "lodash/-/lodash-4.17.20.tgz/-rev/3-abc",
				Status: 200, Seed: func(h *formattest.Host) error {
					if err := publishAll("lodash", "4.17.20", "4.17.21")(h); err != nil {
						return err
					}
					return unpublish(http.MethodPut, "lodash/-rev/{rev}", `{"versions":{"4.17.21":{}}}`)(h)
				},
			},
			{Name: "the dist-tags", Path: "-/package/lodash/dist-tags", Status: 200, Seed: publish("lodash", "4.17.21")},
			{Name: "ping", Path: "-/ping", Status: 200},
			{Name: "whoami", Path: "-/whoami", Status: 200},
			{Name: "an endpoint npm defines and quader does not implement", Path: "-/all", Status: 404},
			{Name: "the external route of a local repository (R-NPM-034)", Path: "-/external/ext-tarballs/widget-1.0.0.tgz", Status: 404},
			{Name: "the search (R-NPM-037)", Path: "-/v1/search", Status: 200, Seed: publish("lodash", "4.17.21")},
			{Name: "the keys of a local repository (R-SIG-028)", Path: KeysPath, Status: 200},
			{
				Name: "the attestations of a local version whose bundle the trust step vouches for (R-SIG-028)", Path: "-/npm/v1/attestations/lodash@4.17.21",
				Status: 200, Seed: func(h *formattest.Host) error {
					bind(h)
					return serveOK(h, http.MethodPut, "lodash", publishWithBundle(t, "lodash", "4.17.21", bundleSample), http.StatusCreated)
				},
			},
			{
				Name: "the attestations of a local version without a bundle (R-SIG-028)", Path: "-/npm/v1/attestations/lodash@4.17.21", Status: 404,
				Seed: publish("lodash", "4.17.21"),
			},
			{Name: "the audit of a local repository", Method: http.MethodPost, Path: "-/npm/v1/security/advisories/bulk", Body: []byte(`{"lodash":["4.17.21"]}`), Status: 501},
			{Name: "npm 6's quick audit", Method: http.MethodPost, Path: "-/npm/v1/security/audits/quick", Body: []byte(`{}`), Status: 501},
		},
		Deprecation: &formattest.DeprecationFixture{
			Package: "lodash", Version: "4.17.21", Deprecation: formats.Deprecation{Message: "use 5"}, Seed: publish("lodash", "4.17.21"),
		},
		Changes: []formattest.ChangeCase{
			{
				Name: "a first publish (OnCommit)", Package: "lodash",
				Do: func(_ context.Context, h *formattest.Host) error { return publish("lodash", "4.17.21")(h) },
			},
			{
				Name: "a later version (OnCommit)", Package: "lodash", Seed: publish("lodash", "4.17.20"),
				Do: func(_ context.Context, h *formattest.Host) error { return publish("lodash", "4.17.21")(h) },
			},
			{
				Name: "a dist-tag set", Package: "lodash", Seed: publishAll("lodash", "4.17.20", "4.17.21"),
				Do: func(_ context.Context, h *formattest.Host) error {
					return serveOK(h, http.MethodPut, "-/package/lodash/dist-tags/next", []byte(`"4.17.20"`), 200)
				},
			},
			{
				// npm deprecate: the PUT of the document without an attachment, which check 13 holds to deploy as a publish.
				Name: "a deprecation (PUT without an attachment)", Mark: true, Package: "lodash", Seed: publish("lodash", "4.17.21"),
				Do: func(_ context.Context, h *formattest.Host) error {
					return serveOK(h, http.MethodPut, "lodash", []byte(`{"name":"lodash","versions":{"4.17.21":{"name":"lodash","version":"4.17.21","deprecated":"use 5"}}}`), 200)
				},
			},
			{
				Name: "a dist-tag removed", Package: "lodash", Seed: func(h *formattest.Host) error {
					if err := publishAll("lodash", "4.17.20", "4.17.21")(h); err != nil {
						return err
					}
					return serveOK(h, http.MethodPut, "-/package/lodash/dist-tags/next", []byte(`"4.17.20"`), 200)
				},
				Do: func(_ context.Context, h *formattest.Host) error {
					return serveOK(h, http.MethodDelete, "-/package/lodash/dist-tags/next", nil, 200)
				},
			},
			{
				Name: "the unpublish of a version (PUT, OnItemsRemoved)", Package: "lodash", Seed: publishAll("lodash", "4.17.20", "4.17.21"),
				Do: func(_ context.Context, h *formattest.Host) error {
					return unpublish(http.MethodPut, "lodash/-rev/{rev}", `{"versions":{"4.17.20":{}}}`)(h)
				},
			},
			{
				Name: "the unpublish of a package (DELETE)", Package: "lodash", Seed: publishAll("lodash", "4.17.20", "4.17.21"),
				Do: func(_ context.Context, h *formattest.Host) error {
					return unpublish(http.MethodDelete, "lodash/-rev/{rev}", "")(h)
				},
			},
			{
				Name: "the removal of a tarball (OnItemsRemoved)", Package: "lodash", Seed: publishAll("lodash", "4.17.20", "4.17.21"),
				Do: func(ctx context.Context, h *formattest.Host) error {
					rq, err := h.NewRequest(ctx, http.MethodGet, "lodash", nil)
					if err != nil {
						return err
					}
					return h.Remove(ctx, rq, "delete", TarballPath(mustName("lodash"), "4.17.20"))
				},
			},
			{
				Name: "the restore of a tarball from the trash (OnItemsRestored)", Package: "lodash",
				Seed: func(h *formattest.Host) error {
					if err := publishAll("lodash", "4.17.20", "4.17.21")(h); err != nil {
						return err
					}
					return h.Remove(context.Background(), nil, "trash", TarballPath(mustName("lodash"), "4.17.20"))
				},
				Do: func(ctx context.Context, h *formattest.Host) error {
					return h.Restore(ctx, nil, TarballPath(mustName("lodash"), "4.17.20"))
				},
			},
		},
		// The download whose file no npm repository stores: StoredPath refuses it, so the explanation of a virtual repository answers it
		// as naming nothing a member stores (Q-NPM-130).
		HandedOn: map[string]string{
			"npm.external.get": "a virtual repository hands an external dependency's file to a generic remote of its project, which stores it at its own path; no member stores it (R-NPM-034)",
		},
		// The content routes whose cases only refuse; check 7 checks the headers of what a route serves.
		NoContent: map[string]string{
			"npm.audit.bulk":   "the kit's repository is local, which answers 501 (R-NPM-038); the forwarded answer of a remote or virtual repository is tested in handlers_audit_test.go",
			"npm.audit.legacy": "npm 6's audit endpoints answer 501 by design, so npm 6 reports that the registry has no audit (R-NPM-038)",
			"npm.deferred.get": "an endpoint npm defines and quader does not implement answers 404 by design (R-NPM-043)",
			"npm.external.get": "the kit's repository is local, which has no external route and answers 404; a virtual repository's hand-over to a generic remote is tested in test/integration/npm (R-NPM-034)",
		},
		NoRevision: map[string]string{
			"npm.unpublish.tarball": "the PUT of the unpublish removed the version with its files; this request changes nothing and answers 200 for a version that is gone",
			"npm.deferred.put":      "an endpoint npm defines and quader does not implement: it answers 404 and changes nothing",
			"npm.deferred.delete":   "an endpoint npm defines and quader does not implement: it answers 404 and changes nothing",
			"npm.deferred.post":     "an endpoint npm defines and quader does not implement: it answers 501 and changes nothing",
		},
		// The write methods of what npm defines and quader does not implement are decided with read: every reader gets the 404 or
		// the 501 of R-NPM-043, which tells npm the registry has no such endpoint, and none gets a 403 that reads as a missing right.
		Actions: map[string]formattest.RouteAction{
			"npm.deferred.put":    {Own: formats.ActionRead, Why: deferredRead},
			"npm.deferred.delete": {Own: formats.ActionRead, Why: deferredRead},
			"npm.deferred.post":   {Own: formats.ActionRead, Why: deferredRead},
		},
		// The package beside every content case's own, for check 21 (R-BAS-086): no case reads it. Its publish is built once.
		OtherPackage: &formattest.OtherPackage{Name: "underscore", Seed: func(h *formattest.Host) error {
			bind(h)
			return serveOK(h, http.MethodPut, "underscore", otherDoc, 201)
		}},
		Names: []formattest.NameCase{
			{Spellings: []string{"lodash"}}, {Spellings: []string{"@acme/ui"}}, {Spellings: []string{"JSONStream"}},
		},
		// The arrival order is not the SemVer order, so a Stored that sorts by version fails.
		Exposure: &formattest.ExposureFixture{
			Ranges:  []formattest.ExposureRange{{Range: ">=1.0.0 <2.0.0", In: []string{"1.0.0", "1.9.9", "1.5.0-beta.1"}, Out: []string{"2.0.0", "0.9.9"}}},
			Refused: []string{">=1.0.0 <", "one point oh"},
			// Check 35 (R-NPM-048): the packument, its dist-tags and the latest version, with 1.10.0 hidden; 2.0.0 is part of 2.0.0-beta.1,
			// and the remote's 2.0.0 holds the latest tag (Delivery).
			Documents: []string{"view-sample", "-/package/view-sample/dist-tags", "view-sample/latest"},
			Hidden:    "1.10.0",
		},
		View: &formattest.ViewFixture{
			Versions:    []string{"1.0.0", "1.10.0", "1.2.0", "2.0.0-beta.1", "2.0.0"},
			Package:     "view-sample",
			Prereleases: []string{"2.0.0-beta.1"},
			Lines: map[string]formattest.Line{
				"1.0.0": {Major: "1", Minor: "0", Patch: "0"}, "1.10.0": {Major: "1", Minor: "10", Patch: "0"},
				"1.2.0": {Major: "1", Minor: "2", Patch: "0"}, "2.0.0-beta.1": {Major: "2", Minor: "0", Patch: "0"},
				"2.0.0": {Major: "2", Minor: "0", Patch: "0"},
			},
			// How npm reads a dependency's range when it installs (R-API-086, Q-API-490): loose ranges, its pre-release rule, a tag.
			Ranges: []formattest.RangeCase{
				{Range: "^1.2.0", Version: "1.10.0", Want: formats.RangeHolds},
				{Range: "^2.0.0", Version: "1.10.0", Want: formats.RangeOutside},
				{Range: "^2.0.0", Version: "2.0.0-beta.1", Want: formats.RangeOutside},
				{Range: "", Version: "1.0.0", Want: formats.RangeHolds},
				{Range: "latest", Version: "2.0.0", Want: formats.RangeUnknown},
			},
			Runs: runCases(),
			Seed: publishAll("view-sample", "1.0.0", "1.10.0", "1.2.0", "2.0.0-beta.1", "2.0.0"),
		},
		OptionNames: []string{"_authToken", "npmAuthToken", "QUADER_TOKEN"},
		Remote: &formattest.RemoteFixture{
			Upstream: "https://registry.example.org",
			Docs: []formattest.RemoteDoc{
				{Name: "an unscoped package", Path: "lodash", Variant: "full", Body: upstreamDocument(t, "lodash", "https://registry.example.org/lodash/-/", "4.17.20", "4.17.21")},
				{Name: "a scoped package", Path: "@acme%2fui", Variant: "full", Body: upstreamDocument(t, "@acme/ui", "https://registry.example.org/@acme/ui/-/", "1.0.0", "1.1.0-beta.1", "2.0.0")},
			},
			DownloadLinks: tarballLinks,
		},
		Catalogue: catalogueFixture(t),
		// Check 28 (R-REPO-065, Q-NPM-89): the version document of 2.0.0 by its number, beside the tarball and the document of latest.
		Probes: []string{"left-pad/2.0.0"},
		// Check 23 (R-NPM-049): the upstream's latest is the refused 2.0.0, so the package document, the dist-tags and the document
		// of latest show that latest moved to 1.0.0.
		Delivery: &formattest.DeliveryFixture{
			Remote: func() *formattest.MemRemote {
				return &formattest.MemRemote{
					Docs: map[string][]byte{"left-pad": upstreamDocument(t, "left-pad", "https://registry.example.org/left-pad/-/", "1.0.0", "2.0.0")},
					Artifacts: map[string][]byte{
						"left-pad/-/left-pad-1.0.0.tgz": tgzFor(t, "left-pad", "1.0.0"), "left-pad/-/left-pad-2.0.0.tgz": tgzFor(t, "left-pad", "2.0.0"),
					},
				}
			},
			Package: "left-pad", Refused: "2.0.0", Kept: "1.0.0",
			PassSeed: func(h *formattest.Host) error {
				return h.FillUpstreamVariant(context.Background(), "left-pad", documentVariant)
			},
			Documents: []string{"left-pad", "-/package/left-pad/dist-tags", "left-pad/latest"},
			Artifact:  "left-pad/-/left-pad-2.0.0.tgz", KeptArtifact: "left-pad/-/left-pad-1.0.0.tgz",
			// Check 24 (R-NPM-026, Q-REPO-494): the upstream dropped 2.0.0, whose tarball the remote cached and described.
			Held: &formattest.HeldFixture{
				Dropped: func() *formattest.MemRemote {
					return &formattest.MemRemote{Docs: map[string][]byte{"left-pad": upstreamDocument(t, "left-pad", "https://registry.example.org/left-pad/-/", "1.0.0")}}
				},
				Hold: func(h *formattest.Host) error {
					st, ok := h.FormatData(ID).(*npmtest.Store)
					if !ok {
						return errors.New("the host's npm data port is no twin")
					}
					st.SetHeld(h.Ref().ID, "left-pad", []rows.HeldVersion{{Version: "2.0.0", Manifest: `{"name":"left-pad","version":"2.0.0"}`}})
					return nil
				},
				Lists: []string{"left-pad"},
			},
		},
		Merge: &formattest.MergeFixture{
			NoHold: "the merge reads nothing of a remote member but its stored package document, which a fill stores only after reading it " +
				"(R-NPM-024), and the versions the member holds are that document's entries and the removed ones beside it (R-NPM-026)",
			Cases: []formattest.MergeCase{
				{
					Name: "a local member and a remote member that share a version", Path: "lodash",
					Parts: []formats.MemberDocument{
						{Member: formats.RepoRef{Name: qr("local")}, Tier: formats.TierLocal, Position: 0, Doc: markedDocument("lodash", "local", "4.17.21")},
						{Member: formats.RepoRef{Name: qr("remote")}, Tier: formats.TierRemote, Position: 1, Doc: markedDocument("lodash", "remote", "4.17.20", "4.17.21")},
					},
					Sources: []string{"local", "remote"},
					// Check 35: the merged packument, its dist-tags and its latest version, with the newest version hidden.
					Hidden:    "4.17.21",
					Documents: []string{"-/package/lodash/dist-tags", "lodash/latest"},
				},
				{
					Name: "a remote member with a cached tarball before one without, local last", Path: "@acme%2fui",
					Parts: []formats.MemberDocument{
						{Member: formats.RepoRef{Name: qr("first")}, Tier: formats.TierRemote, Position: 0, Doc: markedDocument("@acme/ui", "first", "1.0.0", "2.0.0")},
						{Member: formats.RepoRef{Name: qr("second")}, Tier: formats.TierRemoteCached, Position: 1, Doc: markedDocument("@acme/ui", "second", "1.0.0")},
						{Member: formats.RepoRef{Name: qr("third")}, Tier: formats.TierLocal, Position: 2, Doc: markedDocument("@acme/ui", "third", "2.0.0")},
					},
					Sources: []string{"first", "second", "third"},
				},
			},
			Versions:      documentVersions,
			VersionSource: entrySource,
		},
	}
}

// upstreamDocument is a full document as the public registry serves it: the tarball
// addresses name the upstream, and each integrity is the SHA-512 of the tarball the fixtures'
// upstream serves (tgzFor), which the engine holds a fill to (R-NPM-025, kit check 28).
func upstreamDocument(t testing.TB, pkg, prefix string, versions ...string) []byte {
	t.Helper()
	vs := map[string]any{}
	times := map[string]string{"created": "2020-01-01T00:00:00.000Z", "modified": "2024-01-01T00:00:00.000Z"}
	base := pkg
	if i := strings.IndexByte(pkg, '/'); i >= 0 {
		base = pkg[i+1:]
	}
	for _, v := range versions {
		sum := sha512.Sum512(tgzFor(t, pkg, v))
		vs[v] = map[string]any{
			"name": pkg, "version": v, "description": "upstream " + v,
			"dist": map[string]any{
				"tarball": prefix + base + "-" + v + ".tgz", "integrity": "sha512-" + base64.StdEncoding.EncodeToString(sum[:]),
				"signatures": []any{map[string]string{"keyid": "SHA256:x", "sig": "MEUC"}},
			},
			"_npmUser": map[string]any{"name": "maintainer", "trustedPublisher": map[string]string{"id": "github"}},
		}
		times[v] = "2023-01-01T00:00:00.000Z"
	}
	b, _ := json.Marshal(map[string]any{
		"_id": pkg, "name": pkg, "dist-tags": map[string]string{"latest": versions[len(versions)-1]}, "versions": vs, "time": times,
		"readme": "a <readme> & more",
	})
	return b
}

// markedDocument is a member document whose version entries carry the member that holds
// them, so the check can read back where an entry of the merge came from.
func markedDocument(pkg, member string, versions ...string) []byte {
	vs := map[string]any{}
	for _, v := range versions {
		vs[v] = map[string]any{"name": pkg, "version": v, "x-member": member, "dist": map[string]any{"tarball": "https://" + member + ".example.org/x.tgz"}}
	}
	b, _ := json.Marshal(map[string]any{"name": pkg, "dist-tags": map[string]string{"latest": versions[len(versions)-1]}, "versions": vs})
	return b
}

func tarballLinks(doc []byte) []string {
	var d struct {
		Versions map[string]struct {
			Dist struct {
				Tarball string `json:"tarball"`
			} `json:"dist"`
		} `json:"versions"`
	}
	if json.Unmarshal(doc, &d) != nil {
		return nil
	}
	var out []string
	for _, v := range d.Versions {
		out = append(out, v.Dist.Tarball)
	}
	return out
}

func documentVersions(doc []byte) []string {
	var d struct {
		Versions map[string]json.RawMessage `json:"versions"`
	}
	if json.Unmarshal(doc, &d) != nil {
		return nil
	}
	var out []string
	for v := range d.Versions {
		out = append(out, v)
	}
	return out
}

func entrySource(doc []byte, version string) string {
	var d struct {
		Versions map[string]struct {
			Member string `json:"x-member"`
		} `json:"versions"`
	}
	if json.Unmarshal(doc, &d) != nil {
		return ""
	}
	return d.Versions[version].Member
}

func mustName(s string) name.Name {
	n, err := name.Parse(s)
	if err != nil {
		panic(err)
	}
	return n
}

// noShadow is a resolver that finds no remote member to shadow.
type noShadow struct{ formattest.Resolver }

func (noShadow) ShadowCheck(context.Context, *formats.Request, string) (formats.ShadowOutcome, error) {
	return formats.ShadowOutcome{Proceed: true}, nil
}

// serveOK runs a request through the host and requires the status.
func serveOK(h *formattest.Host, method, path string, body []byte, want int) error {
	resp, err := h.Serve(context.Background(), method, path, bytes.NewReader(body), false)
	if err != nil {
		return err
	}
	if resp.Code != want {
		return fmt.Errorf("%s %s: status %d, want %d: %s", method, path, resp.Code, want, resp.Body.String())
	}
	return nil
}

// TestR_ARCH_010_NoCheckIsSkipped: every check of the kit runs over npm (E3.3); a skip added to
// the fixture later fails here, since the kit reports a skipped check as skipped, not as failed.
func TestR_ARCH_010_NoCheckIsSkipped(t *testing.T) {
	if s := conformance(t).Skip; len(s) != 0 {
		t.Fatalf("the npm fixture skips %v", s)
	}
}

// TestR_ARCH_010_Conformance runs the conformance kit over the npm format.
func TestR_ARCH_010_Conformance(t *testing.T) {
	formattest.Run(t, New(), conformance(t))
}

// FuzzKitMatch: Match never resolves a path that is not clean and never panics (R-ARCH-028): the kit's fuzz of every format,
// beside npm's own FuzzMatch of its escaped paths. The names carry no requirement code, because the fuzz job of the closing
// run names its legs and artifacts after them.
func FuzzKitMatch(f *testing.F) { formattest.FuzzMatch(f, New()) }

// FuzzInspect: Inspect never panics, finishes in its deadline and fails only with a client error (R-ARCH-028).
func FuzzInspect(f *testing.F) {
	formattest.FuzzInspect(f, New(), "lodash/-/lodash-1.0.0.tgz", tgzFor(f, "lodash", "1.0.0"))
}

// vouchAll is the trust step of the kit's host: every provenance bundle verified against the public Sigstore (R-SIG-028).
type vouchAll struct{}

func (vouchAll) Refuse(context.Context, *formats.Request, formats.RepoRef, string, [32]byte) error {
	return nil
}

func (vouchAll) CheckAttestations(context.Context, *formats.Request, formats.RepoRef, formats.AttestationCheck) (formats.AttestationAnswer, error) {
	return formats.AttestationAnswer{}, nil
}

func (vouchAll) PublicProvenance(_ context.Context, _ formats.RepoRef, paths []string) (map[string]string, error) {
	out := map[string]string{}
	for _, p := range paths {
		out[p] = "https://slsa.dev/provenance/v1"
	}
	return out, nil
}

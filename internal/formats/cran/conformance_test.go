package cran

import (
	"context"
	"crypto/sha256"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cran/crantest"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// conformance is the fixture of the kit over the local class (R-CRAN-001, R-CRAN-002): an upload goes through the PUT route into the
// in-memory twin of the data port and is read back through the GET route, the indexes, Meta/archive.rds and Archive/ rendered from it; a
// removal and a restore go through the item store's hooks. The checks of the remote and the virtual class are skipped until their
// packages join.
func conformance() formattest.Fixture {
	do := func(fn func(h *formattest.Host) error) func(context.Context, *formattest.Host) error {
		return func(_ context.Context, h *formattest.Host) error { return fn(h) }
	}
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
	win := crantest.Windows("acmehello", "1.0.0", "4.6.2")
	held := seed(source("acmehello", "1.0.0"), source("acmehello", "1.1.0"), stored("bin/windows/contrib/4.6", win))
	// remove removes files as the item store does, for a reason: "delete", "trash" (R-CRAN-014).
	remove := func(reason string, paths ...string) func(context.Context, *formattest.Host) error {
		return func(ctx context.Context, h *formattest.Host) error {
			rq, err := h.NewRequest(ctx, http.MethodGet, paths[0], nil)
			if err != nil {
				return err
			}
			return h.Remove(ctx, rq, reason, paths...)
		}
	}
	winPath := "bin/windows/contrib/4.6/" + crantest.File(win)
	newest := "src/contrib/" + crantest.SourceFile(crantest.Source("acmehello", "1.1.0"))
	signed, signedPath := signedSample()
	versions := []string{"0.9", "1.0-1", "1.0.2", "1.0.10", "1.2.0.9000", "2.0"}
	return formattest.Fixture{
		Host: hostOptions,
		Rejects: []string{
			"src/contrib//acmehello_1.0.0.tar.gz", "acmehello_1.0.0.tar.gz", "src/acmehello_1.0.0.tar.gz", "src/contrib/../x.tar.gz",
			"src/contrib/Meta/current.rds", "src/contrib/Meta/x/archive.rds", "PACKAGES", "src/PACKAGES", "bin/windows/contrib/4/x.zip",
			"bin/windows/contrib/4.6", "bin/windows/x/contrib/4.6/acmehello_1.0.0.zip", "bin/linux/contrib/contrib/4.6/x.tar.gz",
			"bin/Linux/noble/contrib/4.6/x.tar.gz", "bin/macosx/big-sur-arm64/contrib/4.6.1/acmehello_1.0.0.tgz",
			"src/contrib/a/b/c/d/e/f/g/h/i/acmehello_1.0.0.tar.gz",
		},
		Paths: []formattest.PathCase{
			{Path: "src/contrib/acmehello_1.0.0.tar.gz", Want: formats.PathInfo{Kind: formats.Content, Package: "acmehello", Version: "1.0.0"}},
			{Path: "bin/windows/contrib/4.6/acmehello_1.0-2.zip", Want: formats.PathInfo{Kind: formats.Content, Package: "acmehello", Version: "1.0-2"}},
			{
				Path: "bin/linux/noble-x86_64/contrib/4.6/Matrix_1.7-4_R_x86_64-pc-linux-gnu.tar.xz",
				Want: formats.PathInfo{Kind: formats.Content, Package: "Matrix", Version: "1.7-4"},
			},
			{Path: "src/contrib/" + FilePackagesGz, Want: formats.PathInfo{Kind: formats.PathComputed, NameFiltered: true}},
			{Path: "bin/macosx/big-sur-arm64/contrib/4.6/" + FilePackagesRDS, Want: formats.PathInfo{Kind: formats.PathComputed, NameFiltered: true}},
			{Path: "src/contrib/Meta/" + FileArchiveRDS, Want: formats.PathInfo{Kind: formats.PathComputed, NameFiltered: true}},
			{
				Path: "src/contrib/Archive/acmehello/acmehello_0.9.tar.gz",
				Want: formats.PathInfo{Kind: formats.Content, Package: "acmehello", Version: "0.9"},
			},
			{Path: "src/contrib/notes.txt", Want: formats.PathInfo{Kind: formats.PathMetadata}},
		},
		Names: []formattest.NameCase{
			{Spellings: []string{"acmehello"}},
			{Spellings: []string{"Matrix"}},
			{Spellings: []string{"matrix"}},
			{Spellings: []string{"data.table"}},
			{Spellings: []string{"R6"}},
		},
		OtherPackage: &formattest.OtherPackage{Name: "acmeother", Seed: source("acmeother", "0.1.0")},
		Inspect:      append(formattest.InspectTarGz("src/contrib/acmehello_1.0.0.tar.gz", "acmehello/DESCRIPTION"), formattest.InspectZip("bin/windows/contrib/4.6/acmehello_1.0.0.zip", "acmehello/DESCRIPTION")...),
		Content: []formattest.ContentCase{
			{Name: "a source package", Path: "src/contrib/acmehello_1.0.0.tar.gz", Seed: held},
			{Name: "a source package, HEAD", Method: http.MethodHead, Path: "src/contrib/acmehello_1.0.0.tar.gz", Seed: held},
			{Name: "a Windows binary", Path: "bin/windows/contrib/4.6/" + crantest.File(win), Seed: held},
			{Name: "a package file the repository does not hold", Path: "src/contrib/acmehello_9.0.tar.gz", Seed: held, Status: http.StatusNotFound},
			{Name: "the index of the sources", Path: "src/contrib/" + FilePackages, Seed: held},
			{Name: "the index of the sources, gzip", Path: "src/contrib/" + FilePackagesGz, Seed: held},
			{Name: "the index of a binary directory, RDS", Path: "bin/windows/contrib/4.6/" + FilePackagesRDS, Seed: held},
			{Name: "the empty index of a directory without a file", Path: "bin/macosx/big-sur-arm64/contrib/4.6/" + FilePackages, Seed: held},
			{Name: "the archived versions", Path: "src/contrib/Meta/" + FileArchiveRDS, Seed: held},
			{Name: "an archived version", Path: "src/contrib/Archive/acmehello/acmehello_1.0.0.tar.gz", Seed: held},
			{Name: "the newest version below Archive/", Path: "src/contrib/Archive/acmehello/acmehello_1.1.0.tar.gz", Seed: held, Status: http.StatusNotFound},
			{Name: "an archived version below another name", Path: "src/contrib/Archive/acmeother/acmehello_1.0.0.tar.gz", Seed: held, Status: http.StatusNotFound},
			{Name: "a remote's nested file in a local", Path: "src/contrib/a/acmehello_1.0.0.tar.gz", Seed: held, Status: http.StatusNotFound},
		},
		Changes: []formattest.ChangeCase{
			{Name: "a first version (OnCommit)", Package: "acmehello", Do: do(source("acmehello", "1.0.0"))},
			{Name: "a second version (OnCommit)", Package: "acmehello", Seed: source("acmehello", "1.0.0"), Do: do(source("acmehello", "1.1.0"))},
			{
				Name: "a binary of a stored version (OnCommit)", Package: "acmehello", Seed: source("acmehello", "1.0.0"),
				Do: do(stored("bin/windows/contrib/4.6", win)),
			},
			{Name: "the deletion of a binary (OnItemsRemoved)", Package: "acmehello", Seed: held, Do: remove("delete", winPath)},
			{Name: "a version's last file to the trash (OnItemsRemoved)", Package: "acmehello", Seed: held, Do: remove("trash", newest)},
			{
				Name: "the restore of a file from the trash (OnItemsRestored)", Package: "acmehello",
				Seed: seed(held, func(h *formattest.Host) error { return remove("trash", newest)(context.Background(), h) }),
				Do:   func(ctx context.Context, h *formattest.Host) error { return h.Restore(ctx, nil, newest) },
			},
		},
		NoContent: map[string]string{
			routePathGet: "a local holds no file below a remote's Path (formats/cran.md R-CRAN-016): the route answers 404 after the read check",
		},
		Signatures: []formattest.SignatureCase{{
			Kind: kindPackageSignature, Path: signedPath, Commit: stored(dirSources, signed),
			Want: []formats.SignatureCandidate{{
				Object: formats.SignatureLocator{Raw: []byte(sampleSignature)}, Subject: sha(crantest.Build(signed)),
				Role: formats.SignatureRolePublisher, SchemeHint: formats.SignatureSchemeOpenPGP, Source: formats.SignatureSourceEmbedded,
				Location: signedPath, SignedContent: formats.SignatureLocator{Blob: sha(crantest.Build(signed)), Locator: formats.SignatureLocatorRSHA256},
			}},
		}},
		GateCases: []formattest.GateCase{
			{Name: "a source package is an artifact", Seed: held, Path: newest, Want: formats.GateArtifact, Attested: true},
			{Name: "a signed package is an artifact", Seed: stored(dirSources, signed), Path: signedPath, Want: formats.GateArtifact, Attested: true},
			{Name: "a binary is an artifact", Seed: held, Path: winPath, Want: formats.GateArtifact, Attested: true},
			{
				Name: "an index is nothing of its own", Path: "src/contrib/" + FilePackages, Want: formats.GateNone,
				Seed: func(h *formattest.Host) error {
					h.PutItem("src/contrib/"+FilePackages, "text/plain", []byte("Package: acmehello\n"))
					return nil
				},
			},
		},
		View: &formattest.ViewFixture{
			Versions: versions, Package: "acmehello",
			NoPrereleases:  "R has no pre-release: a development version is a fourth part by convention, ordered as any other (formats/cran.md R-CRAN-003)",
			NoVersionLine:  "the version line of the cleanup rules comes with the view data (R-CRAN-024, package CRAN-11)",
			NoDependencies: "a package's dependencies are read for the screens with the view data (R-CRAN-024, package CRAN-11)",
			Seed: func(h *formattest.Host) error {
				for _, v := range versions {
					if err := source("acmehello", v)(h); err != nil {
						return err
					}
				}
				return nil
			},
		},
		Skip: map[formattest.Check]string{
			formattest.CheckRewrite:         "local class only: the remote class joins with R-CRAN-015 (package CRAN-7)",
			formattest.CheckMerge:           "local class only: the virtual class joins with R-CRAN-020 (package CRAN-9)",
			formattest.CheckDelivery:        "local class only: no remote class, so no delivery rules (remote-curation.md R-CUR-023)",
			formattest.CheckUpstreamDeleted: "local class only: no remote class, so no upstream that deletes (repositories-and-proxy.md R-REPO-029)",
			formattest.CheckCatalogue:       "local class only: no remote class, so no upstream catalogue (remote-curation.md R-CUR-023)",
			formattest.CheckVersionPlan:     "local class only: no remote class, so no download ahead and no mirror pass (remote-curation.md R-CUR-011)",
			formattest.CheckWiki:            "no wiki content: a package's DESCRIPTION is shown as the version's facts (R-CRAN-024)",
			formattest.CheckSetup:           "no clients yet: the setup snippets and the guide of R, renv, remotes and pak are R-CRAN-023's (package CRAN-11)",
		},
	}
}

// sampleSignature stands for SHA256.sig: the detector names the bytes as read, and only the platform's check reads them as OpenPGP.
const sampleSignature = "-----BEGIN PGP SIGNATURE-----\n\nwnUEABYKAB0WIQQ=\n-----END PGP SIGNATURE-----\n"

// signedSample is a source package that holds SHA256 and SHA256.sig, and its path.
func signedSample() (crantest.Spec, string) {
	s := crantest.Source("acmesigned", "1.0.0")
	s.Sign = func([]byte) []byte { return []byte(sampleSignature) }
	return s, "src/contrib/" + crantest.SourceFile(s)
}

func sha(b []byte) [32]byte { return sha256.Sum256(b) }

// TestR_CRAN_001_Conformance runs the conformance kit over the format (R-CRAN-001, R-CRAN-002, R-ARCH-010): the routes and their
// examples, the error shape, the crafted archives of check 6, the package rows of an upload, the Bastion's checks, the view. About a
// second; packages of a few hundred bytes, the crafted ones a few kilobytes that expand.
func TestR_CRAN_001_Conformance(t *testing.T) {
	formattest.Run(t, New(), conformance())
}

// FuzzR_ARCH_028_Match: Match never resolves a path that is not clean and never panics.
func FuzzR_ARCH_028_Match(f *testing.F) { formattest.FuzzMatch(f, New()) }

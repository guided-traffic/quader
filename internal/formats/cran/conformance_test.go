package cran

import (
	"context"
	"crypto/sha256"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cran/crantest"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// conformance is the fixture of the kit over the local class (R-CRAN-001, R-CRAN-002): an upload goes through the PUT route into the
// in-memory twin of the data port and is read back through the GET route, the indexes, Meta/archive.rds and Archive/ rendered from it; a
// removal and a restore go through the item store's hooks. The remote class runs over a fake upstream (remoteConformance); the core
// merges no path of the virtual class, whose merge is the unit tests' (virtual_test.go) and the integration area cranvirtual's.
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
	versions := []string{"0.9", "1.0-1", "1.0.2", "1.0.10", "1.1.0.9000", "2.0"}
	fx := formattest.Fixture{
		Host:        hostOptions,
		OptionNames: optionNames(),
		NameAnswers: &formattest.NamesFixture{ // check 42
			Seed: func(h *formattest.Host) error {
				h.FormatData(ID).(*twin).indexes[h.Ref().ID] = []twinIndex{
					{path: "src/contrib/" + FilePackages, body: crantest.Index(crantest.Entry(win, crantest.Build(win), ""))},
				}
				return nil
			},
			Query: formats.NameQuery{Name: "mine"}, Stored: []string{"src/contrib/" + FilePackages},
			Unread: &formattest.UnreadNames{Queued: func(h *formattest.Host) int { return len(h.FormatData(ID).(*twin).fills) }},
		},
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
		Planned: &formattest.PlannedFixture{Content: []formattest.ContentCase{
			{
				Name: "a remote's file below its Path", Path: "src/contrib/a/tinystub_" + kitKept + ".tar.gz",
				Remote: &formattest.ContentRemote{URL: kitUpstream, Upstream: func() *formattest.MemRemote { return kitRemote(kitKept) }},
			},
		}},
		NoContent: map[string]string{
			routePathGet: "a local holds no file below a remote's Path (formats/cran.md R-CRAN-016), and a remote fetches it with the engine's " +
				"download from the address its gate names (R-CRAN-017), which the integration area cranremote holds",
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
			NoPrereleases: "R has no pre-release: a development version is a fourth part by convention, ordered as any other (formats/cran.md R-CRAN-003)",
			// The first three numbers, whatever separates them; a fourth orders within its group (R-CRAN-025).
			Lines: map[string]formattest.Line{
				"0.9": {Major: "0", Minor: "9", Patch: "0"}, "1.0-1": {Major: "1", Minor: "0", Patch: "1"}, "1.0.2": {Major: "1", Minor: "0", Patch: "2"},
				"1.0.10": {Major: "1", Minor: "0", Patch: "10"}, "1.1.0.9000": {Major: "1", Minor: "1", Patch: "0"}, "2.0": {Major: "2", Minor: "0", Patch: "0"},
			},
			// The conditions a DESCRIPTION puts on a name, all of which must hold in R's order (R-CRAN-003, R-CRAN-025): a name named twice is
			// one range of both conditions, 1.0-2 is 1.0.2, "" any version, what R does not read unknown.
			Ranges: []formattest.RangeCase{
				{Range: ">= 1.1", Version: "1.1.0.9000", Want: formats.RangeHolds},
				{Range: ">= 1.1", Version: "1.0-1", Want: formats.RangeOutside},
				{Range: ">= 1.2, < 2.0", Version: "1.2", Want: formats.RangeHolds},
				{Range: ">= 1.2, < 2.0", Version: "2.0", Want: formats.RangeOutside},
				{Range: "< 2.0, < 2.0", Version: "2.0-0", Want: formats.RangeOutside},
				{Range: "== 1.0-2", Version: "1.0.2", Want: formats.RangeHolds},
				{Range: "== 1.0-2", Version: "1.0.10", Want: formats.RangeOutside},
				{Range: "", Version: "0.9", Want: formats.RangeHolds},
				{Range: "~> 1.0", Version: "1.0.2", Want: formats.RangeUnknown},
				{Range: ">= 1.0", Version: "latest", Want: formats.RangeUnknown},
			},
			Runs: runCases(),
			Seed: func(h *formattest.Host) error {
				for _, v := range versions {
					if err := source("acmehello", v)(h); err != nil {
						return err
					}
				}
				return nil
			},
		},
		// An endpoint's range is R's conditions without the name, all of which must hold (R-CRAN-026); the index names a name's newest
		// admitted version, so the rule that hides the newest leaves the one before it as the entry.
		Exposure: &formattest.ExposureFixture{
			Ranges: []formattest.ExposureRange{
				{Range: ">= 1.0-1, < 2.0", In: []string{"1.0-1", "1.0.2", "1.0.10", "1.1.0.9000"}, Out: []string{"0.9", "2.0"}},
				{Range: "(== 1.0.2)", In: []string{"1.0-2", "1.0.2"}, Out: []string{"1.0.10", "1.0-1"}},
			},
			Refused:   []string{"", " , ", "1.0", ">= 1", "~ 1.0", ">= 1.0 < 2.0", strings.Repeat(">= 1.0, ", 40)},
			Documents: []string{"src/contrib/" + FilePackages},
			Hidden:    "2.0",
			Virtual:   exposedVirtual(),
		},
		Skip: map[formattest.Check]string{
			formattest.CheckMerge: "the core merges no path: the handlers take each name of a directory from one member (R-CRAN-020, Q-CRAN-27)",
			formattest.CheckWiki:  "no wiki content: a package's DESCRIPTION is shown as the version's facts (R-CRAN-024)",
		},
	}
	remoteConformance(&fx)
	return fx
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

package generic

import (
	"context"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// The kit's remote repository reads files from a fake upstream of a few dozen bytes each.
const (
	kitUpstream = "https://github.com/"
	kitFile     = "tools/v1.0/tool.bin"
	kitMoving   = "tools/latest/tool.bin"
)

// kitRemote is the fake upstream of the kit: two files, the upstream's checksum file of one, and the names of two paths (metadata
// documents of the variant "name", names.go): the moving path's, which leads to the file, and the file's own, which a HEAD of a path
// that does not move stores.
func kitRemote() *formattest.MemRemote {
	return &formattest.MemRemote{
		Docs: map[string][]byte{kitMoving: []byte(kitFile), kitFile: []byte(kitFile)},
		Artifacts: map[string][]byte{
			kitFile:                  []byte("bytes of the tool, version 1.0"),
			"tools/v1.0/tool.tar.gz": []byte("bytes of the tool's archive"),
			kitFile + ".sha256":      []byte("6c1e6a0d0d5f1f3b5e1f6f8a5a7c4b3e2d1c0b9a8f7e6d5c4b3a291807f6e5d4  tool.bin\n"),
		},
	}
}

func onRemote() *formattest.ContentRemote {
	return &formattest.ContentRemote{URL: kitUpstream, Upstream: kitRemote}
}

// stored fills the files into the remote's cache, as the remote engine stores what it fetched: the kit's engine serves a stored file
// through the Host's item store, with the admission, the serve checks and the content address.
func stored(paths ...string) func(h *formattest.Host) error {
	return func(h *formattest.Host) error {
		up := kitRemote()
		for _, p := range paths {
			if _, err := h.Fill(context.Background(), formats.Path{Path: p}, "application/octet-stream", up.Artifacts[p], nil); err != nil {
				return err
			}
		}
		return nil
	}
}

// put stores the kit's file in a local repository, as a PUT below /files/ does.
func put(body string) func(h *formattest.Host) error {
	return func(h *formattest.Host) error {
		h.PutItem(kitFile, "application/octet-stream", []byte(body))
		return nil
	}
}

// conformance is the fixture of the generic format: the one route of its remote and virtual class (R-GENERIC-020), and no package
// names, so the checks that hold a package and its versions do not apply. A local repository has no route; /files/ serves it and its own
// tests hold it (Q-GENERIC-7, R-GENERIC-002). A virtual repository's walk over members of every format is the platform's, held by the
// integration area genericvirtual. Every skip carries its reason, and the kit refuses a skip the format contradicts.
func conformance(t testing.TB) formattest.Fixture {
	return formattest.Fixture{
		Rejects: []string{"a/../b.bin", "folder/%2e%2e/file", "file.bin%00"},
		Paths: []formattest.PathCase{
			{Path: "file.bin", Want: formats.PathInfo{Kind: formats.Content}},
			{Path: "folder/sub/file.tar.gz", Want: formats.PathInfo{Kind: formats.Content}},
			{Path: "folder/", Want: formats.PathInfo{Kind: formats.PathComputed}},
			{Path: "", Want: formats.PathInfo{Kind: formats.PathComputed}},
		},
		Remote: &formattest.RemoteFixture{
			Upstream: "https://github.com",
			Docs:     []formattest.RemoteDoc{{Name: "the name of a moving path", Path: kitMoving, Variant: nameVariant, Body: []byte(kitFile)}},
			Identity: "a file is passed through byte for byte, and the one document, a name, holds a path below the remote's URL and no address",
		},
		// Check 36: a file below /files/, which every local repository of the format serves without a route of its own.
		Again: &formattest.AgainFixture{First: put("one"), Second: put("two")},
		Content: []formattest.ContentCase{
			{Name: "file", Path: kitFile, Remote: onRemote(), Seed: stored(kitFile)},
			{Name: "HEAD of a file", Method: http.MethodHead, Path: kitFile, Remote: onRemote(), Seed: stored(kitFile)},
			{Name: "file in a folder", Path: "tools/v1.0/tool.tar.gz", Remote: onRemote(), Seed: stored("tools/v1.0/tool.tar.gz")},
			{Name: "file by a name that moves", Path: kitMoving, Remote: onRemote(), Seed: stored(kitFile)},
			{Name: "the upstream's checksum file", Path: kitFile + ".sha256", Remote: onRemote(), Seed: stored(kitFile + ".sha256")},
			{Name: "file the upstream lacks", Path: "tools/v1.0/nope.bin", Remote: onRemote(), Status: http.StatusNotFound},
		},
		Delivery: &formattest.DeliveryFixture{
			Remote: kitRemote, Upstream: kitUpstream, Artifact: kitFile,
			NoLists: "a generic remote has no document that lists versions: a file is a path, and the folder lists what is stored (R-GENERIC-021)",
		},
		OptionNames: []string{"QUADER_TOKEN"},
		Signatures:  signatureCases(t),
		GateCases:   gateCases(),
		Skip: map[formattest.Check]string{
			formattest.CheckMerge:         "nothing is merged: a virtual repository serves every path from one member, decided by its own format (R-GENERIC-010)",
			formattest.CheckInspect:       "Inspect reads no archive: an upload is an opaque file, and the remote adapter reads no answer it fills",
			formattest.CheckRevision:      "no package rows: the format writes none and keeps no hook",
			formattest.CheckNames:         "no package names",
			formattest.CheckView:          "no package screens: the format has no view adapter, its files are listed by the generic layer",
			formattest.CheckWriteRefusals: "no package names: a file of /files/ has no owner and shadows no package (R-AUTHZ-018, R-REPO-048)",
			formattest.CheckCatalogue:     "no package names: no upstream catalogue (Q-REPO-545)",
			formattest.CheckVersionPlan:   "no package names: no version to plan; the HEAD probe names one file (R-GENERIC-023), held by the format's own tests",
		},
	}
}

// TestR_ARCH_010_R_GENERIC_032_Conformance runs the conformance kit over the generic format, the kit tier of its suites (R-GENERIC-032).
// Unit tier, about a second; files of a few dozen bytes.
func TestR_ARCH_010_R_GENERIC_032_Conformance(t *testing.T) {
	formattest.Run(t, Format{}, conformance(t))
}

// TestR_ARCH_010_ConformanceSkipsAreHonest: the skips above hold for the format as it is, and the checks it does not skip pass. A
// format that gains a virtual adapter, package names or package rows fails them.
func TestR_ARCH_010_ConformanceSkipsAreHonest(t *testing.T) {
	fx := conformance(t)
	rep := formattest.Evaluate(Format{}, fx)
	for c := formattest.CheckAmbiguity; c <= formattest.CheckVersionPlan; c++ {
		res := rep.Result(c)
		if _, skipped := fx.Skip[c]; skipped {
			if res.Skipped == "" || len(res.Failures) != 0 {
				t.Errorf("%v: %+v", c, res)
			}
		} else if !res.Passed() {
			t.Errorf("%v: %v", c, res)
		}
	}
}

// FuzzR_ARCH_028_Match: Match never resolves a path that is not clean and never panics, with the traversal inputs of the kit as seeds.
func FuzzR_ARCH_028_Match(f *testing.F) { formattest.FuzzMatch(f, Format{}) }

// TestR_STOR_010_KitChecksumSidecars: generic declares checksum files (catalog.Facts.ChecksumSidecars), so check 26 runs over it and
// passes, and it cannot be skipped.
func TestR_STOR_010_KitChecksumSidecars(t *testing.T) {
	rep := formattest.Evaluate(Format{}, conformance(t))
	if res := rep.Result(formattest.CheckSidecars); !res.Passed() || res.Skipped != "" {
		t.Fatalf("check 26: %+v", res)
	}
	fx := conformance(t)
	fx.Skip[formattest.CheckSidecars] = "not applicable"
	if res := formattest.Evaluate(Format{}, fx).Result(formattest.CheckSidecars); res.Passed() {
		t.Fatalf("a skip of check 26 was accepted: %+v", res)
	}
}

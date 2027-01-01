package conda

import (
	"context"
	"crypto/md5" //nolint:gosec // G501: conda's record names the MD5 of a file; the test computes it, nothing is protected by it
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/condapkg"
	"github.com/guided-traffic/quader/internal/formats/conda/condatest"
	"github.com/guided-traffic/quader/internal/formats/conda/repodata"
	"github.com/guided-traffic/quader/internal/formats/conda/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// conformance is the fixture of the kit over the local class (R-CONDA-001, R-CONDA-002): an upload goes through the PUT route into the
// in-memory twin of the data port and is read back through the GET route; the indexes are rendered from the twin's rows; a delete, the
// trash and its restore move the records and the shards (R-CONDA-011). The class remote's fixtures are remote_conformance_test.go's; the
// core merges nothing of the class virtual, whose handlers choose each name's member (virtual.go).
func conformance() formattest.Fixture {
	storedOfEverySubdir := func() (out []string) {
		for _, sd := range checkedPlatforms() {
			out = append(out, sd+"/"+FileRepodata)
		}
		return out
	}
	hello := condatest.Spec{Name: "acme-hello", Version: "1.0.0", Build: "py_0", Noarch: "python"}
	hello2 := condatest.Spec{Name: "acme-hello", Version: "1.1.0", Build: "py_0", Noarch: "python"}
	tool := condatest.Spec{Name: "acme-tool", Version: "2.0", Build: "h0_0", Subdir: "linux-64"}
	other := condatest.Spec{Name: "acme-other", Version: "3.0", Build: "h0_0", Subdir: "linux-64"}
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
	// remove removes files as the item store does, for a reason: "delete", "trash" (R-CONDA-011).
	remove := func(reason string, paths ...string) func(context.Context, *formattest.Host) error {
		return func(ctx context.Context, h *formattest.Host) error {
			rq, err := h.NewRequest(ctx, http.MethodGet, paths[0], nil)
			if err != nil {
				return err
			}
			return h.Remove(ctx, rq, reason, paths...)
		}
	}
	file := func(s condatest.Spec) string {
		sub := s.Subdir
		if sub == "" {
			sub = noarch
		}
		return sub + "/" + condatest.FileName(s)
	}
	held := seed(uploaded(hello), uploaded(hello2), uploaded(tool))
	versions := []string{"0.9", "1.0rc1", "1.0", "1.0.post1", "1.1", "2!0.1"}
	fx := formattest.Fixture{
		Host:        hostOptions,
		OptionNames: optionNames(),
		NameAnswers: &formattest.NamesFixture{ // check 42
			Seed: func(h *formattest.Host) error {
				for _, sd := range checkedPlatforms() {
					h.FormatData(ID).(*twin).storeDocument(h.Ref().ID, sd+"/"+FileRepodata, []byte(`{"packages":{},"packages.conda":{}}`))
				}
				return nil
			},
			Query: formats.NameQuery{Name: "mine", Path: "linux-64/mine-1.0-0.conda"}, Stored: storedOfEverySubdir(),
		},
		Rejects: []string{
			"noarch//acme-hello-1.0.0-py_0.conda", "acme-hello-1.0.0-py_0.conda", "noarch/../acme-hello-1.0.0-py_0.conda",
			"Linux-64/acme-hello-1.0.0-py_0.conda", "noarch/sub/acme-hello-1.0.0-py_0.conda", "noarch/acme-hello-1.0.0-py_0.zip",
			"noarch/acme-hello.conda", "noarch/ABCDEF0123456789ABCDEF0123456789ABCDEF0123456789ABCDEF0123456789.msgpack.zst",
			"noarch/0123.msgpack.zst", "noarch/repodata.json.bz2", "noarch/current_repodata.json", "noarch/",
		},
		Paths: []formattest.PathCase{
			{Path: file(hello), Want: formats.PathInfo{Kind: formats.Content, Package: "acme-hello", Version: "1.0.0"}},
			{Path: "linux-64/r-base-4.5.2-h0_0.tar.bz2", Want: formats.PathInfo{Kind: formats.Content, Package: "r-base", Version: "4.5.2"}},
			{Path: "noarch/" + FileShardIndex, Want: formats.PathInfo{Kind: formats.PathComputed, NameFiltered: true}},
			{Path: "noarch/" + FileRepodata, Want: formats.PathInfo{Kind: formats.PathComputed, NameFiltered: true}},
			{Path: "linux-64/" + FileRepodataZst, Want: formats.PathInfo{Kind: formats.PathComputed, NameFiltered: true}},
			{Path: "noarch/0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef.msgpack.zst", Want: formats.PathInfo{Kind: formats.PathComputed, NameFiltered: true}},
			{Path: "noarch/notes.txt", Want: formats.PathInfo{Kind: formats.PathMetadata}},
		},
		Names: []formattest.NameCase{
			{Spellings: []string{"acme-hello"}},
			{Spellings: []string{"r-base"}},
			{Spellings: []string{"python_abi"}},
			{Spellings: []string{"libstdcxx-ng"}},
		},
		OtherPackage: &formattest.OtherPackage{Name: "acme-other", Seed: uploaded(other)},
		Inspect:      formattest.InspectZip(file(hello), "metadata.json"),
		Content: []formattest.ContentCase{
			{Name: "a package file", Path: file(hello), Seed: held},
			{Name: "a package file, HEAD", Method: http.MethodHead, Path: file(hello), Seed: held},
			{Name: "a package file the channel does not hold", Path: "noarch/acme-hello-9.0-py_0.conda", Seed: held, Status: http.StatusNotFound},
			{Name: "the shard index of noarch", Path: "noarch/" + FileShardIndex, Seed: held},
			{Name: "the shard index of noarch, empty", Path: "noarch/" + FileShardIndex},
			{Name: "the shard index of a subdir without packages", Path: "osx-arm64/" + FileShardIndex, Seed: held, Status: http.StatusNotFound},
			{Name: "the classic index of noarch", Path: "noarch/" + FileRepodata, Seed: held},
			{Name: "the classic index of noarch, empty", Path: "noarch/" + FileRepodata},
			{Name: "the classic index, zst", Path: "linux-64/" + FileRepodataZst, Seed: held},
			{Name: "the classic index of a subdir without packages", Path: "osx-arm64/" + FileRepodata, Seed: held, Status: http.StatusNotFound},
			{Name: "a name's shard", Path: "noarch/" + shardName(hello, hello2) + shardExt, Seed: held},
			{Name: "a name's shard, HEAD", Method: http.MethodHead, Path: "noarch/" + shardName(hello, hello2) + shardExt, Seed: held},
			{Name: "a shard the channel does not hold", Path: "noarch/" + zeroShard + shardExt, Seed: held, Status: http.StatusNotFound},
		},
		// A virtual channel's classic index is a build of its own, made here before the request, which would wait for it otherwise.
		Planned: &formattest.PlannedFixture{Seed: func(h *formattest.Host) error {
			return RunIndex(context.Background(), twinOf(h), hostSource{h}, h.Ref().ID, []string{noarch, "linux-64"}, false, 0)
		}},
		GateCases: []formattest.GateCase{
			{Name: "a package file is attested and judged by no gate", Seed: held, Path: file(hello), Want: formats.GateNone, Attested: true},
		},
		Changes: []formattest.ChangeCase{
			{Name: "a first version (OnCommit)", Package: "acme-hello", Do: do(uploaded(hello))},
			{Name: "a second version (OnCommit)", Package: "acme-hello", Seed: uploaded(hello), Do: do(uploaded(hello2))},
			{
				Name: "a version's file of another build (OnCommit)", Package: "acme-hello", Seed: uploaded(hello),
				Do: do(uploaded(condatest.Spec{Name: "acme-hello", Version: "1.0.0", Build: "py_1", BuildNumber: 1, Noarch: "python"})),
			},
			{Name: "the deletion of a version (OnItemsRemoved)", Package: "acme-hello", Seed: held, Do: remove("delete", file(hello))},
			{Name: "a version to the trash (OnItemsRemoved)", Package: "acme-hello", Seed: held, Do: remove("trash", file(hello2))},
			{
				Name: "the restore of a version from the trash (OnItemsRestored)", Package: "acme-hello",
				Seed: seed(held, func(h *formattest.Host) error { return remove("trash", file(hello))(context.Background(), h) }),
				Do:   func(ctx context.Context, h *formattest.Host) error { return h.Restore(ctx, nil, file(hello)) },
			},
		},
		View: &formattest.ViewFixture{
			Versions: versions, Package: "acme-hello",
			NoPrereleases: "conda installs the highest version a spec allows, an rc or a dev one included (formats/conda.md R-CONDA-003)",
			// The first three numbers after the epoch, a missing one or one that starts with a letter "0"; an epoch is a line of its own
			// (Q-CONDA-60).
			Lines: map[string]formattest.Line{
				"0.9": {Major: "0", Minor: "9", Patch: "0"}, "1.0rc1": {Major: "1", Minor: "0", Patch: "0"},
				"1.0": {Major: "1", Minor: "0", Patch: "0"}, "1.0.post1": {Major: "1", Minor: "0", Patch: "0"},
				"1.1": {Major: "1", Minor: "1", Patch: "0"}, "2!0.1": {Major: "0", Minor: "1", Patch: "0", Line: "epoch 2"},
			},
			// The version part of a match spec as conda's VersionSpec reads it (R-CONDA-023, Q-CONDA-59): a bare version exact, ".*" a
			// prefix, "," before "|"; parentheses are refused and read as unknown.
			Ranges: []formattest.RangeCase{
				{Range: ">=1.0,<2.0a0", Version: "1.1", Want: formats.RangeHolds},
				{Range: "1.0.*", Version: "1.0.post1", Want: formats.RangeHolds},
				{Range: "1.0", Version: "1.0.post1", Want: formats.RangeOutside},
				{Range: "0.9|>=2!0", Version: "2!0.1", Want: formats.RangeHolds},
				{Range: ">=1.0,<1.1", Version: "1.0rc1", Want: formats.RangeOutside},
				{Range: "(>=1.0|0.9),!=1.1", Version: "1.0", Want: formats.RangeHolds},
				{Range: ">0.9*", Version: "1.0", Want: formats.RangeUnknown},
				{Range: "", Version: "0.9", Want: formats.RangeHolds},
			},
			Runs: runCases(),
			Seed: func(h *formattest.Host) error {
				for _, v := range versions {
					if err := uploaded(condatest.Spec{Name: "acme-hello", Version: v, Build: "py_0", Noarch: "python"})(h); err != nil {
						return err
					}
				}
				return nil
			},
		},
		Scripts: scriptsFixture(), // check 40
		Skip: map[formattest.Check]string{
			formattest.CheckMerge: "the core merges no path: the handlers choose each name's member and serve its shards and files from it (R-CONDA-017, Q-CONDA-14)",
			formattest.CheckWiki:  "no wiki content: a package's about.json is shown as the version's facts (R-CONDA-022)",
		},
	}
	remoteConformance(&fx)
	return fx
}

// shardName is the hash of the shard of the specs' files, one name in one subdir, as the commit writes it.
func shardName(specs ...condatest.Spec) string {
	var recs []rows.Record
	for _, s := range specs {
		f, err := condapkg.ParseFileName(condatest.FileName(s))
		if err != nil {
			panic(err)
		}
		body := condatest.Build(s)
		p, err := condapkg.Read(context.Background(), formattest.Spool(body), f, noarch, untrusted.DefaultLimits())
		if err != nil {
			panic(err)
		}
		rec, err := p.NewRecord(condapkg.Digests{MD5: md5.Sum(body), SHA256: sha256.Sum256(body), Size: int64(len(body))})
		if err != nil {
			panic(err)
		}
		recs = append(recs, rows.Record{File: f.String(), JSON: rec.JSON()})
	}
	s, err := shardOf(recs)
	if err != nil {
		panic(err)
	}
	_, sum, err := repodata.WriteShard(s)
	if err != nil {
		panic(err)
	}
	return hex.EncodeToString(sum[:])
}

// zeroShard is a shard name no channel holds.
const zeroShard = "0000000000000000000000000000000000000000000000000000000000000000"

// TestR_CONDA_001_R_CONDA_002_Conformance runs the conformance kit over the format (R-CONDA-001, R-CONDA-002, R-ARCH-010): the routes and
// their examples, the error shape, the crafted zips of check 6, the package rows of an upload, the indexes for every caller, the Bastion's
// checks, the view. About a second; packages of a few hundred bytes.
func TestR_CONDA_001_R_CONDA_002_Conformance(t *testing.T) {
	formattest.Run(t, New(), conformance())
}

// FuzzR_ARCH_028_Match: Match never resolves a path that is not clean and never panics.
func FuzzR_ARCH_028_Match(f *testing.F) { formattest.FuzzMatch(f, New()) }

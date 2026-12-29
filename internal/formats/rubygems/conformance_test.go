package rubygems

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/formattest/crafted"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemfile"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemtest"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// conformance is the fixture of the kit over the three classes (R-GEMS-001, R-GEMS-002, R-GEMS-015, R-GEMS-019): a push goes through its
// route into the in-memory twin of the data port and is read back through the compact index, the specs files, the .rz and the download;
// a yank takes the version out of the index; a remote's documents and files come from the kit's upstream (remoteConformance); a virtual
// repository's index is built over a local member (exposedVirtual).
func conformance() formattest.Fixture {
	demo := gemtest.Spec{Name: "Acme_Tools", Version: "1.0.0", Deps: []gemtest.Dep{{Name: "rack", Req: []string{"~> 3.0"}}}}
	demoLinux := gemtest.Spec{Name: "Acme_Tools", Version: "1.0.0", Platform: "x86_64-linux"}
	demoRC := gemtest.Spec{Name: "Acme_Tools", Version: "1.1.0.rc1"}
	other := gemtest.Spec{Name: "acme-other", Version: "3.0.0"}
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
	yank := func(form string) func(context.Context, *formattest.Host) error {
		return func(_ context.Context, h *formattest.Host) error {
			r, err := send(h, http.MethodDelete, pathYank, []byte(form), func(r *http.Request) {
				r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			})
			if err == nil && r.Code != http.StatusOK {
				err = fmt.Errorf("yank %s: %d %s", form, r.Code, r.Body.String())
			}
			return err
		}
	}
	held := seed(pushed(demo), pushed(demoLinux), pushed(demoRC))
	// remove removes files as the item store does, for a reason: "delete", "trash" (R-GEMS-013).
	remove := func(reason string, paths ...string) func(context.Context, *formattest.Host) error {
		return func(ctx context.Context, h *formattest.Host) error {
			rq, err := h.NewRequest(ctx, http.MethodGet, paths[0], nil)
			if err != nil {
				return err
			}
			return h.Remove(ctx, rq, reason, paths...)
		}
	}
	signedGem, dataSig := signedSample(demo)
	bundle := gemtest.Bundle("Acme_Tools-1.0.0.gem")
	attPath := gemtest.Path(demo) + attestationsSuffix
	versions := []string{"0.1.0", "0.9", "1.0.0.a", "1.0.0.rc1", "1.0.0", "1.0.1", "2.0.0"}
	fx := formattest.Fixture{
		Reread:          rereadFixture(), // check 39
		Host:            hostOptions,
		OptionNames:     optionNames(),
		NoLocalDocument: "the virtual handlers take each name from one member themselves and never ask Resolver.Metadata, so the merged-metadata cache keeps no RubyGems document (R-GEMS-019)",
		Rejects: []string{
			"info", "info/", "info/12", "info/a/b", "info/-a", "gems/rack.gem", "gems/rack-.gem", "gems/rack-1.0.gem/x", "gems/-1.0.gem",
			"quick/Marshal.4.8/rack.gemspec.rz", "quick/Marshal.4.8/rack-1.0.gemspec", "quick/Marshal.4.4/rack-1.0.gemspec.rz",
			"specs.4.8", "specs.4.4.gz", "other_specs.4.8.gz", "versions/x", "names/x", "api/v1/gems/rack/owners/x",
			"api/v1/gems/rack/versions", "api/v1/gems/yank/x", "api/v1/api_key.yaml", "api/v1/gems/12/owners",
		},
		Paths: []formattest.PathCase{
			{Path: "gems/Acme_Tools-1.0.0.gem", Want: formats.PathInfo{Kind: formats.Content, Package: "Acme_Tools", Version: "1.0.0"}},
			{Path: "gems/Acme_Tools-1.0.0-x86_64-linux.gem", Want: formats.PathInfo{Kind: formats.Content, Package: "Acme_Tools", Version: "1.0.0"}},
			{Path: "gems/Acme_Tools-1.0.0.gem.attestations.json", Want: formats.PathInfo{Kind: formats.Content, Package: "Acme_Tools", Version: "1.0.0"}},
			{Path: "quick/Marshal.4.8/Acme_Tools-1.0.0.gemspec.rz", Want: formats.PathInfo{Kind: formats.PathComputed, Package: "Acme_Tools", Version: "1.0.0"}},
			{Path: "info/Acme_Tools", Want: formats.PathInfo{Kind: formats.PathMetadata, Package: "Acme_Tools"}},
			{Path: pathVersions, Want: formats.PathInfo{Kind: formats.PathMetadata, NameFiltered: true}},
			{Path: pathNames, Want: formats.PathInfo{Kind: formats.PathMetadata, NameFiltered: true}},
			{Path: fileSpecs, Want: formats.PathInfo{Kind: formats.PathMetadata, NameFiltered: true}},
			{Path: pathPush, Want: formats.PathInfo{Kind: formats.PathMetadata}},
			{Path: "notes.txt", Want: formats.PathInfo{Kind: formats.PathMetadata}},
		},
		Names: []formattest.NameCase{
			{Spellings: []string{"Acme_Tools"}},
			{Spellings: []string{"rack"}},
			{Spellings: []string{"nokogiri"}},
		},
		OtherPackage: &formattest.OtherPackage{Name: "acme-other", Seed: pushed(other)},
		Inspect:      inspectGem(gemtest.Path(demo)),
		Content: []formattest.ContentCase{
			{Name: "versions", Path: pathVersions, Seed: held},
			{Name: "versions, HEAD", Method: http.MethodHead, Path: pathVersions, Seed: held},
			{Name: "versions of an empty repository", Path: pathVersions},
			{Name: "an info file", Path: "info/Acme_Tools", Seed: held},
			{Name: "an info file, HEAD", Method: http.MethodHead, Path: "info/Acme_Tools", Seed: held},
			{Name: "an info file of another spelling", Path: "info/acme_tools", Seed: held, Status: http.StatusNotFound},
			{Name: "an info file the repository does not hold", Path: "info/rack", Seed: held, Status: http.StatusNotFound},
			{Name: "names", Path: pathNames, Seed: held},
			{Name: "a .gem", Path: gemtest.Path(demo), Seed: held},
			{Name: "a platform .gem, HEAD", Method: http.MethodHead, Path: gemtest.Path(demoLinux), Seed: held},
			{Name: "a .gem the repository does not hold", Path: "gems/Acme_Tools-9.0.0.gem", Seed: held, Status: http.StatusNotFound},
			{Name: "a .gem of another spelling", Path: "gems/acme_tools-1.0.0.gem", Seed: held, Status: http.StatusNotFound},
			{Name: "a .rz", Path: "quick/Marshal.4.8/Acme_Tools-1.0.0.gemspec.rz", Seed: held},
			{Name: "a .rz of a platform", Path: "quick/Marshal.4.8/Acme_Tools-1.0.0-x86_64-linux.gemspec.rz", Seed: held},
			{Name: "a .rz the repository does not hold", Path: "quick/Marshal.4.8/Acme_Tools-9.0.0.gemspec.rz", Seed: held, Status: http.StatusNotFound},
			{Name: "specs", Path: fileSpecs, Seed: held},
			{Name: "latest specs", Path: fileLatestSpecs, Seed: held},
			{Name: "prerelease specs, HEAD", Method: http.MethodHead, Path: filePrereleaseSpecs, Seed: held},
			{Name: "the owners of a gem", Path: pathPush + "/Acme_Tools/owners", Seed: held, Status: http.StatusForbidden},
		},
		// A virtual repository's index files are a build of its own, which the kit makes when a request asks for it, as the job does.
		Planned: &formattest.PlannedFixture{Seed: func(h *formattest.Host) error { h.FormatData(ID).(*twin).buildsFor(h); return nil }},
		NoContent: map[string]string{
			routeOwners: "Quader has no gem owners: the list answers 403 with the repository's members instead (formats/rubygems.md R-GEMS-014, Q-GEMS-13)",
		},
		Changes: []formattest.ChangeCase{
			{Name: "a first version (OnCommit)", Package: "Acme_Tools", Do: do(pushed(demo))},
			{Name: "a platform of a version (OnCommit)", Package: "Acme_Tools", Seed: pushed(demo), Do: do(pushed(demoLinux))},
			{Name: "a second version (OnCommit)", Package: "Acme_Tools", Seed: pushed(demo), Do: do(pushed(demoRC))},
			{Name: "a yank", Package: "Acme_Tools", Seed: held, Do: yank("gem_name=Acme_Tools&version=1.0.0")},
			{Name: "the deletion of a platform's .gem (OnItemsRemoved)", Package: "Acme_Tools", Seed: held, Do: remove("delete", gemtest.Path(demoLinux))},
			{Name: "a version's last .gem to the trash (OnItemsRemoved)", Package: "Acme_Tools", Seed: held, Do: remove("trash", gemtest.Path(demoRC))},
			{
				Name: "the restore of a .gem from the trash (OnItemsRestored)", Package: "Acme_Tools",
				Seed: seed(held, func(h *formattest.Host) error { return remove("trash", gemtest.Path(demoRC))(context.Background(), h) }),
				Do:   func(ctx context.Context, h *formattest.Host) error { return h.Restore(ctx, nil, gemtest.Path(demoRC)) },
			},
		},
		NoRevision: map[string]string{
			routeSignin:       "Quader has no password to exchange: gem signin answers 403 with the token page and changes nothing (formats/rubygems.md R-GEMS-014)",
			routeOwnersAdd:    "Quader has no gem owners: the change answers 403 and changes nothing (formats/rubygems.md R-GEMS-014)",
			routeOwnersRemove: "Quader has no gem owners: the change answers 403 and changes nothing (formats/rubygems.md R-GEMS-014)",
		},
		Actions: map[string]formattest.RouteAction{
			routeSignin:       {Own: formats.ActionRead, Why: "gem signin changes nothing and answers every reader where a token is made (R-GEMS-014)"},
			routeOwnersAdd:    {Own: formats.ActionRead, Why: "a change of owners changes nothing and answers every reader who decides instead (R-GEMS-014)"},
			routeOwnersRemove: {Own: formats.ActionRead, Why: "a change of owners changes nothing and answers every reader who decides instead (R-GEMS-014)"},
		},
		Signatures: []formattest.SignatureCase{
			{
				Kind: kindGemSignature, Path: gemtest.Path(demo), Commit: pushedBody(signedGem, "application/octet-stream"),
				Want: []formats.SignatureCandidate{{
					Object: formats.SignatureLocator{Raw: dataSig}, Subject: sha256.Sum256(signedGem), Role: formats.SignatureRolePublisher,
					SchemeHint: formats.SignatureSchemeGemX509, Source: formats.SignatureSourceEmbedded, Location: gemtest.Path(demo),
				}},
			},
			{
				Kind: kindAttestation, Path: attPath, Commit: pushedBody(gemtest.Multipart(gemtest.Gem(demo), "["+bundle+"]")),
				Want: []formats.SignatureCandidate{{
					Object:      formats.SignatureLocator{Path: attPath, Locator: "#/0", SHA256: sha256.Sum256([]byte(bundle))},
					SubjectPath: gemtest.Path(demo), Role: formats.SignatureRoleProvenance, SchemeHint: formats.SignatureSchemeSigstoreBundle,
					Source: formats.SignatureSourceSibling, Location: attPath + "#/0",
				}},
			},
		},
		GateCases: []formattest.GateCase{
			{Name: "a .gem", Seed: pushed(demo), Path: gemtest.Path(demo), Want: formats.GateArtifact, Attested: true},
			{Name: "a platform's .gem", Seed: pushed(demoLinux), Path: gemtest.Path(demoLinux), Want: formats.GateArtifact, Attested: true},
			{
				Name: "the attestations kept beside a .gem", Seed: pushedBody(gemtest.Multipart(gemtest.Gem(demo), "["+bundle+"]")),
				Path: attPath, Want: formats.GateSignatureFile,
			},
		},
		Exposure: &formattest.ExposureFixture{
			// A requirement of Gem::Requirement by its constraints: the rule's prereleases decides a pre-release (R-GEMS-026, Q-GEMS-30).
			Ranges: []formattest.ExposureRange{
				{Range: "~> 1.0", In: []string{"1.0", "1.0.1", "1.9.9", "1.5.0.rc1"}, Out: []string{"2.0.0", "0.9", "1.0.0.a", "2.0.0.rc1"}},
				{Range: ">= 2.2, < 3", In: []string{"2.2", "2.9.9", "3.0.0.a"}, Out: []string{"3.0", "2.1.9"}},
				{Range: "= 1.0.0", In: []string{"1.0", "1.0.0", "1.0.0.0"}, Out: []string{"1.0.1", "1.0.0.rc1"}},
			},
			Refused: []string{"", " ", "=> 1.0", "~>", ">= v1", ">= 1.0,", "^1.2", ">= 1" + strings.Repeat(", >= 1", 40)},
			// Check 35 (R-GEMS-026): the versions line and the gem's info file, with the newest release hidden.
			Documents: []string{pathVersions, "info/Acme_Tools"},
			Hidden:    "2.0.0",
			Virtual:   exposedVirtual(),
		},
		Yank: &formattest.YankFixture{Package: "Acme_Tools", Version: "1.0.0", Absent: "9.9.9", Seed: held},
		View: &formattest.ViewFixture{
			Versions: versions, Package: "Acme_Tools", Prereleases: []string{"1.0.0.a", "1.0.0.rc1"},
			// One line, the first three numbers of the release; a pre-release in its release's numbers (R-GEMS-025).
			Lines: map[string]formattest.Line{
				"0.1.0": {Major: "0", Minor: "1", Patch: "0"}, "0.9": {Major: "0", Minor: "9", Patch: "0"},
				"1.0.0.a": {Major: "1", Minor: "0", Patch: "0"}, "1.0.0.rc1": {Major: "1", Minor: "0", Patch: "0"},
				"1.0.0": {Major: "1", Minor: "0", Patch: "0"}, "1.0.1": {Major: "1", Minor: "0", Patch: "1"}, "2.0.0": {Major: "2", Minor: "0", Patch: "0"},
			},
			// A requirement as Bundler and gem read it (R-GEMS-003, R-GEMS-025): ~> by its bump, a pre-release only where a constraint
			// names one, "" being ">= 0".
			Ranges: []formattest.RangeCase{
				{Range: "~> 1.0", Version: "1.9.9", Want: formats.RangeHolds},
				{Range: "~> 1.0", Version: "2.0", Want: formats.RangeOutside},
				{Range: "~> 1.0", Version: "1.5.0.rc1", Want: formats.RangeOutside},
				{Range: ">= 1.0.a", Version: "1.5.0.rc1", Want: formats.RangeHolds},
				{Range: ">= 2.2, < 3", Version: "2.9", Want: formats.RangeHolds},
				{Range: "!= 1.0", Version: "1.0.0", Want: formats.RangeOutside},
				{Range: "", Version: "0.1", Want: formats.RangeHolds},
				{Range: "^1.0", Version: "1.0", Want: formats.RangeUnknown},
				{Range: "~> 1.0", Version: "v1.0", Want: formats.RangeUnknown},
			},
			RunsNothing: "not read yet (SRF-INSTALLSCRIPTS-6)",
			Seed: func(h *formattest.Host) error {
				for _, v := range versions {
					if err := pushed(gemtest.Spec{Name: "Acme_Tools", Version: v})(h); err != nil {
						return err
					}
				}
				return nil
			},
		},
		Skip: map[formattest.Check]string{
			formattest.CheckMerge: "the core merges no path: the handlers take each name from one member and the job builds the index (R-GEMS-019, R-GEMS-020)",
			formattest.CheckWiki:  "no wiki content: a gem's description is a fact of its version (formats/rubygems.md R-GEMS-024)",
		},
	}
	remoteConformance(&fx)
	return fx
}

// signedSample is s's gem signed by a key of the test with its own certificate, as `gem build` signs with `gem cert`'s, and the bytes
// of its data.tar.gz.sig, the object the detector names.
func signedSample(s gemtest.Spec) (gem, dataSig []byte) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		panic(err)
	}
	cert, _ := gemtest.Certificate(key, "dev@example.com", false, nil, nil)
	gem = gemtest.Signed(s, gemtest.Signing{Key: key, Chain: []string{cert}})
	sigs, err := gemfile.ReadSignatures(context.Background(), bytes.NewReader(gem), untrusted.Limits{})
	if err != nil {
		panic(err)
	}
	return gem, sigs[gemfile.Data]
}

// pushedBody is a seed step: the push of a body (a .gem, or the form of gem push --attestation with its Content-Type) that must store it.
func pushedBody(body []byte, contentType string) func(h *formattest.Host) error {
	return func(h *formattest.Host) error {
		r, err := send(h, http.MethodPost, pathPush, body, func(r *http.Request) { r.Header.Set("Content-Type", contentType) })
		if err == nil && r.Code != http.StatusOK {
			err = fmt.Errorf("push: %d %s", r.Code, r.Body.String())
		}
		return err
	}
}

// inspectGem are the crafted .gem files of check 6 (R-GEMS-004, Q-GEMS-34): each is refused with a client error within the deadline.
func inspectGem(path string) []formattest.InspectCase {
	minimal := "--- !ruby/object:Gem::Specification\nname: Acme_Tools\nversion: !ruby/object:Gem::Version\n  version: 1.0.0\n"
	var laughs strings.Builder
	laughs.WriteString(minimal + "a0: &a0 [x, x, x, x, x, x, x, x, x, x]\n")
	for i := 1; i < 10; i++ {
		fmt.Fprintf(&laughs, "a%d: &a%d [*a%d, *a%d, *a%d, *a%d, *a%d, *a%d, *a%d, *a%d, *a%d, *a%d]\n", i, i, i-1, i-1, i-1, i-1, i-1, i-1, i-1, i-1, i-1, i-1)
	}
	deep := minimal + "metadata: " + strings.Repeat("[", 100_000) + strings.Repeat("]", 100_000) + "\n"
	entries := make([]tarEntry, 0, 1000)
	for i := range 1000 {
		entries = append(entries, tarEntry{name: fmt.Sprintf("f%d", i)})
	}
	cases := []struct {
		name string
		data []byte
	}{
		{"not a tar", []byte("this is not a gem")},
		{"a tar of 1,000 entries", plainTar(entries...)},
		{"metadata.gz expanding to 512 MiB", plainTar(tarEntry{name: "metadata.gz", body: crafted.GzipZeros(512 << 20)}, tarEntry{name: "data.tar.gz"})},
		{"a specification of a billion aliases", plainTar(tarEntry{name: "metadata.gz", body: gzipped(laughs.String())}, tarEntry{name: "data.tar.gz"})},
		{"a specification nested 100,000 deep", plainTar(tarEntry{name: "metadata.gz", body: gzipped(deep)}, tarEntry{name: "data.tar.gz"})},
		{"a .gem at another path", gemtest.Gem(gemtest.Spec{Name: "Acme_Tools", Version: "2.0.0"})},
	}
	out := make([]formattest.InspectCase, 0, len(cases))
	for _, c := range cases {
		data := c.data
		out = append(out, formattest.InspectCase{Name: c.name, Path: path, MediaType: mediaGem, Input: crafted.Input{
			Name: c.name, Size: int64(len(data)), Open: func() io.ReadCloser { return io.NopCloser(bytes.NewReader(data)) },
			ReaderAt: bytes.NewReader(data),
		}})
	}
	return out
}

type tarEntry struct {
	name string
	body []byte
}

// plainTar is a tar of the entries, as gem build writes a .gem.
func plainTar(entries ...tarEntry) []byte {
	var b bytes.Buffer
	tw := tar.NewWriter(&b)
	for _, e := range entries {
		_ = tw.WriteHeader(&tar.Header{Name: e.name, Mode: 0o444, Size: int64(len(e.body)), Typeflag: tar.TypeReg})
		_, _ = tw.Write(e.body)
	}
	_ = tw.Close()
	return b.Bytes()
}

func gzipped(s string) []byte {
	var b bytes.Buffer
	zw := gzip.NewWriter(&b)
	_, _ = zw.Write([]byte(s))
	_ = zw.Close()
	return b.Bytes()
}

// TestR_GEMS_001_Conformance runs the conformance kit over the format (R-GEMS-001, R-GEMS-002, R-ARCH-010): the routes and their
// examples, the error shape, the crafted .gem files of check 6, the package rows of a push, the yank, the documents for every caller, the
// Bastion's checks. Gems of 4 KB, a tar's blocks around a few hundred bytes.
func TestR_GEMS_001_Conformance(t *testing.T) {
	formattest.Run(t, New(), conformance())
}

// FuzzR_ARCH_028_Match: Match never resolves a path that is not clean and never panics.
func FuzzR_ARCH_028_Match(f *testing.F) { formattest.FuzzMatch(f, New()) }

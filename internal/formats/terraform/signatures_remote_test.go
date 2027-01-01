package terraform

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"reflect"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
	"github.com/guided-traffic/quader/internal/formats/terraform/version"
	"github.com/guided-traffic/quader/internal/openpgp/openpgptest"
)

// TestR_TF_016_TheUpstreamSignatureIsARegistrySignatureOfTheSHA256SUMS: a remote's stored SHA256SUMS names its signature file's first
// packet as a signature of the role registry whose subject it is, from the SHA256SUMS' side (Q-SIG-499); the same documents of a local
// repository are nothing the layer detects, since only a remote fetches below mirror/. Microseconds; a few hundred bytes.
func TestR_TF_016_TheUpstreamSignatureIsARegistrySignatureOfTheSHA256SUMS(t *testing.T) {
	rel := upstreamProviderAddr.Release(upstreamKept)
	sumsPath := MirrorFilePath(upstreamPkg, upstreamKept, rel.SumsName())
	sigPath := MirrorFilePath(upstreamPkg, upstreamKept, rel.SumsSigName())
	docs, _ := upstreamRelease(upstreamKept, true)
	sum := sha256.Sum256(docs[sumsPath])
	ev := formats.SignatureEvent{
		Repo: formats.RepoRef{ID: 7, Class: formats.Remote}, Path: formats.Path{Path: sumsPath}, MediaType: mediaSums,
		Digests: formats.Digests{SHA256: sum[:]}, Content: formattest.ContentOf(docs[sumsPath]),
	}
	got, err := signatures{}.Detect(context.Background(), ev)
	if err != nil {
		t.Fatal(err)
	}
	want := formats.SignatureCandidate{
		Object: formats.SignatureLocator{Path: sigPath}, Subject: sum, Role: formats.SignatureRoleRegistry,
		SchemeHint: formats.SignatureSchemeOpenPGP, Source: formats.SignatureSourceRelease, Location: sigPath,
	}
	if len(got) != 1 || !reflect.DeepEqual(got[0], want) {
		t.Fatalf("candidates of the remote's SHA256SUMS: %+v, want %+v", got, want)
	}
	ev.Repo.Class = formats.Local
	if got, err := (signatures{}).Detect(context.Background(), ev); err != nil || len(got) != 0 {
		t.Errorf("candidates of a SHA256SUMS below mirror/ of a local repository: %+v, %v, want none", got, err)
	}
}

// TestR_SIG_006_ADownloadAnswerStoredWithOtherContentIsAnnounced: a fill of a platform's download answer that stores other content, a
// platform's first included, has the signatures of its version checked again; the stored content again and another document of the
// version do not. Microseconds.
func TestR_SIG_006_ADownloadAnswerStoredWithOtherContentIsAnnounced(t *testing.T) {
	answer := MirrorDownloadPath(upstreamPkg, upstreamKept, "linux", "amd64")
	version := []string{"7 mirror/" + upstreamPkg + "/" + upstreamKept + "/"}
	for name, c := range map[string]struct {
		path   string
		stored [32]byte
		want   []string
	}{
		"a platform's first answer": {answer, [32]byte{}, version},
		"other content":             {answer, [32]byte{2}, version},
		"the same content":          {answer, [32]byte{1}, nil},
		"SHA256SUMS":                {MirrorFilePath(upstreamPkg, upstreamKept, upstreamProviderAddr.Release(upstreamKept).SumsName()), [32]byte{2}, nil},
	} {
		st := newMem()
		d, err := (remoteAdapter{}).OnFill(context.Background(), nil, formats.FillEvent{
			Repo: formats.RepoRef{ID: 7}, Path: formats.Path{Path: c.path}, Digest: [32]byte{1}, StoredDigest: c.stored, Data: st,
		})
		if err != nil || d != formats.FillByFetchTime || !reflect.DeepEqual(st.storedKeys, c.want) {
			t.Errorf("%s: %v, %v, announced %q, want %q", name, d, err, st.storedKeys, c.want)
		}
	}
}

// TestR_TF_016_ARemotesZipIsCoveredByTheUpstreamsSHA256SUMS: the details of a remote's zip list the upstream's SHA256SUMS of its version
// as the document that covers it, by its file name, with its digest (the subject of the upstream's signatures) and the key that verified
// it at the fill (Q-SIG-499); a version without a stored SHA256SUMS, a local repository's zip and another file name none, nor does a
// stored SHA256SUMS that names the zip by another digest or not at all, or one whose object is lost (Q-TF-15420). Microseconds; documents
// of a few hundred bytes.
func TestR_TF_016_ARemotesZipIsCoveredByTheUpstreamsSHA256SUMS(t *testing.T) {
	ctx := context.Background()
	st := newMem()
	rel := upstreamProviderAddr.Release(upstreamKept)
	sumsPath := MirrorFilePath(upstreamPkg, upstreamKept, rel.SumsName())
	zipPath := MirrorFilePath(upstreamPkg, upstreamKept, rel.ZipName("linux", "amd64"))
	remote := formats.RepoRef{ID: 7, Class: formats.Remote}
	if err := st.RecordVerified(ctx, rows.Version{
		RepoID: remote.ID, Name: upstreamPkg, Version: upstreamKept, Kind: rows.KindProvider, SortKey: version.Key(upstreamKept),
		PublishedBy: nobody, PublishedAt: time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC), SignedBy: openpgptest.RSAFingerprint,
	}); err != nil {
		t.Fatal(err)
	}
	zipName := rel.ZipName("linux", "amd64")
	zip, other := sha256.Sum256([]byte("the zip")), sha256.Sum256([]byte("another zip"))
	line := func(sum [32]byte, name string) string { return hex.EncodeToString(sum[:]) + "  " + name + "\n" }
	store := func(doc string) [32]byte {
		st.documents, st.sums[sumsPath] = map[string][]byte{sumsPath: []byte(doc)}, sha256.Sum256([]byte(doc))
		return st.sums[sumsPath]
	}
	if got, err := (Format{}).Covering(ctx, st, remote, zipPath, zip); err != nil || len(got) != 0 {
		t.Fatalf("covering before the SHA256SUMS is stored: %+v, %v, want none", got, err)
	}
	for what, doc := range map[string]string{
		"names the zip by another digest": line(other, zipName),
		"names other zips alone":          line(zip, rel.ZipName("darwin", "arm64")),
		"is no SHA256SUMS":                "not a list of digests\n",
	} {
		store(doc)
		if got, err := (Format{}).Covering(ctx, st, remote, zipPath, zip); err != nil || len(got) != 0 {
			t.Errorf("covering by a stored document that %s: %+v, %v, want none", what, got, err)
		}
	}
	digest := store(line(other, rel.ZipName("darwin", "arm64")) + line(zip, zipName))
	got, err := Format{}.Covering(ctx, st, remote, zipPath, zip)
	want := formats.CoveringDocument{Path: sumsPath, SHA256: digest, Name: rel.SumsName(), Verifier: openpgptest.RSAFingerprint}
	if err != nil || len(got) != 1 || got[0] != want {
		t.Fatalf("covering of the remote's zip: %+v, %v, want %+v", got, err, want)
	}
	for _, c := range []struct {
		repo formats.RepoRef
		path string
	}{{formats.RepoRef{ID: 7, Class: formats.Local}, zipPath}, {remote, sumsPath}, {remote, MirrorDownloadPath(upstreamPkg, upstreamKept, "linux", "amd64")}} {
		if got, err := (Format{}).Covering(ctx, st, c.repo, c.path, zip); err != nil || len(got) != 0 {
			t.Errorf("covering of %s in a %s repository: %+v, %v, want none", c.path, c.repo.Class, got, err)
		}
	}
	for what, c := range map[string]struct {
		err  error
		want bool
	}{"lost": {errs.ContentMissing("", nil), false}, "in a store that does not answer": {errs.E(errs.Unavailable, errs.CodeUnavailable, ""), true}} {
		st.documentErr = c.err
		if got, err := (Format{}).Covering(ctx, st, remote, zipPath, zip); (err != nil) != c.want || len(got) != 0 {
			t.Errorf("covering by a stored document that is %s: %+v, %v, want no document and an error: %v", what, got, err, c.want)
		}
	}
}

// TestR_SIG_063_TheGateReadsARemotesZipWithTheUpstreamsSHA256SUMS: the gate judges a remote's zip as an artifact covered by the upstream's
// SHA256SUMS once the remote stored it, so that it reads the upstream's signature, which as one of the role registry passes nothing
// (R-SIG-062, Q-SIG-499); before the SHA256SUMS is stored the zip is an artifact covered by nothing. Microseconds; no payload.
func TestR_SIG_063_TheGateReadsARemotesZipWithTheUpstreamsSHA256SUMS(t *testing.T) {
	ctx := context.Background()
	st := newMem()
	h := formattest.NewHost(Format{}, formattest.HostOptions{Class: formats.Remote, Data: st, Resolver: noShadow{}})
	rel := upstreamProviderAddr.Release(upstreamKept)
	zipPath := MirrorFilePath(upstreamPkg, upstreamKept, rel.ZipName("linux", "amd64"))
	if err := st.RecordVerified(ctx, rows.Version{
		RepoID: h.Ref().ID, Name: upstreamPkg, Version: upstreamKept, Kind: rows.KindProvider, SortKey: version.Key(upstreamKept),
		PublishedBy: nobody, PublishedAt: time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC), SignedBy: openpgptest.RSAFingerprint,
	}); err != nil {
		t.Fatal(err)
	}
	ask := func() formats.GateSubject {
		t.Helper()
		got, err := signatures{}.Gate(ctx, h, h.Ref(), []formats.GateItem{{Path: zipPath}})
		if err != nil || len(got) != 1 {
			t.Fatalf("Gate: %+v, %v", got, err)
		}
		return got[0]
	}
	if got := ask(); got.Kind != formats.GateArtifact || len(got.Covering) != 0 {
		t.Fatalf("the zip before the SHA256SUMS is stored: %+v, want an artifact covered by nothing", got)
	}
	digest := sha256.Sum256([]byte("sums"))
	st.sums[MirrorFilePath(upstreamPkg, upstreamKept, rel.SumsName())] = digest
	if got := ask(); got.Kind != formats.GateArtifact || len(got.Covering) != 1 || got.Covering[0] != digest {
		t.Errorf("the zip with its SHA256SUMS stored: %+v, want an artifact covered by the SHA256SUMS' digest", got)
	}
}

// TestR_SIG_044_EveryArchiveAndZipATerraformRepositoryStoresIsAttested: every path form a Terraform repository stores a client's archive
// or zip under is a subject, under its package and version (a module's archive of either type, a local provider's zip, a remote's
// provider zip below mirror/, which both of a remote's protocols fill); no SHA256SUMS, signature, publisher's file or document is.
// Microseconds; no payload.
func TestR_SIG_044_EveryArchiveAndZipATerraformRepositoryStoresIsAttested(t *testing.T) {
	const mod, pkg, ver = "acme/network/aws", "acme/inventory", "0.3.0"
	rel := (Provider{Namespace: "acme", Type: "inventory"}).Release(ver)
	mrel := upstreamProviderAddr.Release(upstreamKept)
	cases := []struct {
		path, name, version string
	}{
		{ArchivePath(mod, "1.2.0", ArchiveZip), mod, "1.2.0"},
		{ArchivePath(mod, "1.2.0", ArchiveTarGz), mod, "1.2.0"},
		{ProviderFilePath(pkg, ver, rel.ZipName("linux", "amd64")), pkg, ver},
		{MirrorFilePath(upstreamPkg, upstreamKept, mrel.ZipName("linux", "amd64")), upstreamPkg, upstreamKept},
		{MirrorFilePath(upstreamPkg, upstreamKept, mrel.ZipName("darwin", "arm64")), upstreamPkg, upstreamKept},
		{VersionsDocumentPath(mod), "", ""},
		{DownloadPath(mod, "1.2.0"), "", ""},
		{LocationPath(mod, "1.2.0"), "", ""},
		{RefsPath(mod, "1.2.0"), "", ""},
		{ProviderVersionsPath(pkg), "", ""},
		{ProviderDownloadPath(pkg, ver, "linux", "amd64"), "", ""},
		{ProviderFilePath(pkg, ver, rel.SumsName()), "", ""},
		{ProviderFilePath(pkg, ver, rel.SumsSigName()), "", ""},
		{ProviderFilePath(pkg, ver, dirPublisher+"/"+rel.SumsName()), "", ""},
		{ProviderFilePath(pkg, ver, dirPublisher+"/"+rel.SumsSigName()), "", ""},
		{ProviderFilePath(pkg, ver, dirPublisher+"/"+rel.ManifestName()), "", ""},
		{ProviderFilePath(pkg, ver, dirPublisher+"/"+rel.DocsName()), "", ""},
		{MirrorVersionsPath(upstreamPkg), "", ""},
		{MirrorDownloadPath(upstreamPkg, upstreamKept, "linux", "amd64"), "", ""},
		{MirrorFilePath(upstreamPkg, upstreamKept, mrel.SumsName()), "", ""},
		{MirrorFilePath(upstreamPkg, upstreamKept, mrel.SumsSigName()), "", ""},
		{UpstreamDiscoveryPath, "", ""},
		{SigningKeyPath, "", ""},
	}
	items := make([]formats.AttestationItem, len(cases))
	for i, c := range cases {
		items[i] = formats.AttestationItem{Path: c.path}
	}
	for _, class := range []formats.Class{formats.Local, formats.Remote} {
		got, err := signatures{}.AttestationSubjects(context.Background(), nil, formats.RepoRef{ID: 7, Class: class}, items)
		if err != nil || len(got) != len(cases) {
			t.Fatalf("subjects in a %s repository: %d, %v, want %d", class, len(got), err, len(cases))
		}
		for i, c := range cases {
			want := formats.AttestationSubject{}
			if c.name != "" {
				want = formats.AttestationSubject{Attested: true, Name: c.name, Version: c.version}
			}
			if !reflect.DeepEqual(got[i], want) {
				t.Errorf("subject of %s in a %s repository: %+v, want %+v", c.path, class, got[i], want)
			}
		}
	}
}

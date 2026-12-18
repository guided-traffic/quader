package terraform

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
	"github.com/guided-traffic/quader/internal/formats/terraform/version"
	"github.com/guided-traffic/quader/internal/openpgp/openpgptest"
)

// The upstream of the kit's remote cases: a provider registry at registry.upstream.test whose release files lie on another host, as
// registry.terraform.io's lie on releases.hashicorp.com. acme/inventory has 0.3.0 and 0.4.0 for linux_amd64, each version's SHA256SUMS
// signed by the RSA fixture key of internal/openpgp/openpgptest, which the download answers return; the zip is the fixture of
// testdata/provider, a few hundred bytes.
const (
	upstreamOrigin  = "https://registry.upstream.test"
	upstreamHost    = "registry.upstream.test"
	releasesOrigin  = "https://releases.upstream.test"
	upstreamPkg     = upstreamHost + "/acme/inventory"
	upstreamMirror  = "mirror/v1/" + upstreamPkg + "/"
	upstreamKept    = "0.3.0"
	upstreamRefused = "0.4.0"
)

// upstreamProvider is acme/inventory at the upstream.
var upstreamProviderAddr = MirrorProvider{Hostname: upstreamHost, Provider: Provider{Namespace: "acme", Type: "inventory"}}

// upstreamZip is the zip of every version of the upstream: the linux_amd64 fixture.
func upstreamZip() []byte {
	b, err := os.ReadFile(linuxZip)
	if err != nil {
		panic(err)
	}
	return b
}

// upstreamVersionsDoc is the upstream's version list of acme/inventory with the versions given.
func upstreamVersionsDoc(vs ...string) []byte {
	type platform struct {
		OS   string `json:"os"`
		Arch string `json:"arch"`
	}
	type entry struct {
		Version   string     `json:"version"`
		Protocols []string   `json:"protocols"`
		Platforms []platform `json:"platforms"`
	}
	d := struct {
		ID       string  `json:"id"`
		Versions []entry `json:"versions"`
	}{ID: "acme/inventory"}
	for _, v := range vs {
		d.Versions = append(d.Versions, entry{Version: v, Protocols: []string{"6.0"}, Platforms: []platform{{OS: "linux", Arch: "amd64"}}})
	}
	b, err := json.Marshal(d)
	if err != nil {
		panic(err)
	}
	return b
}

// upstreamRelease are the stored documents of a version (its download answer, SHA256SUMS and its signature) and its zip, by canonical
// path. With keys false the download answer returns no keys and the signature is left out.
func upstreamRelease(ver string, keys bool) (docs, artifacts map[string][]byte) {
	rel := upstreamProviderAddr.Release(ver)
	zip := upstreamZip()
	sum := sha256.Sum256(zip)
	zipName := rel.ZipName("linux", "amd64")
	sums := renderSHA256SUMS(map[string][]byte{zipName: sum[:]})
	dl := map[string]any{
		"protocols": []string{"6.0"}, "os": "linux", "arch": "amd64", "filename": zipName,
		"download_url":          releasesOrigin + "/inventory/" + ver + "/" + zipName,
		"shasums_url":           releasesOrigin + "/inventory/" + ver + "/" + rel.SumsName(),
		"shasums_signature_url": releasesOrigin + "/inventory/" + ver + "/" + rel.SumsSigName(),
		"shasum":                hex.EncodeToString(sum[:]),
		"signing_keys":          map[string]any{"gpg_public_keys": []any{}},
	}
	docs = map[string][]byte{MirrorFilePath(upstreamPkg, ver, rel.SumsName()): sums}
	if keys {
		pub, err := openpgptest.RSAPublic()
		if err != nil {
			panic(err)
		}
		sig, err := publisherSignature(sums)
		if err != nil {
			panic(err)
		}
		dl["signing_keys"] = map[string]any{"gpg_public_keys": []any{map[string]string{"key_id": openpgptest.RSAFingerprint[24:], "ascii_armor": string(pub)}}}
		docs[MirrorFilePath(upstreamPkg, ver, rel.SumsSigName())] = sig
	}
	b, err := json.Marshal(dl)
	if err != nil {
		panic(err)
	}
	docs[MirrorDownloadPath(upstreamPkg, ver, "linux", "amd64")] = b
	return docs, map[string][]byte{MirrorFilePath(upstreamPkg, ver, zipName): zip}
}

// upstreamWith is the fake upstream with the version list listing listed and the releases of released.
func upstreamWith(listed []string, released ...string) *formattest.MemRemote {
	docs, artifacts := map[string][]byte{MirrorVersionsPath(upstreamPkg): upstreamVersionsDoc(listed...)}, map[string][]byte{}
	for _, v := range released {
		d, a := upstreamRelease(v, true)
		maps.Copy(docs, d)
		maps.Copy(artifacts, a)
	}
	return &formattest.MemRemote{Docs: docs, Artifacts: artifacts}
}

// upstream is the fake upstream with both versions.
func upstream() *formattest.MemRemote {
	return upstreamWith([]string{upstreamKept, upstreamRefused}, upstreamKept, upstreamRefused)
}

// onRemote runs a content case on a remote repository of the upstream.
func onRemote() *formattest.ContentRemote {
	return &formattest.ContentRemote{URL: upstreamOrigin + "/", Upstream: upstream}
}

// holdVersion stores the rows a remote writes for a version whose zip it cached: the verified version and the zip's file.
func holdVersion(h *formattest.Host, ver string) error {
	st, ok := h.FormatData(ID).(*memStore)
	if !ok {
		return fmt.Errorf("the host's Terraform data port is %T, no twin", h.FormatData(ID))
	}
	ctx := context.Background()
	if err := st.RecordVerified(ctx, rows.Version{
		RepoID: h.Ref().ID, Name: upstreamPkg, Version: ver, Kind: rows.KindProvider, SortKey: version.Key(ver), PublishedBy: nobody,
		PublishedAt: time.Date(2026, 12, 10, 10, 0, 0, 0, time.UTC), Protocols: []string{"6.0"}, SignedBy: openpgptest.RSAFingerprint,
	}); err != nil {
		return err
	}
	zip := upstreamZip()
	_, err := st.PutRemoteFile(ctx, nil, h.Ref().ID, upstreamPkg, ver, rows.File{
		Name: upstreamProviderAddr.Release(ver).ZipName("linux", "amd64"), ItemID: 1, SHA256: sha256.Sum256(zip), Size: int64(len(zip)),
		H1: "h1:" + strings.Repeat("A", 43) + "=",
	})
	return err
}

// cacheZip stores what a remote holds once it fetched the zip of a version: the verified version's row, and the zip as an item of its
// fill, which records the file's row.
func cacheZip(ver string) func(h *formattest.Host) error {
	return func(h *formattest.Host) error {
		st, ok := h.FormatData(ID).(*memStore)
		if !ok {
			return fmt.Errorf("the host's Terraform data port is %T, no twin", h.FormatData(ID))
		}
		ctx := context.Background()
		if err := st.RecordVerified(ctx, rows.Version{
			RepoID: h.Ref().ID, Name: upstreamPkg, Version: ver, Kind: rows.KindProvider, SortKey: version.Key(ver), PublishedBy: nobody,
			PublishedAt: time.Date(2026, 12, 10, 10, 0, 0, 0, time.UTC), Protocols: []string{"6.0"}, SignedBy: openpgptest.RSAFingerprint,
		}); err != nil {
			return err
		}
		zip := upstreamZip()
		facts, err := inspectProviderZip(ctx, bytes.NewReader(zip), int64(len(zip)), "inventory")
		if err != nil {
			return err
		}
		p := MirrorFilePath(upstreamPkg, ver, upstreamProviderAddr.Release(ver).ZipName("linux", "amd64"))
		s, _ := ParseMirrorPath(p)
		_, err = h.Fill(ctx, formats.Path{Path: p}, "application/zip", zip, &formats.Inspection{
			Package: upstreamPkg, Version: ver, Payload: &mirrorZip{stored: s, h1: facts.H1},
		})
		return err
	}
}

// remoteFixture is the fixture of check 4: the remote renders the mirror's documents itself and serves no upstream document as it came,
// so Rewrite is the identity.
func remoteFixture() *formattest.RemoteFixture {
	docs, _ := upstreamRelease(upstreamKept, true)
	return &formattest.RemoteFixture{
		Upstream: upstreamOrigin,
		Identity: "the remote serves no upstream document as it came: the network mirror's index.json and <version>.json are rendered from the " +
			"stored version list, download answers and verified SHA256SUMS (R-TF-015)",
		Docs: []formattest.RemoteDoc{
			{Name: "version list", Path: MirrorVersionsPath(upstreamPkg), Request: upstreamMirror + "index.json", Body: upstreamVersionsDoc(upstreamKept)},
			{
				Name: "download answer", Path: MirrorDownloadPath(upstreamPkg, upstreamKept, "linux", "amd64"), Request: upstreamMirror + upstreamKept + ".json",
				Body: docs[MirrorDownloadPath(upstreamPkg, upstreamKept, "linux", "amd64")],
			},
		},
	}
}

// deliveryFixture is the fixture of check 23 and 24 (remote-curation.md R-CUR-003, R-TF-016): acme/inventory with 0.3.0 and 0.4.0
// upstream; a rule refusing 0.4.0 leaves it out of index.json and refuses its version document and its zip. The held case: the
// upstream dropped 0.4.0 from its list, whose zip the remote cached; index.json lists it still.
func deliveryFixture() *formattest.DeliveryFixture {
	return &formattest.DeliveryFixture{
		Remote: upstream, Upstream: upstreamOrigin + "/",
		Package: upstreamPkg, Refused: upstreamRefused, Kept: upstreamKept,
		Documents:    []string{upstreamMirror + "index.json"},
		Artifact:     upstreamMirror + upstreamRefused + "/" + upstreamProviderAddr.Release(upstreamRefused).ZipName("linux", "amd64"),
		KeptArtifact: upstreamMirror + upstreamKept + "/" + upstreamProviderAddr.Release(upstreamKept).ZipName("linux", "amd64"),
		Held: &formattest.HeldFixture{
			Dropped: func() *formattest.MemRemote {
				return upstreamWith([]string{upstreamKept}, upstreamKept, upstreamRefused)
			},
			Hold:  func(h *formattest.Host) error { return holdVersion(h, upstreamRefused) },
			Lists: []string{upstreamMirror + "index.json"},
		},
	}
}

// catalogueFixture is the fixture of check 22 (R-CUR-007): the lookup of hashicorp/null at the Terraform Registry, its version list the
// registry answered on 2026-12-11 (18 versions, 7 KiB), read two versions a page.
func catalogueFixture() *formattest.CatalogueFixture {
	doc, err := os.ReadFile("testdata/catalogue/registry-null-versions.json")
	if err != nil {
		panic(err)
	}
	return &formattest.CatalogueFixture{Cases: []formattest.CatalogueCase{{
		Name: "the Terraform Registry", Base: "https://registry.terraform.io/", Limit: 2,
		Documents: map[string][]byte{MirrorVersionsPath("registry.terraform.io/hashicorp/null"): doc},
		Search:    "null", Level: []string{"hashicorp"},
		Package: "registry.terraform.io/hashicorp/null", Absent: "registry.terraform.io/hashicorp/absent", Malformed: "HashiCorp Null",
	}}}
}

// discoveryFixture are the service discovery documents of check 6: the Terraform Registry's and OpenTofu's, one with modules alone, and
// crafted ones that must be refused - a service on another host, of another scheme, with a query, of the wrong type, none at all, no
// object.
func discoveryFixture() []formattest.DiscoveryCase {
	return []formattest.DiscoveryCase{
		{Name: "the Terraform Registry", Doc: []byte(`{"modules.v1":"/v1/modules/","providers.v1":"/v1/providers/"}`), Valid: true},
		{Name: "modules alone", Doc: []byte(`{"modules.v1":"/v1/modules/"}`), Valid: true},
		{Name: "providers on another host", Doc: []byte(`{"providers.v1":"https://evil.example/v1/providers/"}`)},
		{Name: "providers over http", Doc: []byte(`{"providers.v1":"http://` + upstreamHost + `/v1/providers/"}`)},
		{Name: "providers with a query", Doc: []byte(`{"providers.v1":"/v1/providers/?x=1"}`)},
		{Name: "providers of the wrong type", Doc: []byte(`{"providers.v1":5}`)},
		{Name: "no registry protocol", Doc: []byte(`{"login.v1":{"client":"terraform-cli"}}`)},
		{Name: "not an object", Doc: []byte(`["providers.v1"]`)},
	}
}

// remoteContent are the content cases of the network mirror's routes, on a remote repository of the upstream.
func remoteContent() []formattest.ContentCase {
	zip := upstreamProviderAddr.Release(upstreamKept).ZipName("linux", "amd64")
	return []formattest.ContentCase{
		{Name: "mirror index", Path: upstreamMirror + "index.json", Remote: onRemote()},
		{Name: "mirror index of a provider the upstream lacks", Path: "mirror/v1/" + upstreamHost + "/acme/nope/index.json", Remote: onRemote(), Status: http.StatusNotFound},
		{Name: "mirror index of another host", Path: "mirror/v1/registry.terraform.io/acme/inventory/index.json", Remote: onRemote(), Status: http.StatusNotFound},
		{Name: "mirror version", Path: upstreamMirror + upstreamKept + ".json", Remote: onRemote()},
		{Name: "mirror version the upstream lacks", Path: upstreamMirror + "9.9.9.json", Remote: onRemote(), Status: http.StatusNotFound},
		{Name: "mirror zip", Path: upstreamMirror + upstreamKept + "/" + zip, Remote: onRemote(), Seed: cacheZip(upstreamKept)},
		{Name: "remote discovery", Path: DiscoveryPath, Remote: onRemote()},
	}
}

// mirrorCanonical maps an example of a network mirror route to the stored path it stands for: index.json to the version list, a zip to
// itself below mirror/, both with the address in lower case. A version document is rendered from several stored documents and stands
// for none.
func mirrorCanonical(example string) (string, bool) {
	rest, ok := strings.CutPrefix(example, mirrorV1)
	if !ok {
		return "", false
	}
	seg := strings.Split(rest, "/")
	if len(seg) < 4 {
		return "", false
	}
	pkg := strings.ToLower(strings.Join(seg[:3], "/"))
	switch {
	case len(seg) == 4 && seg[3] == fileIndexJSON:
		return MirrorVersionsPath(pkg), true
	case len(seg) == 5:
		return MirrorFilePath(pkg, seg[3], seg[4]), true
	}
	return "", false
}

// remoteSignatureCase is the sample of the registry kind (Q-SIG-499): the upstream's SHA256SUMS.sig of upstreamKept as a remote stores
// it, one packet whose subject is the SHA256SUMS beside it.
func remoteSignatureCase() formattest.SignatureCase {
	rel := upstreamProviderAddr.Release(upstreamKept)
	sigPath := MirrorFilePath(upstreamPkg, upstreamKept, rel.SumsSigName())
	docs, _ := upstreamRelease(upstreamKept, true)
	return formattest.SignatureCase{
		Kind: kindRegistrySums, Path: sigPath, Body: docs[sigPath], MediaType: mediaSignature,
		Want: []formats.SignatureCandidate{{
			Object: formats.SignatureLocator{Blob: sha256.Sum256(docs[sigPath])}, Part: 0,
			SubjectPath: MirrorFilePath(upstreamPkg, upstreamKept, rel.SumsName()), Role: formats.SignatureRoleRegistry,
			SchemeHint: formats.SignatureSchemeOpenPGP, Source: formats.SignatureSourceRelease, Location: sigPath,
		}},
	}
}

// remoteGateCase is a remote's zip: an artifact its upstream's signature, of the role registry, never passes alone (Q-SIG-499), and that
// Quader's receipt attestation is about (R-SIG-044).
func remoteGateCase() formattest.GateCase {
	return formattest.GateCase{
		Name: "a remote's provider zip", Class: formats.Remote, Seed: cacheZip(upstreamKept), Want: formats.GateArtifact, Attested: true,
		Path: MirrorFilePath(upstreamPkg, upstreamKept, upstreamProviderAddr.Release(upstreamKept).ZipName("linux", "amd64")),
	}
}

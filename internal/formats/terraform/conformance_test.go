package terraform

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// canonicalOf maps a route example to the canonical path it stands for: the module routes below v1/ to the layout's paths with the
// address in lower case, the discovery document to itself; an upload addresses no path before its archive is read.
func canonicalOf(example string) (string, bool) {
	if example == DiscoveryPath || example == SigningKeyPath {
		return example, true
	}
	if strings.HasPrefix(example, mirrorV1) {
		return mirrorCanonical(example)
	}
	rest, ok := strings.CutPrefix(example, protocolV1)
	if !ok {
		return "", false
	}
	seg := strings.Split(rest, "/")
	last := 3
	if seg[0] == dirProviders {
		last = 2
	}
	if len(seg) <= last {
		return rest, true
	}
	for i := 1; i <= last; i++ {
		seg[i] = strings.ToLower(seg[i])
	}
	return strings.Join(seg, "/"), true
}

// conformance is the fixture of the kit (R-TF-014): over the local class a publish goes through the upload route into the in-memory
// twin of the data port; over the remote class the network mirror's routes read a fake upstream (remote_fixture_test.go). The checks of
// the virtual class merge the members' version lists (virtual_fixture_test.go).
func conformance() formattest.Fixture {
	seed := func(vs ...string) func(h *formattest.Host) error {
		return func(h *formattest.Host) error {
			for _, v := range vs {
				if err := publishModule(v, "module.tar.gz")(h); err != nil {
					return err
				}
			}
			return nil
		}
	}
	do := func(fn func(h *formattest.Host) error) func(context.Context, *formattest.Host) error {
		return func(_ context.Context, h *formattest.Host) error { return fn(h) }
	}
	remove := func(reason string) func(context.Context, *formattest.Host) error {
		return func(ctx context.Context, h *formattest.Host) error {
			rq, err := h.NewRequest(ctx, http.MethodGet, "v1/modules/acme/network/aws/versions", nil)
			if err != nil {
				return err
			}
			return h.Remove(ctx, rq, reason, ArchivePath("acme/network/aws", "1.0.0", ArchiveTarGz))
		}
	}
	versions := []string{"1.0.0", "1.1.0", "2.0.0-rc.1", "2.0.0"}
	const archive = "modules/acme/network/aws/1.0.0/archive.tar.gz"
	const (
		pv        = "providers/acme/inventory/0.3.0/"
		zip       = pv + "terraform-provider-inventory_0.3.0_linux_amd64.zip"
		sums      = pv + "terraform-provider-inventory_0.3.0_SHA256SUMS"
		pubSums   = pv + "publisher/terraform-provider-inventory_0.3.0_SHA256SUMS"
		pubSig    = pv + "publisher/terraform-provider-inventory_0.3.0_SHA256SUMS.sig"
		pubManif  = pv + "publisher/terraform-provider-inventory_0.3.0_manifest.json"
		pubDocs   = pv + "publisher/terraform-provider-inventory_0.3.0_docs.tar.gz"
		inventory = "acme/inventory"
	)
	provider := func(publisher bool, vs ...string) func(h *formattest.Host) error {
		return func(h *formattest.Host) error {
			for _, v := range vs {
				if err := publishProvider(v, publisher)(h); err != nil {
					return err
				}
			}
			return nil
		}
	}
	removeProvider := func(ctx context.Context, h *formattest.Host) error {
		rq, err := h.NewRequest(ctx, http.MethodGet, "v1/providers/acme/inventory/versions", nil)
		if err != nil {
			return err
		}
		return h.Remove(ctx, rq, "delete", zip)
	}
	return formattest.Fixture{
		Host: hostOptions,
		Rejects: []string{
			"v1/modules/acme/network/aws/1.0.0/archive.tgz", "v1/modules/acme/net%2Fwork/aws/versions", "v1/modules/acme/network/AWS/versions",
			"v1/modules/-acme/network/aws/versions", "v1/modules/acme/network/aws/1.0.0+b/download", "upload/modules/acme/../aws/1.0.0",
			"v1/providers/acme/inv--entory/versions", "v1/providers/acme/inventory/0.3.0/download/Linux/amd64",
			"v1/providers/acme/inventory/0.3.0/publisher/terraform-provider-inventory_0.3.0_SHA256SUMS",
			"v1/providers/acme/inventory/0.3.0/terraform-provider-inventory_0.4.0_SHA256SUMS", "upload/providers/acme/../0.3.0",
			"mirror/v1/localhost/acme/inventory/index.json", "mirror/v1/registry.upstream.test/acme/inv--entory/index.json",
			"mirror/v1/registry.upstream.test:0/acme/inventory/index.json", "mirror/v1/registry.upstream.test/acme/inventory/0.3.0+b.json",
			"mirror/v1/registry.upstream.test/acme/inventory/0.3.0/terraform-provider-inventory_0.3.0_SHA256SUMS",
			"mirror/v1/registry.upstream.test/acme/inventory/0.3.0/terraform-provider-inventory_0.4.0_linux_amd64.zip",
		},
		Paths: []formattest.PathCase{
			{Path: zip, Want: formats.PathInfo{Kind: formats.Content, Package: inventory, Version: "0.3.0"}},
			{Path: sums, Want: formats.PathInfo{Kind: formats.Content, Package: inventory, Version: "0.3.0"}},
			{Path: pubSig, Want: formats.PathInfo{Kind: formats.Content, Package: inventory, Version: "0.3.0"}},
			{Path: "providers/acme/inventory/versions", Want: formats.PathInfo{Kind: formats.PathMetadata, Package: inventory}},
			{Path: pv + "download/linux/amd64", Want: formats.PathInfo{Kind: formats.PathVolatile, Package: inventory, Version: "0.3.0"}},
			{Path: pv + "other.zip", Want: formats.PathInfo{Kind: formats.PathMetadata, Package: inventory, Version: "0.3.0"}},
			{Path: SigningKeyPath, Want: formats.PathInfo{Kind: formats.PathComputed}},
			{Path: archive, Want: formats.PathInfo{Kind: formats.Content, Package: "acme/network/aws", Version: "1.0.0"}},
			{Path: "modules/acme/network/aws/1.0.0/archive.zip", Want: formats.PathInfo{Kind: formats.Content, Package: "acme/network/aws", Version: "1.0.0"}},
			{Path: "modules/acme/network/aws/versions", Want: formats.PathInfo{Kind: formats.PathMetadata, Package: "acme/network/aws"}},
			{Path: "modules/acme/network/aws/1.0.0/download", Want: formats.PathInfo{Kind: formats.PathVolatile, Package: "acme/network/aws", Version: "1.0.0"}},
			{Path: "modules/acme/network/aws/1.0.0/other.tar.gz", Want: formats.PathInfo{Kind: formats.PathMetadata, Package: "acme/network/aws", Version: "1.0.0"}},
			{Path: "modules/Acme/network/aws/versions", Want: formats.PathInfo{Kind: formats.PathMetadata}},
			{Path: DiscoveryPath, Want: formats.PathInfo{Kind: formats.PathComputed}},
			{Path: "", Want: formats.PathInfo{Kind: formats.PathComputed}},
			{Path: MirrorVersionsPath(upstreamPkg), Want: formats.PathInfo{Kind: formats.PathMetadata, Package: upstreamPkg}},
			{Path: MirrorDownloadPath(upstreamPkg, "0.3.0", "linux", "amd64"), Want: formats.PathInfo{Kind: formats.PathMetadata, Package: upstreamPkg, Version: "0.3.0"}},
			{Path: MirrorFilePath(upstreamPkg, "0.3.0", "terraform-provider-inventory_0.3.0_SHA256SUMS"), Want: formats.PathInfo{Kind: formats.PathMetadata, Package: upstreamPkg, Version: "0.3.0"}},
			{Path: MirrorFilePath(upstreamPkg, "0.3.0", "terraform-provider-inventory_0.3.0_linux_amd64.zip"), Want: formats.PathInfo{Kind: formats.Content, Package: upstreamPkg, Version: "0.3.0"}},
			{Path: UpstreamDiscoveryPath, Want: formats.PathInfo{Kind: formats.PathMetadata}},
		},
		Canonical: canonicalOf,
		Protocol: func(canonical string) string {
			if pkg, ok := strings.CutSuffix(strings.TrimPrefix(canonical, dirMirror+"/"), "/"+fileVersions); ok && strings.HasPrefix(canonical, dirMirror+"/") {
				return mirrorV1 + pkg + "/" + fileIndexJSON
			}
			return protocolV1 + canonical
		},
		Names: []formattest.NameCase{
			{Spellings: []string{"acme/network/aws", "Acme/Network/aws", "ACME/NETWORK/aws"}},
			{Spellings: []string{"hashicorp/consul/aws"}},
			{Spellings: []string{"acme/inventory", "Acme/Inventory", "ACME/INVENTORY"}},
			// A provider of a remote keeps its origin address (R-TF-019).
			{Spellings: []string{"registry.terraform.io/hashicorp/null", "Registry.Terraform.IO/HashiCorp/Null"}},
		},
		Merge:     mergeFixture(),
		Remote:    remoteFixture(),
		Delivery:  deliveryFixture(),
		Catalogue: catalogueFixture(),
		Discovery: discoveryFixture(),
		// The module beside every content case's own, for check 21 (R-BAS-086): one no case reads.
		OtherPackage: &formattest.OtherPackage{Name: "acme/storage/aws", Seed: publishAs("acme", "storage", "aws", "3.0.0", "module.zip")},
		// Check 31 copies a provider version with the publisher's files and its documentation (R-STOR-019, Q-TF-84).
		Copy:        &formattest.CopyFixture{Package: inventory, Version: "0.3.0", Seed: publishProviderDocs("0.3.0")},
		OptionNames: optionNames(),
		Inspect:     append(formattest.InspectTarGz(archive, "main.tf"), formattest.InspectZip("modules/acme/network/aws/1.0.0/archive.zip", "main.tf")...),
		Content: append([]formattest.ContentCase{
			{Name: "discovery", Path: DiscoveryPath},
			{Name: "versions", Path: "v1/modules/acme/network/aws/versions", Seed: seed("1.0.0", "1.1.0")},
			{Name: "versions of a module spelled in another case", Path: "v1/modules/Acme/Network/aws/versions", Seed: seed("1.0.0")},
			{Name: "versions of an unknown module", Path: "v1/modules/acme/nope/aws/versions", Status: http.StatusNotFound},
			{Name: "download", Path: "v1/modules/acme/network/aws/1.0.0/download", Seed: seed("1.0.0"), Status: http.StatusNoContent},
			{Name: "download of an unknown version", Path: "v1/modules/acme/network/aws/9.9.9/download", Seed: seed("1.0.0"), Status: http.StatusNotFound},
			{Name: "archive", Path: "v1/modules/acme/network/aws/1.0.0/archive.tar.gz", Seed: seed("1.0.0")},
			{Name: "archive of the other type", Path: "v1/modules/acme/network/aws/1.0.0/archive.zip", Seed: seed("1.0.0"), Status: http.StatusNotFound},
			{Name: "archive of an unknown version", Path: "v1/modules/acme/network/aws/9.9.9/archive.tar.gz", Status: http.StatusNotFound},
			{Name: "provider versions", Path: "v1/providers/acme/inventory/versions", Seed: provider(false, "0.3.0")},
			{Name: "provider versions of an unknown provider", Path: "v1/providers/acme/nope/versions", Status: http.StatusNotFound},
			{Name: "provider download", Path: "v1/providers/acme/inventory/0.3.0/download/linux/amd64", Seed: provider(false, "0.3.0")},
			{Name: "provider download of a platform the version lacks", Path: "v1/providers/acme/inventory/0.3.0/download/windows/amd64", Seed: provider(false, "0.3.0"), Status: http.StatusNotFound},
			{Name: "provider zip", Path: "v1/" + zip, Seed: provider(false, "0.3.0")},
			{Name: "provider download of a version with documentation", Path: "v1/providers/acme/inventory/0.3.0/download/linux/amd64", Seed: publishProviderDocs("0.3.0")},
			{Name: "provider versions of a version with documentation", Path: "v1/providers/acme/inventory/versions", Seed: publishProviderDocs("0.3.0")},
			{Name: "provider SHA256SUMS", Path: "v1/" + sums, Seed: provider(true, "0.3.0")},
			{Name: "provider SHA256SUMS.sig", Path: "v1/" + sums + ".sig", Seed: provider(true, "0.3.0")},
			{Name: "provider zip of an unknown version", Path: "v1/providers/acme/inventory/9.9.9/terraform-provider-inventory_9.9.9_linux_amd64.zip", Status: http.StatusNotFound},
			{Name: "signing key", Path: SigningKeyPath},
		}, append(remoteContent(), remoteModuleContent()...)...),
		Changes: []formattest.ChangeCase{
			{Name: "a first publish (OnCommit)", Package: "acme/network/aws", Do: do(publishModule("1.0.0", "module.tar.gz"))},
			{Name: "a later version (OnCommit)", Package: "acme/network/aws", Seed: seed("1.0.0"), Do: do(publishModule("1.1.0", "module.zip"))},
			{Name: "the deletion of a version (OnItemsRemoved)", Package: "acme/network/aws", Seed: seed("1.0.0", "1.1.0"), Do: remove("delete")},
			{
				Name: "the restore of a version from the trash (OnItemsRestored)", Package: "acme/network/aws",
				Seed: func(h *formattest.Host) error {
					if err := seed("1.0.0", "1.1.0")(h); err != nil {
						return err
					}
					return remove("trash")(context.Background(), h)
				},
				Do: func(ctx context.Context, h *formattest.Host) error {
					return h.Restore(ctx, nil, ArchivePath("acme/network/aws", "1.0.0", ArchiveTarGz))
				},
			},
			{Name: "a provider publish (OnCommit)", Package: inventory, Do: do(provider(true, "0.3.0"))},
			{Name: "the deletion of a provider version (OnItemsRemoved)", Package: inventory, Seed: provider(false, "0.3.0"), Do: removeProvider},
		},
		Signatures: []formattest.SignatureCase{{
			Kind: kindPublisherSums, Path: pubSig, Commit: provider(true, "0.3.0"),
			Want: []formats.SignatureCandidate{{
				Object: formats.SignatureLocator{Blob: publisherSigBlob()}, Part: 0, SubjectPath: pubSums, Role: formats.SignatureRolePublisher, SchemeHint: formats.SignatureSchemeOpenPGP,
				Source: formats.SignatureSourceRelease, Location: pubSig,
			}},
		}, remoteSignatureCase()},
		GateCases: []formattest.GateCase{
			{Name: "a module archive", Seed: seed("1.0.0"), Path: archive, Want: formats.GateArtifact, Attested: true},
			{Name: "a provider zip without the publisher's signature", Seed: provider(false, "0.3.0"), Path: zip, Want: formats.GateArtifact, Attested: true},
			{Name: "a provider zip covered by the publisher's SHA256SUMS", Seed: provider(true, "0.3.0"), Path: zip, Want: formats.GateArtifact, Covering: []string{pubSums}, Attested: true},
			{Name: "the publisher's SHA256SUMS", Seed: provider(true, "0.3.0"), Path: pubSums, Want: formats.GateArtifact},
			{Name: "the publisher's signature", Seed: provider(true, "0.3.0"), Path: pubSig, Want: formats.GateSignatureFile},
			{Name: "the publisher's manifest", Seed: provider(true, "0.3.0"), Path: pubManif, Want: formats.GateNone},
			{Name: "the publisher's documentation", Seed: publishProviderDocs("0.3.0"), Path: pubDocs, Want: formats.GateNone},
			{Name: "Quader's SHA256SUMS", Seed: provider(true, "0.3.0"), Path: sums, Want: formats.GateNone},
			remoteGateCase(),
		},
		NoRevision: map[string]string{},
		View: &formattest.ViewFixture{
			Versions: versions, Package: "acme/network/aws", Prereleases: []string{"2.0.0-rc.1"},
			Lines: map[string]formattest.Line{
				"1.0.0": {Major: "1", Minor: "0", Patch: "0"}, "1.1.0": {Major: "1", Minor: "1", Patch: "0"},
				"2.0.0-rc.1": {Major: "2", Minor: "0", Patch: "0"}, "2.0.0": {Major: "2", Minor: "0", Patch: "0"},
			},
			NoDependencies: "a module names its dependencies in its HCL, which Quader does not parse (Q-TF-16)",
			Seed:           func(h *formattest.Host) error { return seed(versions...)(h) },
		},
		// The documentation of a provider version is wiki content (R-TF-023); no answer of the protocol carries it.
		WikiSamples: []string{docsSample},
		// The package search finds the provider by the name of its resource inventory_item (R-API-029, Q-TF-82).
		WikiSearch: &formattest.WikiSearchFixture{
			Package: inventory, Text: "Inventory_Item",
			Seed: func(h *formattest.Host) error {
				h.FormatData(ID).(*memStore).versionOf = func(repoID int64, name, ver string) (int64, string, bool) {
					rows, _, err := h.Packages().Versions(context.Background(), h.Ref(), name)
					for _, r := range rows {
						if err == nil && repoID == h.Ref().ID && r.Version == ver {
							return int64(r.ID), h.Ref().Name.String(), true
						}
					}
					return 0, "", false
				}
				return publishProviderDocs("0.3.0")(h)
			},
		},
	}
}

// TestR_ARCH_010_R_TF_001_R_TF_010_Conformance runs the conformance kit over the format (R-TF-014): the format's classes and clients
// (R-TF-001), every protocol route to its action and its refusal (check 13, R-TF-010). It passes with exactly the skips of the fixture,
// each with its reason. Milliseconds to a few seconds; archives of a few hundred bytes and the kit's crafted inputs.
func TestR_ARCH_010_R_TF_001_R_TF_010_Conformance(t *testing.T) {
	formattest.Run(t, Format{}, conformance())
}

// FuzzR_ARCH_028_Match: Match never resolves a path that is not clean and never panics.
func FuzzR_ARCH_028_Match(f *testing.F) { formattest.FuzzMatch(f, Format{}) }

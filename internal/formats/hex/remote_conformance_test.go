package hex

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/hex/hextest"
	"github.com/guided-traffic/quader/internal/formats/hex/hexver"
	"github.com/guided-traffic/quader/internal/formats/hex/registry"
	"github.com/guided-traffic/quader/internal/formats/hex/rows"
)

// The kit's upstream of the class remote (R-HEX-016, R-HEX-017): a Hex repository that signs with one RSA key and holds one package with
// the version the delivery checks keep and the one they refuse, each a tarball of a few hundred bytes. Root keys, key lists and the
// freshness are verify_test.go's and the integration tier's (test/integration/hexremote).

const (
	kitUpstream = "https://hex.kit.test/"
	kitPackage  = "kit_core"
	kitKept     = "1.2.0"
	kitRefused  = "1.9.7"
)

// kitSigner are the keys of the kit's upstream, made once.
var kitSigner = sync.OnceValue(hextest.NewSigner)

// kitSettings is the hex member of a remote of the kit's upstream.
func kitSettings() map[string]any {
	return map[string]any{"upstreamPublicKey": kitSigner().PublicKeyPEM()}
}

// kitTarball is the tarball of a version of the kit's package.
func kitTarball(v string) []byte {
	return hextest.Build(hextest.Spec{Name: kitPackage, Version: v, Requirements: []string{"jason ~> 1.4"}})
}

// upstreamPackage is the Package of the versions of the kit's package, as an upstream writes it.
func upstreamPackage(versions ...string) registry.Package {
	msg := registry.Package{Name: kitPackage, Repository: repoName}
	for _, v := range versions {
		msg.Releases = append(msg.Releases, hextest.ReleaseOf(kitTarball(v), time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)))
	}
	return msg
}

// kitNames is the names file of the kit's upstream: its package and two others, whose Package it does not serve.
func kitNames() []byte {
	return (&registry.Names{Repository: repoName, Packages: []registry.NamesPackage{
		{Name: "acme_kit", UpdatedAt: &registry.Timestamp{Seconds: 1796119200}}, {Name: kitPackage}, {Name: "kit_extra"},
	}}).Marshal()
}

// kitRemote is the fake upstream: its names, the Package of the versions given, and the tarballs of both versions.
func kitRemote(versions ...string) *formattest.MemRemote {
	pkg := upstreamPackage(versions...)
	return &formattest.MemRemote{
		Docs: map[string][]byte{
			PackagePath(kitPackage): kitSigner().File(registry.ResourcePackage, pkg.Marshal()),
			pathNames:               kitSigner().File(registry.ResourceNames, kitNames()),
		},
		Artifacts: map[string][]byte{
			TarballPath(kitPackage, kitKept): kitTarball(kitKept), TarballPath(kitPackage, kitRefused): kitTarball(kitRefused),
		},
		NegativeMisses: true,
	}
}

// filled is a remote's seed: the upstream's Package filled into the rows, which the kit's fake upstream does not do by itself.
func filled(h *formattest.Host) error {
	return h.FillUpstream(context.Background(), PackagePath(kitPackage))
}

// holdRefused stores the row of the refused version as its tarball's fill leaves it.
func holdRefused(h *formattest.Host) error {
	st, err := portOf(h.FormatData(ID))
	if err != nil {
		return err
	}
	v, err := hexver.Parse(kitRefused)
	if err != nil {
		return err
	}
	return st.PutRelease(context.Background(), nil, rows.Release{
		RepoID: h.Ref().ID, Name: kitPackage, Version: kitRefused, Precedence: hexver.Precedence(v), ItemID: 99,
		OuterChecksum: sha256.Sum256(kitTarball(kitRefused)),
	})
}

// remoteConformance adds the class remote's fixtures to the kit's: check 4 (no byte of the upstream's registry is served), 22 (the lookup
// over the upstream's Package, the search over its names and an upstream without them), 23 and 24 (the delivery rules and the held release over packages/<name>) and 28 (the version plan).
func remoteConformance(fx *formattest.Fixture) {
	doc := PackagePath(kitPackage)
	settings, err := json.Marshal(kitSettings())
	if err != nil {
		panic(err)
	}
	up := kitRemote(kitKept, kitRefused)
	fx.Remote = &formattest.RemoteFixture{
		Upstream: kitUpstream, Settings: settings, Seed: filled,
		Docs: []formattest.RemoteDoc{{Name: "a package", Path: doc, Body: up.Docs[doc]}},
		Identity: "the upstream's signed Package is never served: the remote renders its own from the rows the fill wrote and signs it " +
			"(R-HEX-012, R-HEX-016)",
	}
	fx.Catalogue = &formattest.CatalogueFixture{Cases: []formattest.CatalogueCase{
		{
			Name: "a Hex repository with one key", Base: kitUpstream, Settings: settings, Limit: 1, Documents: up.Docs,
			Search: "kit", Package: kitPackage, Absent: "kit_absent", Malformed: "Kit Core",
		},
		{
			Name: "a Hex repository without names", Base: kitUpstream, Settings: settings, Limit: 1,
			Documents: map[string][]byte{doc: up.Docs[doc]}, Search: "kit", ExpectSearchUnavailable: true,
			Package: kitPackage, Absent: "kit_absent", Malformed: "Kit Core",
		},
	}}
	fx.Delivery = &formattest.DeliveryFixture{
		Remote:   func() *formattest.MemRemote { return kitRemote(kitKept, kitRefused) },
		Upstream: kitUpstream,
		Package:  kitPackage, Refused: kitRefused, Kept: kitKept,
		Documents:    []string{doc},
		Seed:         filled,
		Artifact:     TarballPath(kitPackage, kitRefused),
		KeptArtifact: TarballPath(kitPackage, kitKept),
		Held: &formattest.HeldFixture{
			Dropped: func() *formattest.MemRemote { return kitRemote(kitKept) },
			Hold:    holdRefused,
			Lists:   []string{doc},
		},
	}
	fx.Probes = []string{TarballPath(kitPackage, kitRefused)}
	remote := &formattest.ContentRemote{
		URL: kitUpstream, Document: map[string]any{string(ID): kitSettings()},
		Upstream: func() *formattest.MemRemote { return kitRemote(kitKept, kitRefused) },
	}
	fx.Content = append(fx.Content,
		formattest.ContentCase{Name: "a remote's package", Path: doc, Remote: remote, Seed: filled},
		formattest.ContentCase{Name: "a remote's package, HEAD", Method: http.MethodHead, Path: doc, Remote: remote, Seed: filled},
		formattest.ContentCase{
			Name: "a remote's package its upstream does not have", Path: PackagePath("kit_absent"), Remote: remote, Status: http.StatusNotFound,
		},
		formattest.ContentCase{
			Name: "a remote's tarball its upstream does not list", Path: TarballPath(kitPackage, "9.9.9"), Remote: remote, Seed: filled,
			Status: http.StatusNotFound,
		},
	)
}

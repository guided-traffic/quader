package cargo

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cargo/cargotest"
	"github.com/guided-traffic/quader/internal/formats/cargo/names"
	"github.com/guided-traffic/quader/internal/formats/cargo/rows"
	"github.com/guided-traffic/quader/internal/formats/cargo/semver"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// The kit's remote of the class remote (R-CARGO-015 to R-CARGO-018): an upstream sparse index that holds one crate with the version the
// delivery checks keep and the one they refuse, its index file and each version's .crate of a few hundred bytes.

const (
	kitUpstream = "https://index.kit.test/"
	kitCrate    = "kit-core"
	kitKept     = "1.2.0"
	kitRefused  = "1.9.7"
)

// kitConfig is the upstream's config.json, crates.io's form.
var kitConfig = []byte(`{"dl":"https://static.kit.test/crates","api":"https://kit.test"}`)

// kitCrateFile is the .crate of a version of the kit's crate.
func kitCrateFile(v string) []byte {
	return cargotest.Crate(cargotest.Spec{Name: kitCrate, Version: v})
}

// kitRemote is the fake upstream over the versions, in the order of their publishes: the index file lists them, and each has its .crate.
func kitRemote(versions ...string) *formattest.MemRemote {
	m := &formattest.MemRemote{Docs: map[string][]byte{UpstreamDiscoveryPath: kitConfig}, Artifacts: map[string][]byte{}}
	var file []byte
	for _, v := range versions {
		c := kitCrateFile(v)
		file = append(file, cargotest.Line(kitCrate, v, c, false)...)
		m.Artifacts[names.CratePath(kitCrate, v)] = c
	}
	m.Docs[names.IndexPath(kitCrate)] = file
	return m
}

// holdRefused stores what the remote holds of the refused version once its .crate was cached: the version's row with its line.
func holdRefused(h *formattest.Host) error {
	ctx := context.Background()
	line := cargotest.Line(kitCrate, kitRefused, kitCrateFile(kitRefused), false)
	return h.Write(ctx, nil, func(tx formats.Tx, w formats.PackageWriter) error {
		pkg, _, err := w.EnsureLocked(ctx, h.Ref(), names.Canonical(kitCrate), kitCrate)
		if err != nil {
			return err
		}
		if _, err := w.InsertVersion(ctx, pkg, formats.NewVersion{Version: kitRefused, DisplayVersion: kitRefused}); err != nil {
			return err
		}
		st, err := portOf(h.FormatData(ID))
		if err != nil {
			return err
		}
		return st.PutVersion(ctx, tx, heldRow(h.Ref().ID, kitRefused, line))
	})
}

// remoteConformance adds the class remote's fixtures to the kit's: check 4 (Rewrite is the identity), 6 (the upstream's config.json), 22
// (the lookup over the index file), 23 and 24 (the delivery rules and the held version over the index file) and 28 (the version plan: a
// version's .crate).
func remoteConformance(fx *formattest.Fixture) {
	up := kitRemote(kitKept, kitRefused)
	index := names.IndexPath(kitCrate)
	fx.Remote = &formattest.RemoteFixture{
		Upstream: "https://index.kit.test",
		Docs:     []formattest.RemoteDoc{{Name: "an index file", Path: index, Body: up.Docs[index]}},
		Identity: "an index file's lines are served as they came: they name versions and checksums, never an address (Q-CARGO-18)",
	}
	fx.Discovery = []formattest.DiscoveryCase{
		{Name: "crates.io's config.json", Doc: []byte(`{"dl":"https://static.crates.io/crates","api":"https://crates.io"}`), Valid: true},
		{
			Name: "a registry with markers and auth-required", Valid: true,
			Doc: []byte(`{"dl":"https://dl.example.com/{lowerprefix}/{crate}/{version}/{sha256-checksum}","auth-required":true}`),
		},
		{Name: "no dl", Doc: []byte(`{"api":"https://crates.io"}`)},
		{Name: "a dl that is no URL", Doc: []byte(`{"dl":"/crates"}`)},
		{Name: "a dl of another scheme", Doc: []byte(`{"dl":"file:///etc/{crate}"}`)},
		{Name: "an api that is no URL", Doc: []byte(`{"dl":"https://static.crates.io/crates","api":"crates.io"}`)},
	}
	fx.Catalogue = catalogueFixture()
	fx.Reread = rereadFixture()
	fx.Delivery = &formattest.DeliveryFixture{
		Remote:   func() *formattest.MemRemote { return kitRemote(kitKept, kitRefused) },
		Upstream: kitUpstream,
		Package:  names.Canonical(kitCrate), Refused: kitRefused, Kept: kitKept,
		Documents:    []string{index},
		Queries:      []string{pathCrates + "?q=" + kitCrate},
		Seed:         storedIndex(kitRemote(kitKept, kitRefused).Docs[index]),
		Artifact:     names.CratePath(kitCrate, kitRefused),
		KeptArtifact: names.CratePath(kitCrate, kitKept),
		Held: &formattest.HeldFixture{
			Dropped: func() *formattest.MemRemote { return kitRemote(kitKept) },
			Hold:    holdRefused,
			Lists:   []string{index},
		},
	}
	fx.Probes = []string{names.CratePath(kitCrate, kitRefused)}
	remote := &formattest.ContentRemote{URL: kitUpstream, Upstream: func() *formattest.MemRemote { return kitRemote(kitKept, kitRefused) }}
	searched := &formattest.ContentRemote{URL: kitUpstream, Upstream: func() *formattest.MemRemote {
		m := kitRemote(kitKept, kitRefused)
		m.Queries = func(context.Context, *formats.Request, formats.Query) (*formats.QueryResult, error) {
			return &formats.QueryResult{
				ContentType: mediaJSON,
				Body:        []byte(`{"crates":[{"name":"kit-core","max_version":"1.9.7","description":"The kit."}],"meta":{"total":1}}`),
			}, nil
		}
		return m
	}}
	fx.Content = append(fx.Content,
		formattest.ContentCase{Name: "a remote's index file", Path: index, Remote: remote},
		formattest.ContentCase{Name: "a remote's index file, HEAD", Method: http.MethodHead, Path: index, Remote: remote},
		formattest.ContentCase{Name: "a remote's search, passed through", Path: pathCrates + "?q=kit", Remote: searched},
		formattest.ContentCase{Name: "a remote's search from its rows", Path: pathCrates + "?q=kit", Remote: remote},
	)
}

// rereadFixture is check 39's file (storage.md Q-STOR-8750): a .crate with a description and a README that a remote stored without reading it.
func rereadFixture() *formattest.RereadFixture {
	taken := cargotest.Crate(cargotest.Spec{Name: kitCrate, Version: kitKept, Description: "The kit.", Readme: "# Kit\n", Links: "kit"})
	return &formattest.RereadFixture{
		Path: names.CratePath(kitCrate, kitKept), Taken: taken, Unread: []byte("not a .crate"),
		Seed: storedIndex(cargotest.Line(kitCrate, kitKept, taken, false)),
		Rows: func(h *formattest.Host) any {
			tw, ok := h.FormatData(ID).(*twin)
			if !ok {
				return "the host's data port is no twin"
			}
			return tw.versions
		},
	}
}

// catalogueFixture is check 22's cases (R-CARGO-018): crates.io's shape, whose config.json names an api on its own host that answers the
// search page by page (Q-CARGO-51); a registry whose config.json names no api, which offers no search; and one whose api answers no search
// route, which the engine turns off. Each looks the kit's crate up over its index file.
func catalogueFixture() *formattest.CatalogueFixture {
	index := names.IndexPath(kitCrate)
	docs := func(config string) map[string][]byte {
		return map[string][]byte{UpstreamDiscoveryPath: []byte(config), index: kitRemote("1.0.0", kitKept, kitRefused).Docs[index]}
	}
	hits := []string{
		`{"name":"kit-core","max_version":"1.9.7","description":"The kit.","downloads":12}`,
		`{"name":"kit_tools","max_version":"0.2.0","description":"The kit's tools."}`,
		`{"name":"Kit","max_version":"3.0.0+build.1","description":null}`,
	}
	search := map[string]formattest.CannedAnswer{}
	for n := 1; n <= len(hits); n++ {
		body := `{"crates":[` + strings.Join(hits[:n], ",") + `],"meta":{"total":3}}`
		search["https://kit.test/api/v1/crates?per_page="+strconv.Itoa(n)+"&q=kit"] = formattest.CannedAnswer{Body: []byte(body)}
	}
	lookup := formattest.CatalogueCase{Base: kitUpstream, Limit: 1, Package: kitCrate, Absent: "kit-absent", Malformed: "kit core"}
	withAPI, noAPI, noRoute := lookup, lookup, lookup
	withAPI.Name, withAPI.Search, withAPI.Answers = "crates.io's shape: the search on the api's host", "kit", search
	withAPI.Documents = docs(string(kitConfig))
	noAPI.Name, noAPI.Documents = "a sparse index without an api", docs(`{"dl":"https://index.kit.test/crates"}`)
	noRoute.Name, noRoute.Search, noRoute.ExpectSearchUnavailable = "an api without the search route", "kit", true
	noRoute.Documents = docs(string(kitConfig))
	return &formattest.CatalogueFixture{Cases: []formattest.CatalogueCase{withAPI, noAPI, noRoute}}
}

// heldRow is the row a remote's fill writes for a version of the kit's crate.
func heldRow(repoID int64, v string, line []byte) rows.Version {
	return rows.Version{
		RepoID: repoID, Canonical: names.Canonical(kitCrate), Name: kitCrate, VersionCanon: semver.Canon(v), Version: v, Line: line,
		Facts: []byte(`{}`), State: rows.StateLive,
	}
}

// storedIndex stores the kit crate's index file in the twin as the engine stores what it fetched, which a .crate's fill reads its line
// from (commitFill).
func storedIndex(doc []byte) func(h *formattest.Host) error {
	return func(h *formattest.Host) error {
		tw, ok := h.FormatData(ID).(*twin)
		if !ok {
			return errors.New("the host's data port is no twin")
		}
		tw.storeIndex(h.Ref().ID, names.IndexPath(kitCrate), doc)
		return nil
	}
}

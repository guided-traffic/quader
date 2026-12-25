package gomod

import (
	"context"
	"net/http"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// The kit's remote of the class remote (R-GO-010, R-GO-011): an upstream module proxy that holds one module with the version the delivery
// checks keep and the one they refuse, its list, @latest, each version's .info, .mod and zip of a few hundred bytes.

const (
	kitUpstream = "https://proxy.kit.test/"
	kitModule   = "git.example.com/acme/kit"
	kitKept     = "v1.2.0"
	kitRefused  = "v1.9.7"
)

// kitPaths are the canonical paths of the kit's module.
func kitPath(kind fileKind, v string) string {
	var p string
	switch kind {
	case kindList:
		p, _ = listPath(kitModule)
	case kindLatest:
		p, _ = latestPath(kitModule)
	case kindInfo:
		p, _ = infoPath(kitModule, v)
	case kindMod:
		p, _ = ModPath(kitModule, v)
	case kindZip:
		p, _ = ZipPath(kitModule, v)
	}
	return p
}

// kitInfo is a version's .info as a module proxy answers it.
func kitInfo(v string) []byte { return []byte(`{"Version":"` + v + `","Time":"2026-12-01T10:00:00Z"}`) }

// kitRemote is the fake upstream over the versions, the newest last: the list names them, @latest the newest, and each has its .info,
// .mod and zip.
func kitRemote(versions ...string) *formattest.MemRemote {
	m := &formattest.MemRemote{Docs: map[string][]byte{}, Artifacts: map[string][]byte{}}
	list := ""
	for _, v := range versions {
		list += v + "\n"
		m.Docs[kitPath(kindInfo, v)] = kitInfo(v)
		m.Artifacts[kitPath(kindMod, v)] = []byte("module " + kitModule + "\n\ngo 1.24\n")
		m.Artifacts[kitPath(kindZip, v)] = moduleZip(kitModule, v, v, nil)
	}
	m.Docs[kitPath(kindList, "")] = []byte(list)
	if len(versions) > 0 {
		m.Docs[kitPath(kindLatest, "")] = kitInfo(versions[len(versions)-1])
	}
	return m
}

// holdRefused stores what the remote holds of the refused version once its zip was cached: the version's row.
func holdRefused(h *formattest.Host) error {
	ctx := context.Background()
	return h.Write(ctx, nil, func(_ formats.Tx, w formats.PackageWriter) error {
		pkg, _, err := w.EnsureLocked(ctx, h.Ref(), kitModule, kitModule)
		if err != nil {
			return err
		}
		_, err = w.InsertVersion(ctx, pkg, formats.NewVersion{Version: kitRefused, DisplayVersion: kitRefused})
		return err
	})
}

// remoteConformance adds the class remote's fixtures to the kit's: check 4 (Rewrite is the identity), 22 (the lookup over the list),
// 23 and 24 (the delivery rules and the held version over the list and @latest) and 28 (the version plan: a version's .mod and zip).
func remoteConformance(fx *formattest.Fixture) {
	up := kitRemote(kitKept, kitRefused)
	fx.Remote = &formattest.RemoteFixture{
		Upstream: "https://proxy.kit.test",
		Docs: []formattest.RemoteDoc{
			{Name: "a module's list", Path: kitPath(kindList, ""), Body: up.Docs[kitPath(kindList, "")]},
			{Name: "a module's @latest", Path: kitPath(kindLatest, ""), Body: up.Docs[kitPath(kindLatest, "")]},
			{Name: "a version's .info", Path: kitPath(kindInfo, kitKept), Body: up.Docs[kitPath(kindInfo, kitKept)]},
		},
		Identity: "the module proxy protocol's documents name versions and times, never an address: a remote serves them as the upstream sent them",
	}
	fx.Catalogue = &formattest.CatalogueFixture{Cases: []formattest.CatalogueCase{{
		Name: "a module proxy", Base: kitUpstream, Limit: 1, Package: kitModule, Absent: "git.example.com/acme/absent", Malformed: "cobra",
		// Three versions: the list is past the kit's bound of 16 bytes.
		Documents: map[string][]byte{kitPath(kindList, ""): []byte("v1.0.0\n" + kitKept + "\n" + kitRefused + "\n")},
	}}}
	fx.Delivery = &formattest.DeliveryFixture{
		Remote:   func() *formattest.MemRemote { return kitRemote(kitKept, kitRefused) },
		Upstream: kitUpstream,
		Package:  kitModule, Refused: kitRefused, Kept: kitKept,
		Documents:    []string{kitPath(kindList, ""), kitPath(kindLatest, "")},
		Artifact:     kitPath(kindZip, kitRefused),
		KeptArtifact: kitPath(kindZip, kitKept),
		Queries:      []string{kitPath(kindInfo, "main")},
		Held: &formattest.HeldFixture{
			Dropped: func() *formattest.MemRemote { return kitRemote(kitKept) },
			Hold:    holdRefused,
			Lists:   []string{kitPath(kindList, "")},
		},
	}
	fx.Download = []string{kitPath(kindMod, kitRefused)}
	// Check 28 (R-REPO-041, R-CUR-034): the kit's remote names no checksum database, so no digest binds the version's files: the h1: hash
	// a fill records is the first fetch's, and a .mod of other bytes that is still a go.mod of the module is stored. The kit's other bytes
	// of the zip break its own CRC and are refused for that, as no zip Go reads (upstream_invalid), not by a hash: a well-formed zip of
	// other content would be stored under the same gap.
	gap := "a remote without checksumDatabase checks the h1: hash against nothing but what it stored before (H-3386)"
	fx.Unchecked = map[string]string{kitPath(kindMod, kitRefused): gap, kitPath(kindZip, kitRefused): gap}
	// The checksum database's relay (R-GO-014) is a remote's alone: a remote that names a database relays it, the kit's own names none.
	relay := &formattest.ContentRemote{
		URL: kitUpstream, Document: map[string]any{"go": map[string]any{"checksumDatabase": "sum.golang.org"}},
		Upstream: func() *formattest.MemRemote {
			return &formattest.MemRemote{Queries: func(context.Context, *formats.Request, formats.Query) (*formats.QueryResult, error) {
				return &formats.QueryResult{ContentType: "text/plain; charset=utf-8", Body: []byte("go.sum database tree\n1\nAAAA\n")}, nil
			}}
		},
	}
	fx.Content = append(fx.Content,
		formattest.ContentCase{Name: "the checksum database's latest tree head", Path: "sumdb/sum.golang.org/latest", Remote: relay},
		formattest.ContentCase{Name: "the checksum database's support", Path: "sumdb/sum.golang.org/supported", Remote: relay},
		// 403, not 404: a 404 would send the go command to the database itself (Q-GO-44).
		formattest.ContentCase{
			Name: "the checksum database of a remote that relays none", Path: "sumdb/sum.golang.org/supported", Status: http.StatusForbidden,
			Remote: &formattest.ContentRemote{URL: kitUpstream, Upstream: func() *formattest.MemRemote { return &formattest.MemRemote{} }},
		},
	)
}

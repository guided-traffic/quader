package helm

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/helm/chart"
	"github.com/guided-traffic/quader/internal/formats/helm/names"
	"github.com/guided-traffic/quader/internal/formats/helm/rows"
)

// The kit's remote of the class remote (R-HELM-013): an upstream index of two charts, podinfo with the versions the delivery checks keep
// and refuse and redis beside it, and the archives it names, a few hundred bytes each. The kit's fake upstream runs no fill, so a seed
// fills the index the host's upstream holds (FillUpstream) and binds the format to the host for the catalogue.

const (
	kitUpstream = "https://charts.kit.test/"
	kitChart    = "podinfo"
	kitKept     = "1.2.0"
	kitRefused  = "1.9.7"
	kitOther    = "redis"
)

// upstreamEntry is one version of the kit's upstream index.
type upstreamEntry struct {
	name, version string
	archive       []byte
}

// upstreamIndex writes an upstream index of the entries as a chart repository serves it: relative URLs, each with its digest.
func upstreamIndex(es ...upstreamEntry) []byte {
	var b strings.Builder
	b.WriteString("apiVersion: v1\nentries:\n")
	prev := ""
	for _, e := range es {
		if e.name != prev {
			b.WriteString("  " + e.name + ":\n")
			prev = e.name
		}
		sum := sha256.Sum256(e.archive)
		b.WriteString("  - apiVersion: v2\n    name: " + e.name + "\n    version: " + e.version + "\n    description: A chart of the kit\n" +
			"    created: \"2026-12-01T10:00:00Z\"\n    digest: " + hex.EncodeToString(sum[:]) + "\n    urls:\n    - " +
			chart.ArchiveName(e.name, e.version) + "\n")
	}
	b.WriteString("generated: \"2026-12-01T10:00:00Z\"\n")
	return []byte(b.String())
}

// kitEntries are the versions of the kit's upstream.
func kitEntries() []upstreamEntry {
	return []upstreamEntry{
		{kitChart, kitRefused, chartOf(kitChart, kitRefused, "refused")},
		{kitChart, kitKept, chartOf(kitChart, kitKept, "kept")},
		{kitOther, "0.1.0", chartOf(kitOther, "0.1.0", "other")},
	}
}

// kitRemote is the fake upstream over the entries: the index and the archives by canonical path.
func kitRemote(es []upstreamEntry) *formattest.MemRemote {
	m := &formattest.MemRemote{Docs: map[string][]byte{fileIndex: upstreamIndex(es...)}, Artifacts: map[string][]byte{}}
	for _, e := range es {
		m.Artifacts[ArchivePath(e.name, e.version)] = e.archive
	}
	return m
}

// fillAndBind is the seed of a remote host: the index its upstream holds filled into its rows, and the format bound to it.
func fillAndBind(h *formattest.Host) error {
	if err := h.FillUpstream(context.Background(), fileIndex); err != nil {
		return err
	}
	h.Format().(*Format).Bind(h, nil, nil)
	return nil
}

// fillIndex fills an index into the rows of h as the engine's fill does, with no upstream: the catalogue's seed.
func fillIndex(h *formattest.Host, doc []byte) error {
	ctx := context.Background()
	ra := h.Format().Remote()
	base, _ := url.Parse(kitUpstream)
	prep, err := ra.PrepareFill(ctx, formats.RemoteContext{Repo: h.Repo(), Upstream: base, Data: h.FormatData(ID)}, remoteIndexPath(), "",
		bytes.NewReader(doc), int64(len(doc)))
	if err != nil {
		return err
	}
	_, err = ra.OnFill(ctx, nil, formats.FillEvent{
		Repo: h.Ref(), Path: remoteIndexPath(), Prepared: prep, FetchedAt: time.Now(), Data: h.FormatData(ID),
	})
	return err
}

// hold stores the row of a version the remote holds, as the fill of its archive writes it (remote_fill.go).
func hold(h *formattest.Host, name, ver string, archive []byte) error {
	facts, err := json.Marshal(&chart.Metadata{APIVersion: chart.APIVersionV2, Name: name, Version: ver})
	if err != nil {
		return err
	}
	return twinOf(h).PutVersion(context.Background(), nil, rows.Version{
		RepoID: 1, Name: name, Folded: names.Fold(name), Version: canonical(ver), Display: ver, SHA256: sha256.Sum256(archive),
		Size: int64(len(archive)), Chart: facts, State: rows.StateLive, UploadedAt: time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC),
	})
}

// remoteConformance adds the class remote's fixtures to the kit's: check 4 (Rewrite is the identity: the stored index is never served),
// 22 (the catalogue over the rows), 23 and 24 (the delivery rules and the held version over the index, a listing of the whole
// repository) and 28 (the version plan).
func remoteConformance(fx *formattest.Fixture) {
	es := kitEntries()
	doc := upstreamIndex(es...)
	fx.Remote = &formattest.RemoteFixture{
		Upstream: strings.TrimSuffix(kitUpstream, "/"),
		Docs:     []formattest.RemoteDoc{{Name: "an upstream index", Path: fileIndex, Body: doc}},
		Identity: "the stored upstream index is never served: Quader's index of a remote is rendered from the rows its fill wrote (Q-HELM-13)",
	}
	fx.Catalogue = &formattest.CatalogueFixture{Cases: []formattest.CatalogueCase{{
		Name: "a chart repository", Base: kitUpstream, Limit: 1, Search: "kit", Package: kitChart, Absent: "absent-chart",
		Documents: map[string][]byte{fileIndex: doc},
		Seed: func(h *formattest.Host) error {
			if err := fillIndex(h, doc); err != nil {
				return err
			}
			h.Format().(*Format).Bind(h, nil, nil)
			return nil
		},
	}}}
	fx.Delivery = &formattest.DeliveryFixture{
		Remote:   func() *formattest.MemRemote { return kitRemote(es) },
		Upstream: kitUpstream,
		Package:  kitChart, Refused: kitRefused, Kept: kitKept,
		Listings:     []string{fileIndex},
		Artifact:     ArchivePath(kitChart, kitRefused),
		KeptArtifact: ArchivePath(kitChart, kitKept),
		Seed:         fillAndBind,
		Held: &formattest.HeldFixture{
			Dropped: func() *formattest.MemRemote { return kitRemote(es[1:]) },
			Hold:    func(h *formattest.Host) error { return hold(h, kitChart, kitRefused, es[0].archive) },
			Lists:   []string{fileIndex},
		},
	}
	fx.UnsentProbes = nil
}

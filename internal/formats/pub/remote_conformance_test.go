package pub

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/pub/pubtest"
	"github.com/guided-traffic/quader/internal/formats/pub/pubver"
	"github.com/guided-traffic/quader/internal/formats/pub/rows"
)

// The kit's upstream of the class remote (R-PUB-014 to R-PUB-016): a hosted pub repository that holds one package with the version the
// delivery checks keep and the one they refuse, its listing in pub.dev's form with the archives below api/archives/ on its own host, and
// each version's archive of a few hundred bytes. Archives on a second host are the integration tier's (test/integration/pubremote).

const (
	kitUpstream = "https://pub.kit.test/"
	kitPackage  = "kit_core"
	kitKept     = "1.2.0"
	kitRefused  = "1.9.7"
)

// kitSpec is a version of the kit's package.
func kitSpec(v string) pubtest.Spec { return pubtest.Spec{Name: kitPackage, Version: v} }

// kitArchive is the archive of a version of the kit's package.
func kitArchive(v string) []byte { return pubtest.Archive(kitSpec(v)) }

// kitEntry is the upstream's object of a version: pub.dev's members, the archive on api/archives/ of the upstream's host.
func kitEntry(v string) string {
	return `{"version":"` + v + `","retracted":false,"archive_url":"` + kitUpstream + `api/archives/` + kitPackage + `-` + v + `.tar.gz",` +
		`"archive_sha256":"` + pubtest.SHA256(kitArchive(v)) + `","pubspec":` + pubtest.JSON(kitSpec(v)) +
		`,"published":"2026-12-01T10:00:00.000Z"}`
}

// kitListing is the upstream's listing of the versions, in the order given, with pub.dev's latest and an advisoriesUpdated the remote
// drops.
func kitListing(versions ...string) []byte {
	entries := make([]string, len(versions))
	for i, v := range versions {
		entries[i] = kitEntry(v)
	}
	return []byte(`{"name":"` + kitPackage + `","latest":` + entries[len(entries)-1] + `,"versions":[` + strings.Join(entries, ",") +
		`],"advisoriesUpdated":"2026-12-01T00:00:00.000Z"}`)
}

// kitRemote is the fake upstream: the listing of the versions given, and the archives of the versions the delivery checks keep and refuse.
func kitRemote(versions ...string) *formattest.MemRemote {
	m := &formattest.MemRemote{Docs: map[string][]byte{listingPath(kitPackage): kitListing(versions...)}, Artifacts: map[string][]byte{}}
	for _, v := range []string{kitKept, kitRefused} {
		m.Artifacts[archivePath(kitPackage, v)] = kitArchive(v)
	}
	return m
}

// storedListing stores the upstream's listing in the twin as the engine stores what it fetched, which an archive's fill reads its version's
// time and retraction from (commitFill).
func storedKitListing(m *formattest.MemRemote) func(h *formattest.Host) error {
	return func(h *formattest.Host) error {
		tw, ok := h.FormatData(ID).(*twin)
		if !ok {
			return errors.New("the host's data port is no twin")
		}
		tw.storeListing(h.Ref().ID, listingPath(kitPackage), m.Docs[listingPath(kitPackage)])
		return nil
	}
}

// holdRefused stores what the remote holds of the refused version once its archive was cached: the version and its row.
func holdRefused(h *formattest.Host) error {
	ctx := context.Background()
	return h.Write(ctx, nil, func(tx formats.Tx, w formats.PackageWriter) error {
		pkg, _, err := w.EnsureLocked(ctx, h.Ref(), kitPackage, kitPackage)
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
		if _, err := st.LockPackage(ctx, tx, h.Ref().ID, kitPackage, kitPackage); err != nil {
			return err
		}
		return st.PutVersion(ctx, tx, heldRow(h.Ref().ID, kitRefused))
	})
}

// heldRow is the row a remote's fill writes for a version of the kit's package.
func heldRow(repoID int64, v string) rows.Version {
	pv, _ := pubver.Parse(v)
	archive := kitArchive(v)
	return rows.Version{
		RepoID: repoID, Fold: kitPackage, Name: kitPackage, Version: v, Canonical: pv.Canonical(), SortKey: pubver.Key(v),
		SHA256: sha256.Sum256(archive), Size: int64(len(archive)), Pubspec: []byte(pubtest.JSON(kitSpec(v))), State: rows.StateLive,
		PublishedAt: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC),
	}
}

// kitSearchAnswer is pub.dev's answer of api/search [V-live] for the kit's text: three names, the kit's package among them, and no next.
const kitSearchAnswer = `{"packages":[{"package":"kit_extra"},{"package":"kit_core"},{"package":"kit_more"}]}`

// catalogueFixture is check 22's: the lookup over the listing, once with a search through api/search, the search of a text the page
// names three packages of taking three pages of one, and once against an upstream whose api/search answers 404, which offers no search
// (R-PUB-017, Q-PUB-23).
func catalogueFixture() *formattest.CatalogueFixture {
	lookup := formattest.CatalogueCase{
		Base: kitUpstream, Limit: 1, Documents: map[string][]byte{listingPath(kitPackage): kitListing("1.0.0", kitKept, kitRefused)},
		Package: kitPackage, Absent: "kit_absent", Malformed: "kit core", Search: "kit",
	}
	searching, absent := lookup, lookup
	searching.Name = "a hosted pub repository with a search"
	searching.Answers = map[string]formattest.CannedAnswer{
		kitUpstream + pathSearch + "?q=kit": {Body: []byte(kitSearchAnswer), Header: http.Header{"Content-Type": {"application/json"}}},
	}
	absent.Name, absent.ExpectSearchUnavailable = "a hosted pub repository whose api/search answers 404", true
	return &formattest.CatalogueFixture{Cases: []formattest.CatalogueCase{searching, absent}}
}

// remoteConformance adds the class remote's fixtures to the kit's: check 4 (the rewrite of a listing's archive_url), 22 (the lookup over
// the listing and the search through api/search), 23 and 24 (the delivery rules and the held version over the listing) and 28 (the
// version plan: a version's archive, by a download ahead and by a mirror pass).
func remoteConformance(fx *formattest.Fixture) {
	up := kitRemote(kitKept, kitRefused)
	listing := listingPath(kitPackage)
	fx.Remote = &formattest.RemoteFixture{
		Upstream:      strings.TrimSuffix(kitUpstream, "/"),
		Docs:          []formattest.RemoteDoc{{Name: "a package's listing", Path: listing, Body: up.Docs[listing]}},
		DownloadLinks: archiveURLs,
	}
	fx.Catalogue = catalogueFixture()
	fx.Delivery = &formattest.DeliveryFixture{
		Remote:   func() *formattest.MemRemote { return kitRemote(kitKept, kitRefused) },
		Upstream: kitUpstream,
		Package:  kitPackage, Refused: kitRefused, Kept: kitKept,
		Documents:    []string{listing},
		Seed:         storedKitListing(up),
		Artifact:     archivePath(kitPackage, kitRefused),
		KeptArtifact: archivePath(kitPackage, kitKept),
		Held: &formattest.HeldFixture{
			Dropped: func() *formattest.MemRemote { return kitRemote(kitKept) },
			Hold:    holdRefused,
			Lists:   []string{listing},
		},
	}
	fx.Probes = []string{archivePath(kitPackage, kitRefused)}
	remote := &formattest.ContentRemote{URL: kitUpstream, Upstream: func() *formattest.MemRemote { return kitRemote(kitKept, kitRefused) }}
	fx.Content = append(fx.Content,
		formattest.ContentCase{Name: "a remote's listing", Path: listing, Remote: remote},
		formattest.ContentCase{Name: "a remote's listing, HEAD", Method: http.MethodHead, Path: listing, Remote: remote},
		formattest.ContentCase{Name: "a remote's version document", Path: listing + "/versions/" + kitKept, Remote: remote},
		formattest.ContentCase{
			Name: "a remote's version document its listing does not name", Path: listing + "/versions/9.9.9", Remote: remote,
			Status: http.StatusNotFound,
		},
		formattest.ContentCase{
			Name: "a remote's archive its listing does not name", Path: archivePath(kitPackage, "9.9.9"), Seed: storedKitListing(up),
			Remote: remote, Status: http.StatusNotFound,
		},
	)
}

// archiveURLs are the archive_url members of a listing, rewritten or not: latest's and every version's.
func archiveURLs(doc []byte) []string {
	type entry struct {
		ArchiveURL string `json:"archive_url"`
	}
	var in struct {
		Latest   *entry  `json:"latest"`
		Versions []entry `json:"versions"`
	}
	if err := json.Unmarshal(doc, &in); err != nil {
		return nil
	}
	var out []string
	if in.Latest != nil && in.Latest.ArchiveURL != "" {
		out = append(out, in.Latest.ArchiveURL)
	}
	for _, e := range in.Versions {
		if e.ArchiveURL != "" {
			out = append(out, e.ArchiveURL)
		}
	}
	return out
}

// The twin's part of a remote: the listings the engine stored, and what a listing mirrors into the rows.

func listingKey(repoID int64, path string) string { return strconv.FormatInt(repoID, 10) + " " + path }

// storeListing stores a listing as the engine stores what it fetched.
func (t *twin) storeListing(repoID int64, path string, doc []byte) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.listings == nil {
		t.listings = map[string][]byte{}
	}
	t.listings[listingKey(repoID, path)] = append([]byte(nil), doc...)
}

func (t *twin) StoredListing(ctx context.Context, repoID int64, path string, limit int64) ([]byte, [32]byte, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return formattest.StoredDocument(ctx, t.listings[listingKey(repoID, path)], limit)
}

func (t *twin) ListingDigest(_ context.Context, _ formats.Tx, repoID int64, path string) ([32]byte, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return formattest.StoredDigest(t.listings[listingKey(repoID, path)]), nil
}

func (t *twin) MirrorListing(_ context.Context, _ formats.Tx, repoID int64, fold, name string, l rows.Listed) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	i := t.pkg(repoID, fold)
	if i < 0 || t.packages[i].Name != name {
		return nil
	}
	t.packages[i].Discontinued, t.packages[i].ReplacedBy = l.Discontinued, ""
	if l.Discontinued {
		t.packages[i].ReplacedBy = l.ReplacedBy
	}
	for j, v := range t.versions {
		if v.RepoID == repoID && v.Fold == fold && v.State == rows.StateLive && slices.Contains(l.Versions, v.Version) {
			t.versions[j].Retracted = slices.Contains(l.Retracted, v.Version)
		}
	}
	return nil
}

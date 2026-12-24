package rubygems

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemtest"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemver"
	"github.com/guided-traffic/quader/internal/formats/rubygems/index"
	"github.com/guided-traffic/quader/internal/formats/rubygems/names"
	"github.com/guided-traffic/quader/internal/formats/rubygems/rows"
)

// The kit's upstream of the class remote (R-GEMS-015 to R-GEMS-017): a gem source on a host of its own (index.rubygems.org's mapping is
// the unit test's, TestR_GEMS_015_*) that holds one gem with the version the delivery checks keep and the one they refuse, its info file,
// versions and names, each version's .gem of a few hundred bytes and its .rz.

const (
	kitUpstream = "https://gems.kit.test/"
	kitGem      = "kitcore"
	kitKept     = "1.2.0"
	kitRefused  = "1.9.7"
)

// kitSpec is the specification of a version of the kit's gem.
func kitSpec(v string) gemtest.Spec { return gemtest.Spec{Name: kitGem, Version: v} }

// kitLine is the upstream's info line of a version: no dependency, the .gem's checksum and a publish time.
func kitLine(v string) string {
	sum := sha256.Sum256(gemtest.Gem(kitSpec(v)))
	return v + " |checksum:" + hex.EncodeToString(sum[:]) + ",created_at:2026-12-01T10:00:00Z"
}

// kitInfo is the upstream's info file of the versions, in the order given.
func kitInfo(versions ...string) []byte {
	var b strings.Builder
	b.WriteString(index.Separator + "\n")
	for _, v := range versions {
		b.WriteString(kitLine(v) + "\n")
	}
	return []byte(b.String())
}

// kitRZ stands for a version's .rz: the kit reads none, the client does.
func kitRZ(v string) []byte { return []byte("rz of " + kitGem + " " + v) }

// kitRemote is the fake upstream: the gem's info file over the versions given, versions and names, and every version's .gem and .rz.
func kitRemote(versions ...string) *formattest.MemRemote {
	info := kitInfo(versions...)
	m := &formattest.MemRemote{
		Docs: map[string][]byte{
			names.InfoPath(kitGem): info,
			pathVersions:           []byte("created_at: 2026-12-01T00:00:00Z\n---\n" + kitGem + " " + strings.Join(versions, ",") + " " + index.MD5(info) + "\n"),
			pathNames:              []byte("---\n" + kitGem + "\n"),
		},
		Artifacts: map[string][]byte{},
	}
	for _, v := range []string{kitKept, kitRefused} {
		m.Artifacts[gemtest.Path(kitSpec(v))] = gemtest.Gem(kitSpec(v))
		m.Artifacts[names.SpecPath(names.Full{Name: kitGem, Version: gemver.MustParse(v)})] = kitRZ(v)
	}
	return m
}

// storedInfo stores the upstream's info file in the twin as the engine stores what it fetched, which a .gem's fill reads its line from
// (commitFill).
func storedInfo(m *formattest.MemRemote) func(h *formattest.Host) error {
	return func(h *formattest.Host) error {
		tw, ok := h.FormatData(ID).(*twin)
		if !ok {
			return errors.New("the host's data port is no twin")
		}
		tw.storeDocument(h.Ref().ID, names.InfoPath(kitGem), m.Docs[names.InfoPath(kitGem)])
		return nil
	}
}

// holdRefused stores what the remote holds of the refused version once its .gem was cached: the version and the file's row with its line.
func holdRefused(h *formattest.Host) error {
	ctx := context.Background()
	gem := gemtest.Gem(kitSpec(kitRefused))
	return h.Write(ctx, nil, func(tx formats.Tx, w formats.PackageWriter) error {
		pkg, _, err := w.EnsureLocked(ctx, h.Ref(), kitGem, kitGem)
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
		if _, err := st.LockGem(ctx, tx, h.Ref().ID, kitGem, kitGem); err != nil {
			return err
		}
		return st.PutFile(ctx, tx, rows.File{
			RepoID: h.Ref().ID, Fold: kitGem, Name: kitGem, Version: kitRefused, Platform: rows.Ruby, OriginalPlatform: rows.Ruby,
			SHA256: sha256.Sum256(gem), Size: int64(len(gem)), Spec: []byte(`{}`), Line: kitLine(kitRefused), State: rows.StateLive,
		})
	})
}

// kitSearchAnswer is the kit source's search API's first page for "kit" in rubygems.org's shape [V-live]: three gems, one of them the kit's,
// and a name that is no gem name, which the search leaves out (R-GEMS-018).
const kitSearchAnswer = `[{"name":"kit-tools","info":"Tools of the kit.","version":"0.3.0","downloads":1200},` +
	`{"name":"kitcore","info":"The kit's core.","version":"1.9.7","downloads":56000},` +
	`{"name":".hidden","info":"No gem name.","version":"1.0.0","downloads":1},` +
	`{"name":"Kit_Extra","info":"","version":"2.0.0.rc1","downloads":0}]`

// catalogueFixture is check 22's cases (R-GEMS-018): a source whose search API answers, whose gems the lookup reads by their info file,
// and one whose search API answers 404, which the engine turns off.
func catalogueFixture() *formattest.CatalogueFixture {
	lookup := formattest.CatalogueCase{
		Base: kitUpstream, Limit: 1, Documents: map[string][]byte{names.InfoPath(kitGem): kitInfo("1.0.0", kitKept, kitRefused)},
		Package: kitGem, Absent: "kitabsent", Malformed: "kit core", Search: "kit",
	}
	searching, absent := lookup, lookup
	searching.Name = "a gem source with a search"
	searching.Answers = map[string]formattest.CannedAnswer{
		kitUpstream + pathSearch + "?page=1&query=kit": {Body: []byte(kitSearchAnswer), Header: http.Header{"Content-Type": {"application/json"}}},
	}
	absent.Name, absent.ExpectSearchUnavailable = "a gem source whose search answers 404", true
	return &formattest.CatalogueFixture{Cases: []formattest.CatalogueCase{searching, absent}}
}

// remoteConformance adds the class remote's fixtures to the kit's: check 4 (the documents pass as they came), 22 (the lookup over the
// info file), 23 and 24 (the delivery rules and the held version over the info file) and 28 (the version plan: a version's .gem and .rz).
func remoteConformance(fx *formattest.Fixture) {
	up := kitRemote(kitKept, kitRefused)
	info := names.InfoPath(kitGem)
	fx.Remote = &formattest.RemoteFixture{
		Upstream: strings.TrimSuffix(kitUpstream, "/"),
		Docs: []formattest.RemoteDoc{
			{Name: "a gem's info file", Path: info, Body: up.Docs[info]},
			{Name: "versions", Path: pathVersions, Body: up.Docs[pathVersions]},
		},
		Identity: "every path of the compact index is relative to the source, so a document names no address of the upstream and is " +
			"served as it came (formats/rubygems.md R-GEMS-015)",
	}
	fx.Catalogue = catalogueFixture()
	fx.Delivery = &formattest.DeliveryFixture{
		Remote:   func() *formattest.MemRemote { return kitRemote(kitKept, kitRefused) },
		Upstream: kitUpstream,
		Package:  kitGem, Refused: kitRefused, Kept: kitKept,
		Documents:    []string{info},
		Seed:         storedInfo(up),
		Artifact:     gemtest.Path(kitSpec(kitRefused)),
		KeptArtifact: gemtest.Path(kitSpec(kitKept)),
		Held: &formattest.HeldFixture{
			Dropped: func() *formattest.MemRemote { return kitRemote(kitKept) },
			Hold:    holdRefused,
			Lists:   []string{info},
		},
	}
	fx.Probes = []string{gemtest.Path(kitSpec(kitRefused))}
	remote := &formattest.ContentRemote{URL: kitUpstream, Upstream: func() *formattest.MemRemote { return kitRemote(kitKept, kitRefused) }}
	fx.Content = append(fx.Content,
		formattest.ContentCase{Name: "a remote's versions", Path: pathVersions, Remote: remote},
		formattest.ContentCase{Name: "a remote's versions, HEAD", Method: http.MethodHead, Path: pathVersions, Remote: remote},
		formattest.ContentCase{Name: "a remote's names", Path: pathNames, Remote: remote},
		formattest.ContentCase{Name: "a remote's info file", Path: info, Remote: remote},
		formattest.ContentCase{Name: "a remote's info file, HEAD", Method: http.MethodHead, Path: info, Remote: remote},
		formattest.ContentCase{
			Name: "a remote's .gem its info file does not list", Path: gemtest.Path(kitSpec("9.9.9")), Remote: remote, Status: http.StatusNotFound,
		},
	)
}

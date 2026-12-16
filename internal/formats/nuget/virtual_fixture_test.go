package nuget

import (
	"encoding/json"
	"fmt"
	"slices"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/nuget/merge"
)

// mergeFixture is the fixture of check 5 (R-ARCH-010): member documents of the registration
// entries, a local member in the form of the merge and a remote one as an upstream's inlined
// index, and the reading back of the member each merged entry came from.
func mergeFixture() *formattest.MergeFixture {
	const path = "acme.widgets/.registration/index.json"
	const request = "v3/registration-semver2/acme.widgets/index.json" // the protocol path a client requests the merge at
	local := func(key string, vs ...string) []byte {
		entries := make([]merge.Entry, len(vs))
		for i, v := range vs {
			entries[i] = entryOf(registrationVersion("Acme.Widgets", v, true, `{"description":"`+key+`"}`))
		}
		b, err := merge.Encode(entries)
		if err != nil {
			panic(err)
		}
		return b
	}
	flat := func(vs ...string) []byte {
		b, err := merge.EncodeFlat(vs)
		if err != nil {
			panic(err)
		}
		return b
	}
	return &formattest.MergeFixture{
		Cases: []formattest.MergeCase{
			{
				Name: "a local member and a remote member that share a version", Path: path, Request: request,
				Parts: []formats.MemberDocument{
					{Member: formats.RepoRef{Name: qr("local")}, Tier: formats.TierLocal, Position: 0, Doc: local("local", "1.0.0")},
					remotePart("remote", 1, "", "1.0.0", "1.5.0", "2.0.0"),
				},
				Sources: []string{"it/local", "it/remote"},
				// Check 35: the registration index of every hive and its page, made from the one merge, with 1.5.0 hidden: a page's
				// address names its bounds, so the hidden version is none of them. The version list is a merge of its own, of the
				// members' version lists: the next case.
				Hidden: "1.5.0",
				Documents: []string{
					"v3/registration/acme.widgets/index.json", "v3/registration-gz/acme.widgets/index.json",
					"v3/registration-semver2/acme.widgets/page/1.0.0/2.0.0.json",
				},
			},
			{
				Name: "the version lists of a local member and a remote member", Path: PackageDocumentPath("acme.widgets"),
				Request: "v3/flatcontainer/acme.widgets/index.json",
				Parts: []formats.MemberDocument{
					{Member: formats.RepoRef{Name: qr("local")}, Tier: formats.TierLocal, Position: 0, Doc: flat("1.0.0")},
					{Member: formats.RepoRef{Name: qr("remote")}, Tier: formats.TierRemote, Position: 1, Doc: []byte(`{"versions":["1.0.0","2.0.0"]}`)},
				},
				Sources: []string{"it/local", "it/remote"},
				Hidden:  "2.0.0", // check 35: the flat container's version list
			},
			{
				Name: "a remote member with a cached package before one without, local last", Path: path, Request: request,
				Parts: []formats.MemberDocument{
					remotePart("first", 0, "", "1.0.0", "2.0.0"),
					{Member: formats.RepoRef{Name: qr("second")}, Tier: formats.TierRemoteCached, Position: 1, Doc: remotePart("second", 1, "", "1.0.0").Doc},
					{Member: formats.RepoRef{Name: qr("third")}, Tier: formats.TierLocal, Position: 2, Doc: local("third", "2.0.0")},
				},
				Sources: []string{"it/first", "it/second", "it/third"},
			},
		},
		Versions: func(doc []byte) []string {
			var d struct {
				Versions []string `json:"versions"`
				Entries  []struct {
					V string `json:"v"`
				} `json:"entries"`
				Items []struct {
					Items []struct {
						CatalogEntry struct {
							Version string `json:"version"`
						} `json:"catalogEntry"`
					} `json:"items"`
				} `json:"items"`
			}
			if err := json.Unmarshal(doc, &d); err != nil {
				return nil
			}
			out := slices.Clone(d.Versions)
			for _, e := range d.Entries {
				out = append(out, e.V)
			}
			for _, p := range d.Items {
				for _, l := range p.Items {
					out = append(out, l.CatalogEntry.Version)
				}
			}
			return out
		},
		Hold: func(h *formattest.Host, member formats.RepoRef, versions []string) error {
			ds, ok := h.FormatData(ID).(*docStore)
			if !ok {
				return fmt.Errorf("the host's NuGet data port is %T, no twin", h.FormatData(ID))
			}
			holdVersions(ds.Store, member.ID, versions...)
			return nil
		},
		VersionSource: func(merged []byte, version string) string {
			es, err := merge.Decode(merged)
			if err != nil {
				return ""
			}
			for _, e := range es {
				if e.Version == version {
					return e.Source
				}
			}
			return ""
		},
	}
}

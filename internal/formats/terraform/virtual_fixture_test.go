package terraform

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
	"github.com/guided-traffic/quader/internal/formats/terraform/version"
	"github.com/guided-traffic/quader/internal/qname"
)

// fixtureMember is a member of the merge cases.
func fixtureMember(id int64, key string, class formats.Class) formats.RepoRef {
	return formats.RepoRef{ID: id, Name: qname.Repo{Project: "infra", Key: key}, Class: class, Format: ID}
}

// moduleList is a module's version list as a member answers it, each entry marked with the member it came from.
func moduleList(src string, vs ...string) []byte {
	es := make([]map[string]string, 0, len(vs))
	for _, v := range vs {
		es = append(es, map[string]string{"version": v, "src": src})
	}
	b, _ := json.Marshal(map[string]any{"modules": []any{map[string]any{"versions": es}}})
	return b
}

// providerList is a provider's version list as a member answers it, each entry marked with the member it came from.
func providerList(src string, vs ...string) []byte {
	es := make([]map[string]any, 0, len(vs))
	for _, v := range vs {
		es = append(es, map[string]any{
			"version": v, "protocols": []string{"5.0"}, "platforms": []any{map[string]string{"os": "linux", "arch": "amd64"}}, "src": src,
		})
	}
	b, _ := json.Marshal(map[string]any{"versions": es})
	return b
}

// fixtureEntries reads the entries of either list.
func fixtureEntries(doc []byte) []map[string]any {
	var d struct {
		Modules []struct {
			Versions []map[string]any `json:"versions"`
		} `json:"modules"`
		Versions []map[string]any `json:"versions"`
	}
	if json.Unmarshal(doc, &d) != nil {
		return nil
	}
	out := d.Versions
	for _, m := range d.Modules {
		out = append(out, m.Versions...)
	}
	return out
}

// mergeFixture is check 5's fixture (R-TF-020): a module's and a provider's version lists of two local members and a remote member
// between them, whose versions the local members partly hold too.
func mergeFixture() *formattest.MergeFixture {
	a, r, b := fixtureMember(11, "tf-a", formats.Local), fixtureMember(12, "tf-remote", formats.Remote), fixtureMember(13, "tf-b", formats.Local)
	parts := func(list func(string, ...string) []byte) []formats.MemberDocument {
		return []formats.MemberDocument{
			{Member: a, Tier: formats.TierLocal, Position: 0, Doc: list("tf-a", "1.1.0", "1.0.0")},
			{Member: r, Tier: formats.TierRemote, Position: 1, Doc: list("tf-remote", "2.0.0", "1.1.0")},
			{Member: b, Tier: formats.TierLocal, Position: 2, Doc: list("tf-b", "1.0.0", "0.9.0")},
		}
	}
	sources := []string{"tf-a", "tf-remote", "tf-b"}
	return &formattest.MergeFixture{
		Cases: []formattest.MergeCase{
			{
				Name: "a module's versions", Path: VersionsDocumentPath("acme/network/aws"), Request: "v1/modules/acme/network/aws/versions",
				Parts: parts(moduleList), Sources: sources,
			},
			{
				Name: "a provider's versions", Path: ProviderVersionsPath("acme/inventory"), Request: "v1/providers/acme/inventory/versions",
				Parts: parts(providerList), Sources: sources,
			},
		},
		Versions: func(doc []byte) []string {
			var out []string
			for _, e := range fixtureEntries(doc) {
				if v, ok := e["version"].(string); ok {
					out = append(out, v)
				}
			}
			return out
		},
		VersionSource: func(merged []byte, v string) string {
			for _, e := range fixtureEntries(merged) {
				if e["version"] == v {
					src, _ := e["src"].(string)
					return src
				}
			}
			return ""
		},
		// What a remote member holds is a row of the version with a stored file (R-TF-016).
		Hold: func(h *formattest.Host, member formats.RepoRef, versions []string) error {
			m, ok := h.FormatData(ID).(*memStore)
			if !ok {
				return fmt.Errorf("the host's Terraform data port is %T, no twin", h.FormatData(ID))
			}
			for _, name := range []string{"acme/network/aws", "acme/inventory"} {
				for _, v := range versions {
					if err := m.PutVersion(context.Background(), nil, rows.Version{
						RepoID: member.ID, Name: name, Version: v, SortKey: version.Key(v),
						Files: []rows.File{{Name: "terraform-provider-inventory_" + v + "_linux_amd64.zip"}},
					}); err != nil {
						return err
					}
				}
			}
			return nil
		},
	}
}

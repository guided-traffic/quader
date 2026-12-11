package providerdocs

import (
	"fmt"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
)

// TestR_TF_023_TheIndexGroupsByKindAndSubcategory: the overview first, then the kinds in the registry's grouping, each by subcategory
// (the pages without one first, then by name ignoring case), a page by the name a configuration writes. Microseconds.
func TestR_TF_023_TheIndexGroupsByKindAndSubcategory(t *testing.T) {
	entries := []rows.DocEntry{
		{Kind: rows.DocFunctions, Slug: "parse_id"},
		{Kind: rows.DocResources, Slug: "zone", Subcategory: "network"},
		{Kind: rows.DocResources, Slug: "item", Subcategory: ""},
		{Kind: rows.DocDataSources, Slug: "items", Subcategory: "Items"},
		{Kind: rows.DocResources, Slug: "inventory_shelf", Subcategory: "Items"},
		{Kind: rows.DocResources, Slug: "bin", Subcategory: "Items"},
		{Kind: rows.DocGuides, Slug: "upgrade", Title: "Upgrading to 1.0"},
		{Kind: rows.DocOverview, Slug: "index", Title: "Provider: Inventory"},
		{Kind: rows.DocResources, Slug: "router", Subcategory: "Network"},
	}
	var got []string
	for _, g := range Index(entries, "inventory") {
		var subs []string
		for _, s := range g.Subcategories {
			var names []string
			for _, e := range s.Entries {
				names = append(names, e.Name+"|"+e.Slug)
			}
			subs = append(subs, fmt.Sprintf("%q:%s", s.Name, strings.Join(names, ",")))
		}
		got = append(got, fmt.Sprintf("%s(%d) %s", g.Kind, g.Count, strings.Join(subs, " ")))
	}
	want := []string{
		`overview(1) "":|index`,
		`guides(1) "":|upgrade`,
		`resources(5) "":inventory_item|item "Items":inventory_bin|bin,inventory_shelf|inventory_shelf "Network":inventory_router|router "network":inventory_zone|zone`,
		`data-sources(1) "Items":inventory_items|items`,
		`functions(1) "":parse_id|parse_id`,
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("Index =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

package providerdocs

import (
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
)

// Group is the pages of one kind in the index of a set (R-TF-023), grouped by their subcategory as the public registries group them.
type Group struct {
	Kind string
	// Count is the number of the kind's pages.
	Count int
	// Subcategories are the groups of the kind: the pages without a subcategory first, then the subcategories by name, ignoring case.
	Subcategories []Subcategory
}

// Subcategory is the pages of one subcategory of a kind; Name is "" for the pages without one.
type Subcategory struct {
	Name    string
	Entries []Entry
}

// Entry is a page in the index: its name within its kind, its front matter's title, and the name a configuration writes it by (Name).
type Entry struct {
	Slug, Title, Name string
}

// Index groups the pages of a set for its index (R-TF-023): the kinds in the order of rows.DocKinds, each by subcategory, the pages of a
// subcategory by the name a reader looks for. providerType is the provider's type, the prefix of its resources' names.
func Index(entries []rows.DocEntry, providerType string) []Group {
	var out []Group
	for _, kind := range rows.DocKinds() {
		bySub := map[string][]Entry{}
		var subs []string
		n := 0
		for _, e := range entries {
			if e.Kind != kind {
				continue
			}
			if _, seen := bySub[e.Subcategory]; !seen {
				subs = append(subs, e.Subcategory)
			}
			bySub[e.Subcategory] = append(bySub[e.Subcategory], Entry{Slug: e.Slug, Title: e.Title, Name: Name(kind, e.Slug, providerType)})
			n++
		}
		if n == 0 {
			continue
		}
		slices.SortFunc(subs, func(a, b string) int {
			if (a == "") != (b == "") {
				if a == "" {
					return -1
				}
				return 1
			}
			if d := strings.Compare(strings.ToLower(a), strings.ToLower(b)); d != 0 {
				return d
			}
			return strings.Compare(a, b)
		})
		g := Group{Kind: kind, Count: n}
		for _, s := range subs {
			list := bySub[s]
			slices.SortStableFunc(list, func(a, b Entry) int { return strings.Compare(sortName(a), sortName(b)) })
			g.Subcategories = append(g.Subcategories, Subcategory{Name: s, Entries: list})
		}
		out = append(out, g)
	}
	return out
}

func sortName(e Entry) string {
	if e.Name != "" {
		return e.Name
	}
	if e.Title != "" {
		return strings.ToLower(e.Title)
	}
	return e.Slug
}

// Name is the name a configuration writes a page's subject by (R-TF-023): a resource, a data source, an ephemeral resource, a list
// resource or an action of the provider "inventory" named "item" is inventory_item, as the registries name it; a page whose name already
// carries the prefix keeps it. A function is called by its name; a guide and the overview have none ("").
func Name(kind, slug, providerType string) string {
	switch kind {
	case rows.DocResources, rows.DocDataSources, rows.DocEphemeralResources, rows.DocListResources, rows.DocActions:
		if providerType == "" || strings.HasPrefix(slug, providerType+"_") {
			return slug
		}
		return providerType + "_" + slug
	case rows.DocFunctions:
		return slug
	}
	return ""
}

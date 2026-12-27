package catalogue_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	dto "github.com/prometheus/client_model/go"

	"github.com/guided-traffic/quader/internal/bastion/catalogue"
	"github.com/guided-traffic/quader/internal/bastion/iface"
)

// gaugeOf reads a gauge.
func gaugeOf(t *testing.T, g interface{ Write(*dto.Metric) error }) float64 {
	t.Helper()
	var m dto.Metric
	if err := g.Write(&m); err != nil {
		t.Fatal(err)
	}
	return m.GetGauge().GetValue()
}

// indexed answers how many entries of each package of prefixes the sitemap's list names, by the package's name, and holds the search
// to it: it finds a package's entries when the list names some.
func (r *rig) indexed(prefixes ...string) map[string]int {
	r.t.Helper()
	all, err := r.cat.DocEntries()
	if err != nil {
		r.t.Fatal(err)
	}
	out := map[string]int{}
	for _, h := range all {
		out[h.Package]++
	}
	if !slices.IsSortedFunc(all, func(a, b catalogue.DocHit) int { return strings.Compare(a.Package, b.Package) }) {
		r.t.Error("the entries do not follow the order of the packages")
	}
	for _, prefix := range prefixes {
		p, err := r.cat.SearchDocs(catalogue.DocQuery{Q: prefix, Limit: 1})
		if err != nil || (len(p.Items) > 0) != (out["acme."+prefix] > 0) {
			r.t.Errorf("the search of %s finds %d, the entries hold %d: %v", prefix, len(p.Items), out["acme."+prefix], err)
		}
	}
	return out
}

// TestR_BAS_125_TheIndexStaysBelowItsBound: with more documentation than bastion.gui.docs_index_max_bytes the index keeps the packages
// with the smallest trees, a provider's names among them, whole and in the order of the packages, and leaves the largest out of the
// search and of the sitemap's entries: counted, and its own documents served as before. A round that changes no tree keeps the index;
// once the large tree is small the index holds every package. Four packages of one to 400 entries, 60 KiB; milliseconds.
func TestR_BAS_125_TheIndexStaysBelowItsBound(t *testing.T) {
	const bound = 32 << 10
	r := newRig(t)
	r.docsMax = bound
	r.restart(r.dir + "/bounded")
	r.main.SetPublic(public("acme/galaxy"))
	var pkgs []pkg
	for id, name := range map[string]string{"pkg_BIG": "acme.big", "pkg_MID": "acme.mid", "pkg_ONE": "acme.one", "pkg_TF": "acme/cloud"} {
		pkgs = append(pkgs, pkg{id: id, name: name, repo: "acme/galaxy", versions: []string{"1.0.0"}})
	}
	slices.SortFunc(pkgs, func(a, b pkg) int { return strings.Compare(a.id, b.id) })
	r.publish(pkgs...)
	tree := func(id, prefix string, n int) string {
		var rows [][4]string
		for i := range n {
			rows = append(rows, [4]string{"module", fmt.Sprintf("%s_%d", prefix, i), "Manages a thing", "manages thing host " + prefix})
		}
		path := vpath(id, "1.0.0", iface.CatalogueDocs)
		r.main.PutDocument(path, docTree(t, "acme/galaxy", rows...))
		return path
	}
	big := tree("pkg_BIG", "big", 400)
	tree("pkg_MID", "mid", 20)
	tree("pkg_ONE", "one", 1)
	r.main.PutDocument(vpath("pkg_TF", "1.0.0", iface.CatalogueProviderDocs), providerIndex(t, "acme/galaxy", []string{"cloud_instance"}, nil, nil))
	r.on(true, true)
	r.tick()

	gauges := func() [2]float64 {
		return [2]float64{gaugeOf(t, r.m.CatalogueDocsIndexBytes), gaugeOf(t, r.m.CatalogueDocsIndexLeftOut)}
	}
	if got := r.indexed("big", "mid", "one"); got["acme.big"] != 0 || got["acme.mid"] != 20 || got["acme.one"] != 1 {
		t.Errorf("the entries above the bound: %v", got)
	}
	if p, err := r.cat.Search(catalogue.Query{Q: "cloud_instance"}); err != nil || len(p.Items) != 1 || p.Items[0].Name != "acme/cloud" {
		t.Errorf("the provider by its resource: %+v %v", p, err)
	}
	cut := gauges()
	if cut[0] <= 0 || cut[0] > bound || cut[1] != 1 || gaugeOf(t, r.m.CatalogueDocsIndexMaxBytes) != bound {
		t.Errorf("the index holds %v bytes and left %v packages out", cut[0], cut[1])
	}
	if d, ok := r.doc(big); !ok || !strings.Contains(d, "big_399") {
		t.Error("the package left out lost its own documentation")
	}
	r.tick()
	if got := gauges(); got != cut {
		t.Errorf("a round that changed no tree: %v, was %v", got, cut)
	}

	tree("pkg_BIG", "big", 2)
	r.tick()
	if got := r.indexed("big", "mid", "one"); got["acme.big"] != 2 || got["acme.mid"] != 20 || gauges()[1] != 0 {
		t.Errorf("once every tree fits: %v, %v", got, gauges())
	}
	r.on(false, false)
	if got := gauges(); got != [2]float64{} {
		t.Errorf("the web interface off holds an index of %v", got)
	}
}

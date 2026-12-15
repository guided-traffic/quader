package terraformstub

import (
	"net/http"
	"strings"
)

// The documentation host (Config.DocsHost) answers as api.opentofu.org serves the OpenTofu Registry's documentation (formats/terraform.md
// R-TF-024): below /registry/docs/providers/<ns>/<type>/v<version>/ the index index.json, the overview index.md and one Markdown file per
// page in resources/, datasources/, functions/ and guides/. Every version of a provider has the same pages, each a few hundred bytes:
//
//	hashicorp/null  the overview, the resource "resource", the data source "data_source" and the guide "upgrade"
//	acme/tiny       the overview, the resource "item" and the guide "missing", which the index lists and the host answers 404 for
//
// Mode.DocsFail makes every page of a provider but its overview answer 500, Mode.DocsRefuse 403; Mode.DocsWithheld answers its index as
// one of a provider whose source has no OSI-approved licence.

// docPage is one page of a provider's documentation in the stub's corpus.
type docPage struct {
	// dir is the folder below the version ("" for the overview); name the page's name.
	dir, name   string
	title, sub  string
	description string
	// absent pages are listed by the index and answered 404.
	absent bool
}

// docsCorpus is the documentation of each provider of the default corpus.
func docsCorpus(provider string) []docPage {
	switch provider {
	case "hashicorp/null":
		return []docPage{
			{name: "index", title: "Provider: Null", description: "The null provider provides no-op constructs."},
			{
				dir: "resources", name: "resource", title: "null_resource Resource - terraform-provider-null",
				description: "The null_resource resource implements the standard resource lifecycle but takes no further action.",
			},
			{
				dir: "datasources", name: "data_source", title: "null_data_source Data Source - terraform-provider-null",
				description: "The null_data_source data source implements the standard data source lifecycle.",
			},
			{dir: "guides", name: "upgrade", title: "Upgrading to version 3", sub: "Upgrades", description: "What changed in version 3."},
		}
	case "acme/tiny":
		return []docPage{
			{name: "index", title: "Provider: Tiny", description: "The tiny provider of the test corpus."},
			{dir: "resources", name: "item", title: "tiny_item Resource", description: "One item."},
			{dir: "guides", name: "missing", title: "A guide the host does not serve", absent: true},
		}
	}
	return nil
}

// docsKind is the kind a request of the documentation host is counted as.
func docsKind(seg []string) string {
	switch {
	case len(seg) < 7 || seg[0] != "registry" || seg[1] != "docs" || seg[2] != "providers":
		return KindOther
	case len(seg) == 7 && seg[6] == "index.json":
		return KindDocsIndex
	}
	return KindDocsPage
}

// serveDocs answers a request of the documentation host.
func (s *Server) serveDocs(w http.ResponseWriter, _ *http.Request, seg []string) {
	kind := docsKind(seg)
	if kind == KindOther {
		writeText(w, http.StatusNotFound, "not found")
		return
	}
	p, v := s.lookup(seg[3], seg[4], strings.TrimPrefix(seg[5], "v"))
	if v == nil || !strings.HasPrefix(seg[5], "v") {
		writeText(w, http.StatusNotFound, "not found")
		return
	}
	pages := docsCorpus(p.name())
	if kind == KindDocsIndex {
		writeJSON(w, s.docsIndex(p, v.version, pages))
		return
	}
	dir, file := "", seg[len(seg)-1]
	if len(seg) == 8 {
		dir = seg[6]
	} else if len(seg) != 7 {
		writeText(w, http.StatusNotFound, "not found")
		return
	}
	for _, pg := range pages {
		if pg.dir != dir || pg.name+".md" != file {
			continue
		}
		switch {
		case pg.absent:
			writeText(w, http.StatusNotFound, "not found")
		case pg.dir != "" && listed(s.Mode().DocsFail, p.name()):
			writeText(w, http.StatusInternalServerError, "the test upstream fails this page")
		case pg.dir != "" && listed(s.Mode().DocsRefuse, p.name()):
			writeText(w, http.StatusForbidden, "the test upstream refuses this page")
		default:
			w.Header().Set("Content-Type", "text/markdown")
			_, _ = w.Write([]byte(docMarkdown(p, v.version, pg)))
		}
		return
	}
	writeText(w, http.StatusNotFound, "not found")
}

type docsItem struct {
	Name        string `json:"name"`
	Title       string `json:"title"`
	Subcategory string `json:"subcategory"`
	Description string `json:"description"`
	EditLink    string `json:"edit_link"`
}

type docsLicense struct {
	SPDX         string  `json:"spdx"`
	Confidence   float64 `json:"confidence"`
	IsCompatible bool    `json:"is_compatible"`
	File         string  `json:"file"`
	Link         string  `json:"link"`
}

type docsIndexDoc struct {
	ID   string `json:"id"`
	Docs struct {
		Index       *docsItem  `json:"index,omitempty"`
		Resources   []docsItem `json:"resources"`
		DataSources []docsItem `json:"datasources"`
		Functions   []docsItem `json:"functions"`
		Guides      []docsItem `json:"guides"`
	} `json:"docs"`
	License             []docsLicense `json:"license"`
	IncompatibleLicense bool          `json:"incompatible_license"`
	Link                string        `json:"link"`
}

// docsIndex is the index of a version in the shape of api.opentofu.org's (ProviderVersion of its OpenAPI document).
func (s *Server) docsIndex(p *providerDef, ver string, pages []docPage) docsIndexDoc {
	repo := "https://github.com/" + p.ns + "/terraform-provider-" + p.typ
	d := docsIndexDoc{ID: "v" + ver, Link: repo + "/tree/v" + ver}
	d.Docs.Resources, d.Docs.DataSources, d.Docs.Functions, d.Docs.Guides = []docsItem{}, []docsItem{}, []docsItem{}, []docsItem{}
	if listed(s.Mode().DocsWithheld, p.name()) {
		d.IncompatibleLicense = true
		d.License = []docsLicense{}
		return d
	}
	d.License = []docsLicense{{SPDX: "MPL-2.0", Confidence: 0.99, IsCompatible: true, File: "LICENSE", Link: repo + "/blob/v" + ver + "/LICENSE"}}
	for _, pg := range pages {
		file := "docs/" + pg.name + ".md"
		if pg.dir != "" {
			file = "docs/" + pg.dir + "/" + pg.name + ".md"
		}
		it := docsItem{Name: pg.name, Title: pg.title, Subcategory: pg.sub, Description: pg.description, EditLink: repo + "/blob/v" + ver + "/" + file}
		switch pg.dir {
		case "":
			d.Docs.Index = &it
		case "resources":
			d.Docs.Resources = append(d.Docs.Resources, it)
		case "datasources":
			d.Docs.DataSources = append(d.Docs.DataSources, it)
		case "functions":
			d.Docs.Functions = append(d.Docs.Functions, it)
		case "guides":
			d.Docs.Guides = append(d.Docs.Guides, it)
		}
	}
	return d
}

// docMarkdown is a page as tfplugindocs writes it: the front matter, a heading and a paragraph that names the version.
func docMarkdown(p *providerDef, ver string, pg docPage) string {
	var b strings.Builder
	b.WriteString("---\npage_title: \"" + pg.title + "\"\nsubcategory: \"" + pg.sub + "\"\ndescription: |-\n  " + pg.description + "\n---\n\n")
	b.WriteString("# " + pg.title + "\n\n" + pg.description + " Version " + ver + " of " + p.name() + ".\n")
	if pg.dir == "resources" {
		b.WriteString("\n## Example Usage\n\n```terraform\nresource \"" + p.typ + "_" + pg.name + "\" \"example\" {}\n```\n")
	}
	return b.String()
}

// Package api renders templates: some from the code's own text, some not.
package api

import (
	"embed"
	htmltemplate "html/template"
	"text/template"

	"example.test/fix/internal/formats"
)

//go:embed render.go
var layout string

//go:embed render.go
var pages embed.FS

var loose embed.FS

const page = "<p>{{.}}</p>"

// Fine parses a constant, an embedded file, an embedded FS and a template field of the contract.
func Fine(s formats.GuideSection, t formats.SetupTemplate) {
	template.Must(template.New("a").Parse(page))
	template.Must(template.New("b").Parse(layout))
	htmltemplate.Must(htmltemplate.New("c").Parse(page + "<hr>"))
	template.Must(template.ParseFS(pages, "*.go"))
	template.Must(template.New("d").Parse(s.Markdown))
	template.Must(template.New("e").Parse(t.Template))
}

// Stored parses a README a publisher wrote: a violation.
func Stored(readme string) {
	template.Must(template.New("readme").Parse(readme))
}

// Files reads templates at run time: a violation each, and an FS that is not embedded.
func Files(dir string) {
	template.Must(template.ParseFiles(dir + "/a.tmpl"))
	htmltemplate.Must(htmltemplate.ParseGlob(dir + "/*.tmpl"))
	template.Must(template.ParseFS(loose, "*"))
}

// FromStore puts stored text into a template field outside a format: a violation.
func FromStore(stored string) formats.GuideSection {
	return formats.GuideSection{ID: "x", Markdown: stored}
}

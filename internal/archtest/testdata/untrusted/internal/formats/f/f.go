// Package f is a format: it writes the template fields from its own text.
package f

import (
	"example.test/fix/internal/formats"
	"example.test/fix/internal/formats/untrusted"
)

const login = "login {{.URL}}\n"

func text(name string) string { return "# " + name }

// Guide is the format's guide.
func Guide() []formats.GuideSection {
	return []formats.GuideSection{{ID: "f.what", Markdown: text("what")}}
}

// Setup is the format's snippets.
func Setup() []formats.SetupTemplate {
	t := formats.SetupTemplate{ID: "f.login"}
	t.Template = login
	return []formats.SetupTemplate{t}
}

// options are the options of the format's walk.
var options = []func(){untrusted.WithoutArchiveRatio}

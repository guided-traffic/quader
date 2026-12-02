// Package f is a format: it writes the template fields from its own text.
package f

import "example.test/fix/internal/formats"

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

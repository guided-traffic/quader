// Package formats holds the contract's template fields.
package formats

// GuideSection is a guide's section; Markdown is a template.
type GuideSection struct {
	ID       string
	Markdown string
}

// SetupTemplate is a setup snippet; Template is a template.
type SetupTemplate struct {
	ID       string
	Template string
}

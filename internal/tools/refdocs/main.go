// Command refdocs writes the generated reference of the documentation site, docs/manual/reference/ (R-UI-050, Q-UI-1681), from the
// sources of the version: every key of the configuration (internal/config/schema.json and bastion.schema.json), every value of the
// two charts (their values.yaml with its comments), every operation of the management API (api/openapi.yaml), every problem code
// (internal/errs), every event type of the audit log (internal/audit) and what works with which registered format (internal/formats).
// It also writes docs/developer/format-capabilities.md, the same facts for a contributor, with every capability (Q-ARCH-1405).
// `go generate ./internal/manual` runs it before the typed page list, and `make generate-check` fails on a page that no longer matches
// its source. It is a developer tool, not part of the product:
//
//	go run ./internal/tools/refdocs -root .
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
)

// referenceDir is the section of the site the pages are written to, below the repository's root.
const referenceDir = "docs/manual/reference"

func main() {
	root := flag.String("root", ".", "the repository's root")
	flag.Parse()
	if err := run(*root); err != nil {
		fmt.Fprintln(os.Stderr, "refdocs:", err)
		os.Exit(1)
	}
}

// page is a generated page: its path below the repository's root and its text.
type page struct {
	path string
	text []byte
}

func run(root string) error {
	read := func(rel string) ([]byte, error) {
		return os.ReadFile(filepath.Join(root, filepath.FromSlash(rel))) // #nosec G304 -- the repository's own sources
	}
	var pages []page
	addAt := func(path string, text []byte, err error) error {
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		pages = append(pages, page{path, text})
		return nil
	}
	add := func(name string, text []byte, err error) error { return addAt(referenceDir+"/"+name, text, err) }

	mainSchema, err := read("internal/config/schema.json")
	if err != nil {
		return err
	}
	bastionSchema, err := read("internal/config/bastion.schema.json")
	if err != nil {
		return err
	}
	text, err := configurationPage(mainSchema, bastionSchema)
	if err := add("configuration.md", text, err); err != nil {
		return err
	}

	var charts []chart
	for _, c := range []struct{ name, file string }{
		{"quader", "deploy/helm/quader/values.yaml"},
		{"quader-bastion", "deploy/helm/quader-bastion/values.yaml"},
		{"quader-docs", "deploy/helm/quader-docs/values.yaml"},
		{"quader-docs-search", "deploy/helm/quader/charts/quader-docs-search/values.yaml"},
	} {
		raw, err := read(c.file)
		if err != nil {
			return err
		}
		charts = append(charts, chart{name: c.name, values: raw})
	}
	text, err = helmValuesPage(charts)
	if err := add("helm-values.md", text, err); err != nil {
		return err
	}

	doc, err := read("api/openapi.yaml")
	if err != nil {
		return err
	}
	text, err = apiPage(doc)
	if err := add("api.md", text, err); err != nil {
		return err
	}

	text, err = errorCodesPage(problemCodes())
	if err := add("error-codes.md", text, err); err != nil {
		return err
	}

	events, err := auditEvents()
	if err != nil {
		return err
	}
	text, err = auditEventsPage(auditCategories(), events)
	if err := add("audit-events.md", text, err); err != nil {
		return err
	}

	ui, err := read(uploadSource)
	if err != nil {
		return err
	}
	uploads, err := uploadFormats(ui)
	if err != nil {
		return fmt.Errorf("%s: %w", uploadSource, err)
	}
	facts, err := readFormats(formats.List(), uploads)
	if err != nil {
		return err
	}
	text, err = overviewPage(facts)
	if err := add("formats.md", text, err); err != nil {
		return err
	}
	text, err = capabilityReference(facts)
	if err := addAt(capabilitiesPage, text, err); err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(referenceDir)), 0o755); err != nil { // #nosec G301 -- a directory of the repository
		return err
	}
	for _, p := range pages {
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(p.path)), p.text, 0o644); err != nil { // #nosec G306 -- a source file of the repository
			return err
		}
	}
	return nil
}

// problemCodes is the problem catalog of internal/errs with the status each code is answered with, as GET /api/v1/problems/{code}
// computes it.
func problemCodes() []problemCode {
	var out []problemCode
	for _, c := range errs.Codes() {
		out = append(out, problemCode{Code: c.Code, Status: errs.E(c.Kind, c.Code, "").Status(), Title: c.Title, Detail: c.Detail})
	}
	return out
}

// auditEvents is the event registry of internal/audit, filled by the package's initialisation, with the top-level members of each
// event's data schema.
func auditEvents() ([]auditEvent, error) {
	var out []auditEvent
	for _, t := range audit.Types() {
		var schema struct {
			Properties map[string]json.RawMessage `json:"properties"`
		}
		if err := json.Unmarshal([]byte(t.Schema), &schema); err != nil {
			return nil, fmt.Errorf("audit event %s: %w", t.Name, err)
		}
		fields := make([]string, 0, len(schema.Properties))
		for f := range schema.Properties {
			fields = append(fields, f)
		}
		sort.Strings(fields)
		out = append(out, auditEvent{Name: t.Name, Category: string(t.Category), Mode: string(t.Mode), Data: fields})
	}
	return out, nil
}

// auditCategories are the categories of the audit log in the order of its filter.
func auditCategories() []string {
	var out []string
	for _, c := range audit.Categories() {
		out = append(out, string(c))
	}
	return out
}

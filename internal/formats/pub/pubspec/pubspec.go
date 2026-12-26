// Package pubspec reads a package's pubspec.yaml as Dart's YAML reader reads it, at the revision the pinned Dart SDK builds its pub with
// (the header of formats/pub.md), and writes it as the JSON a listing carries for the version (R-PUB-004, Q-PUB-7). The YAML is never
// decoded into Go values by tag: the YAML module builds its node tree within bounds, and one walk checks the tree and writes the JSON by
// that reader's rules for tags and scalars and by the rules of Dart's jsonEncode for strings and numbers.
//
//	pubspec.yaml ─▶ 256 KiB ─▶ yamlscan (indicators ≤ MaxNodes) ─▶ charge ─▶ yaml.Node ─▶ walk: bounds, tags, scalars ─▶ JSON
//
// It is a leaf: it imports errs, workmem, internal/formats/yamlscan, go.yaml.in/yaml/v3 and the standard library only.
package pubspec

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/yamlscan"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The bounds of a pubspec (R-PUB-004).
const (
	// MaxBytes bounds pubspec.yaml.
	MaxBytes = 256 << 10
	// MaxNodes bounds the nodes of the tree, each alias counted as the nodes it stands for, and the indicators the scan counts.
	MaxNodes = 100_000
	// MaxDepth bounds the nesting of mappings and sequences.
	MaxDepth = 32
	// MaxAliasUses bounds the aliases of one anchor.
	MaxAliasUses = 64
	// MaxScalarBytes bounds one scalar, a key included.
	MaxScalarBytes = 64 << 10
	// MaxJSONBytes bounds the JSON written: aliases repeat what they stand for, so the JSON may outgrow the YAML.
	MaxJSONBytes = 1 << 20
)

// Pubspec is what the read learned of a pubspec.yaml.
type Pubspec struct {
	// Name and Version are the pubspec's name and version as written; whether pub's rules take them is the caller's check
	// (R-PUB-003).
	Name, Version string
	// SDK and Flutter are environment's sdk and flutter constraints as written, empty where the pubspec names none or no string.
	SDK, Flutter string
	// JSON is the pubspec as Dart's jsonEncode writes what loadYaml reads of it: compact, the keys in the order of the
	// document.
	JSON []byte
}

// ParseCost is the work memory Parse holds for a document of n bytes with the given count of indicators: the tree and the JSON.
func ParseCost(n, indicators int) int64 { return yamlscan.TreeCost(n, indicators) + MaxJSONBytes }

// Parse reads pubspec.yaml within the bounds above, charging its tree to the request's memory guard. A pubspec it does not read is
// 422 pub_invalid_archive naming the rule; the end of ctx and the memory guard's refusal pass through.
func Parse(ctx context.Context, doc []byte) (Pubspec, error) {
	if len(doc) > MaxBytes {
		return Pubspec{}, invalid("is larger than %d bytes", MaxBytes)
	}
	doc = bytes.TrimPrefix(doc, []byte("\uFEFF"))
	ind := yamlscan.Indicators(doc)
	if ind > MaxNodes {
		return Pubspec{}, invalid("holds more than %d YAML nodes", MaxNodes)
	}
	release, err := workmem.Charge(ctx, ParseCost(len(doc), ind))
	if err != nil {
		return Pubspec{}, err
	}
	defer release()
	root, w, err := convert(doc)
	if err != nil {
		return Pubspec{}, err
	}
	if err := ctx.Err(); err != nil {
		return Pubspec{}, err
	}
	p := Pubspec{JSON: w.out}
	if p.Name, err = w.field(root, "name", true); err != nil {
		return Pubspec{}, err
	}
	if p.Version, err = w.field(root, "version", true); err != nil {
		return Pubspec{}, err
	}
	if env := w.lookup(root, "environment"); env != nil && resolve(env).Kind == yaml.MappingNode {
		p.SDK, _ = w.field(env, "sdk", false)
		p.Flutter, _ = w.field(env, "flutter", false)
	}
	return p, nil
}

// convert builds the tree of doc and writes its JSON.
func convert(doc []byte) (*yaml.Node, *writer, error) {
	doc, unmask, err := maskBreaks(doc)
	if err != nil {
		return nil, nil, err
	}
	root, err := decode(doc)
	if err != nil {
		return nil, nil, err
	}
	w := newWriter(doc)
	w.unmask = unmask
	if err := w.value(root, 0); err != nil {
		return nil, nil, err
	}
	return root, w, nil
}

// decode builds the tree of the one document of doc, a mapping: loadYaml refuses a second document, and pub a pubspec that is no
// mapping.
func decode(doc []byte) (*yaml.Node, error) {
	dec := yaml.NewDecoder(bytes.NewReader(doc))
	var root yaml.Node
	if err := dec.Decode(&root); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, invalid("is not a mapping")
		}
		return nil, invalid("is not YAML: %s", cut(strings.TrimPrefix(err.Error(), "yaml: ")))
	}
	var next yaml.Node
	if err := dec.Decode(&next); !errors.Is(err, io.EOF) {
		return nil, invalid("holds more than one YAML document")
	}
	if root.Kind != yaml.DocumentNode || len(root.Content) != 1 || root.Content[0].Kind != yaml.MappingNode {
		return nil, invalid("is not a mapping")
	}
	return root.Content[0], nil
}

// field reads the string value of key in the mapping m; required refuses a key that is missing or no non-empty string.
func (w *writer) field(m *yaml.Node, key string, required bool) (string, error) {
	n := w.lookup(m, key)
	if n == nil {
		if required {
			return "", invalid("names no %s", key)
		}
		return "", nil
	}
	v, err := w.scalar(resolve(n))
	if err != nil || v.kind != kindString || v.s == "" {
		if required {
			return "", invalid("has a %s that is no string", key)
		}
		return "", nil
	}
	return v.s, nil
}

// lookup is the value of key in the mapping m, nil when it holds none. The walk has refused a key that is not a string and a key given
// twice.
func (w *writer) lookup(m *yaml.Node, key string) *yaml.Node {
	m = resolve(m)
	for i := 0; i+1 < len(m.Content); i += 2 {
		if k, err := w.scalar(resolve(m.Content[i])); err == nil && k.kind == kindString && k.s == key {
			return m.Content[i+1]
		}
	}
	return nil
}

// resolve is the node an alias stands for, n itself otherwise.
func resolve(n *yaml.Node) *yaml.Node {
	if n != nil && n.Kind == yaml.AliasNode && n.Alias != nil {
		return n.Alias
	}
	return n
}

func invalid(format string, a ...any) *errs.Error {
	return errs.E(errs.Unprocessable, errs.CodePubInvalidArchive,
		"The archive is not one Quader reads: pubspec.yaml "+fmt.Sprintf(format, a...)+".")
}

// cut shortens a string of the archive to a length an error detail can repeat.
func cut(s string) string {
	if len(s) > 120 {
		return s[:120] + "…"
	}
	return s
}

// Package hclread reads what the .tf files of one directory of a Terraform module declare (formats/terraform.md R-TF-022, Q-TF-90): its
// variable blocks as inputs, its output blocks as outputs, the required_version of its terraform blocks and the provisioners of its
// resources, the facts the version page shows as a table, the runtime declaration of R-VULN-038 and what the module runs (R-UI-221). It
// parses with github.com/hashicorp/hcl/v2's native syntax and evaluates nothing: a type, a default and a constraint are the source text as
// written, a description is kept only where it is a literal text, a function is never called, a module block's source is never followed.
//
//	.tf files of one directory ──▶ bounds (count, size, total) ──▶ lexed: nesting, unary runs, conditionals ──▶ hclsyntax.ParseConfig
//	                                       │ crossed                      │ crossed                                  │ an error, a panic
//	                                       ▼                              ▼                                          ▼
//	                                   Skipped{file, reason} ◀───────────────────────────────────────────────────────┘
//
// The files are untrusted input (R-ARCH-028): their number, a file's size and their total are bounded before a byte is parsed, the
// lexed tokens are checked for the nesting and the runs the recursive descent parser recurses on, the read stops at a deadline, and a
// panic of the parser is recovered as the file's skip. A malformed or refused file is skipped with its reason; it never fails the
// version. It is a leaf: it imports the HCL library, its value types, the format's rows and the standard library.
package hclread

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/zclconf/go-cty/cty"

	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
)

// Limits bound one read.
type Limits struct {
	// Files is the most .tf files of a directory read; the rest are skipped.
	Files int
	// FileBytes is the largest file read; a larger one is skipped.
	FileBytes int
	// TotalBytes is the most bytes a version's reads parse together, over all its directories (the caller keeps the budget).
	TotalBytes int64
	// Depth is the deepest nesting of brackets, braces, parentheses, templates and heredocs a file may have.
	Depth int
	// Unary is the longest run of "-" and "!" a file may have; Conditionals and Controls are the most "?" and "%{" in a file.
	Unary, Conditionals, Controls int
	// Time is how long a version's reads may take together.
	Time time.Duration
	// Entries is the most inputs and outputs a directory keeps, and TextBytes the most bytes of their texts together; the rest is cut.
	Entries, TextBytes int
	// Skips is the most skipped files a directory records.
	Skips int
}

// DefaultLimits are the bounds the format reads with: a large public module (terraform-aws-modules/vpc, 238 inputs and 110 outputs in
// about 90 KB of .tf files) is read whole, far inside each of them.
var DefaultLimits = Limits{
	Files: 64, FileBytes: 256 << 10, TotalBytes: 4 << 20,
	Depth: 64, Unary: 64, Conditionals: 256, Controls: 256,
	Time: 2 * time.Second, Entries: 1024, TextBytes: 512 << 10, Skips: 16,
}

// The bounds of one text kept: a type, a default and a description are cut there, at a rune's start, with "…".
const (
	maxTypeBytes        = 1 << 10
	maxDefaultBytes     = 2 << 10
	maxDescriptionBytes = 8 << 10
	maxConstraintBytes  = 256
	maxNameBytes        = 128
	maxProvisioners     = 16
)

// File is a .tf file of the directory: its name within the directory and its bytes, or Skip, the reason it was not read in full.
type File struct {
	Name string
	Data []byte
	Skip string
}

// IsSource reports whether a name within a directory is a file the reader reads: a .tf file. A .tf.json and a .tofu file are not read,
// nor an override file (override.tf, <name>_override.tf), which Terraform merges into the blocks of the others rather than adds to them
// (Q-TF-90).
func IsSource(name string) bool {
	base, ok := strings.CutSuffix(name, ".tf")
	return ok && base != "" && !strings.Contains(name, "/") && base != "override" && !strings.HasSuffix(base, "_override")
}

// ReasonTime is the reason of a file that the time of a read left out.
const ReasonTime = "the read's time ran out"

// Read reads the files of one directory, in the order of their names, until deadline; nil when there is no file at all.
func Read(files []File, l Limits, deadline time.Time) *rows.Interface {
	if len(files) == 0 {
		return nil
	}
	files = slices.Clone(files)
	slices.SortFunc(files, func(a, b File) int { return strings.Compare(a.Name, b.Name) })
	r := &reader{l: l, out: &rows.Interface{Inputs: []rows.Input{}, Outputs: []rows.Output{}}, seenIn: map[string]bool{}, seenOut: map[string]bool{}}
	for i, f := range files {
		switch {
		case f.Skip != "":
			r.skip(f.Name, f.Skip)
		case i >= l.Files:
			r.skip(f.Name, fmt.Sprintf("more than %d .tf files", l.Files))
		case len(f.Data) > l.FileBytes:
			r.skip(f.Name, fmt.Sprintf("larger than %d KiB", l.FileBytes>>10))
		case time.Now().After(deadline):
			r.skip(f.Name, ReasonTime)
		default:
			if reason := r.file(f); reason != "" {
				r.skip(f.Name, reason)
			}
		}
	}
	slices.SortFunc(r.out.Inputs, func(a, b rows.Input) int { return strings.Compare(a.Name, b.Name) })
	slices.Sort(r.out.Provisioners)
	slices.SortFunc(r.out.Outputs, func(a, b rows.Output) int { return strings.Compare(a.Name, b.Name) })
	return r.out
}

// reader is one directory's read.
type reader struct {
	l               Limits
	out             *rows.Interface
	text            int
	seenIn, seenOut map[string]bool
}

func (r *reader) skip(name, reason string) {
	if len(r.out.Skipped) < r.l.Skips {
		r.out.Skipped = append(r.out.Skipped, rows.Skipped{File: clip(name, maxNameBytes), Reason: reason})
	} else {
		r.out.Cut = true
	}
}

// file parses one file and keeps its blocks; the reason it was skipped, or "".
func (r *reader) file(f File) (reason string) {
	defer func() {
		if recover() != nil {
			reason = "the parser failed on it"
		}
	}()
	if reason := guard(f.Data, r.l); reason != "" {
		return reason
	}
	parsed, diags := hclsyntax.ParseConfig(f.Data, f.Name, hcl.InitialPos)
	if diags.HasErrors() {
		for _, d := range diags {
			if d.Severity != hcl.DiagError {
				continue
			}
			at := ""
			if d.Subject != nil {
				at = fmt.Sprintf(" (line %d)", d.Subject.Start.Line)
			}
			return "not valid HCL: " + clip(d.Summary, 120) + at
		}
		return "not valid HCL"
	}
	body, ok := parsed.Body.(*hclsyntax.Body)
	if !ok {
		return "not HCL's native syntax"
	}
	for _, b := range body.Blocks {
		r.block(f.Data, b)
	}
	return ""
}

// block keeps a variable, an output or a terraform block of the file's top level, and the provisioners of a resource.
func (r *reader) block(src []byte, b *hclsyntax.Block) {
	switch {
	case b.Type == "variable" && len(b.Labels) == 1:
		name := b.Labels[0]
		if r.seenIn[name] || !r.room(len(name)) {
			return
		}
		in := rows.Input{Name: clip(name, maxNameBytes), Nullable: true}
		a := b.Body.Attributes
		if t, ok := a["type"]; ok {
			in.Type = clip(source(src, t.Expr), maxTypeBytes)
		}
		if d, ok := a["default"]; ok {
			text := clip(source(src, d.Expr), maxDefaultBytes)
			in.Default = &text
		}
		in.Description = clip(literal(a["description"]), maxDescriptionBytes)
		in.Sensitive = boolean(a["sensitive"], false)
		in.Nullable = boolean(a["nullable"], true)
		if !r.room(len(in.Type) + len(in.Description) + len(ptrText(in.Default))) {
			return
		}
		r.seenIn[name] = true
		r.out.Inputs = append(r.out.Inputs, in)
	case b.Type == "output" && len(b.Labels) == 1:
		name := b.Labels[0]
		if r.seenOut[name] || !r.room(len(name)) {
			return
		}
		out := rows.Output{Name: clip(name, maxNameBytes), Description: clip(literal(b.Body.Attributes["description"]), maxDescriptionBytes)}
		out.Sensitive = boolean(b.Body.Attributes["sensitive"], false)
		if !r.room(len(out.Description)) {
			return
		}
		r.seenOut[name] = true
		r.out.Outputs = append(r.out.Outputs, out)
	case b.Type == "resource":
		for _, p := range b.Body.Blocks {
			if p.Type != "provisioner" || len(p.Labels) != 1 || len(r.out.Provisioners) == maxProvisioners {
				continue
			}
			if name := clip(p.Labels[0], maxNameBytes); name != "" && !slices.Contains(r.out.Provisioners, name) {
				r.out.Provisioners = append(r.out.Provisioners, name)
			}
		}
	case b.Type == "terraform" && len(b.Labels) == 0:
		if c := strings.TrimSpace(literal(b.Body.Attributes["required_version"])); c != "" && len(r.out.RequiredVersions) < 8 {
			r.out.RequiredVersions = append(r.out.RequiredVersions, clip(c, maxConstraintBytes))
		}
	}
}

// room takes n bytes of the directory's text budget and one entry; false, and the interface marked cut, when either is spent.
func (r *reader) room(n int) bool {
	if len(r.out.Inputs)+len(r.out.Outputs) >= r.l.Entries || r.text+n > r.l.TextBytes {
		r.out.Cut = true
		return false
	}
	r.text += n
	return true
}

// guard checks the lexed tokens of a file for what the parser recurses on: the nesting of brackets, braces, parentheses, templates and
// heredocs, a run of unary operators, and the number of conditionals and template directives. The reason it refuses, or "".
func guard(src []byte, l Limits) string {
	tokens, _ := hclsyntax.LexConfig(src, "", hcl.InitialPos) // a lexing error is the parser's to report
	depth, unary, questions, controls := 0, 0, 0, 0
	for _, t := range tokens {
		switch t.Type {
		case hclsyntax.TokenOBrace, hclsyntax.TokenOBrack, hclsyntax.TokenOParen, hclsyntax.TokenTemplateInterp,
			hclsyntax.TokenTemplateControl, hclsyntax.TokenOHeredoc, hclsyntax.TokenOQuote:
			if depth++; depth > l.Depth {
				return fmt.Sprintf("nested deeper than %d", l.Depth)
			}
		case hclsyntax.TokenCBrace, hclsyntax.TokenCBrack, hclsyntax.TokenCParen, hclsyntax.TokenTemplateSeqEnd, hclsyntax.TokenCHeredoc,
			hclsyntax.TokenCQuote:
			depth = max(depth-1, 0)
		}
		if t.Type == hclsyntax.TokenMinus || t.Type == hclsyntax.TokenBang {
			if unary++; unary > l.Unary {
				return fmt.Sprintf("a run of more than %d unary operators", l.Unary)
			}
		} else if t.Type != hclsyntax.TokenNewline && t.Type != hclsyntax.TokenComment {
			unary = 0
		}
		if t.Type == hclsyntax.TokenQuestion {
			if questions++; questions > l.Conditionals {
				return fmt.Sprintf("more than %d conditionals", l.Conditionals)
			}
		}
		if t.Type == hclsyntax.TokenTemplateControl {
			if controls++; controls > l.Controls {
				return fmt.Sprintf("more than %d template directives", l.Controls)
			}
		}
	}
	return ""
}

// source is an expression's text as the file writes it, white space at its ends trimmed.
func source(src []byte, e hclsyntax.Expression) string {
	r := e.Range()
	if r.Start.Byte < 0 || r.End.Byte > len(src) || r.Start.Byte > r.End.Byte {
		return ""
	}
	return strings.TrimSpace(string(src[r.Start.Byte:r.End.Byte]))
}

// literal is an attribute's text where it is a literal string (a quoted string or a heredoc without an interpolation or a directive);
// "" for an absent attribute and for any other expression.
func literal(a *hclsyntax.Attribute) string {
	if a == nil {
		return ""
	}
	e := a.Expr
	if w, ok := e.(*hclsyntax.TemplateWrapExpr); ok {
		e = w.Wrapped
	}
	var parts []hclsyntax.Expression
	switch t := e.(type) {
	case *hclsyntax.TemplateExpr:
		parts = t.Parts
	case *hclsyntax.LiteralValueExpr:
		parts = []hclsyntax.Expression{t}
	default:
		return ""
	}
	var b strings.Builder
	for _, p := range parts {
		lit, ok := p.(*hclsyntax.LiteralValueExpr)
		if !ok || lit.Val.IsNull() || !lit.Val.IsKnown() || lit.Val.Type() != cty.String {
			return ""
		}
		b.WriteString(lit.Val.AsString())
	}
	return b.String()
}

// boolean is an attribute's value where it is the literal true or false; otherwise def.
func boolean(a *hclsyntax.Attribute, def bool) bool {
	if a == nil {
		return def
	}
	lit, ok := a.Expr.(*hclsyntax.LiteralValueExpr)
	if !ok || lit.Val.IsNull() || !lit.Val.IsKnown() || lit.Val.Type() != cty.Bool {
		return def
	}
	return lit.Val.True()
}

// clip cuts a text at n bytes, on a rune's start, ending it with "…"; it makes it valid UTF-8 without a NUL first.
func clip(s string, n int) string {
	s = strings.ToValidUTF8(s, "�")
	if i := strings.IndexByte(s, 0); i >= 0 {
		s = s[:i]
	}
	if len(s) <= n {
		return s
	}
	cut := n - len("…")
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + "…"
}

func ptrText(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

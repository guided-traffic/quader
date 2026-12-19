// Package runtimeeol judges the runtimes package versions declare against the end-of-life data of the source eol (vulnerability-scanning.md
// R-VULN-038, R-VULN-056, Q-VULN-304): a version is at its runtime's end of life when at least one release line of the runtime runs it and
// none of those lines is supported today, or when it lies wholly below the runtime's oldest line (Q-VULN-378), so it cannot run on a
// supported release. The grade of such a version is C at best, as an image's on an operating system at its end of life. A Debian
// repository's suite is judged the same way, by the release its codename names ([SuiteVerdict], Q-VULN-340): a fact of the repository's
// index state, which never changes a grade.
//
// The products are a table (products): the end-of-life data's name of each runtime, its name on a screen and the rule by which a version's
// declaration admits a release line. A format declares its versions' runtimes by an extractor in internal/formatdata/<id> that writes
// [Need]s (internal/packages/runtimes); a format whose runtime is a product of the table adds nothing here, one whose runtime is new adds
// its row and a case of the verdict table (runtimeeol_test.go).
//
// It is a leaf: it imports the standard library, the error kinds, the bounded JSON reader, the version rules of npm, Ansible Galaxy,
// PyPI, RubyGems and Composer, which are leaves too, and github.com/hashicorp/go-version, the constraint reader of Terraform and OpenTofu.
package runtimeeol

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	goversion "github.com/hashicorp/go-version"

	ansibleversion "github.com/guided-traffic/quader/internal/formats/ansible/version"
	composersemver "github.com/guided-traffic/quader/internal/formats/composer/semver"
	"github.com/guided-traffic/quader/internal/formats/npm/semver"
	"github.com/guided-traffic/quader/internal/formats/pypi/pep440"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemver"
)

// The products of the end-of-life data (endoflife.date's names) the formats' versions declare.
const (
	ProductNodeJS        = "nodejs"
	ProductDotNet        = "dotnet"
	ProductDotNetFx      = "dotnetfx"
	ProductAnsibleCore   = "ansible-core"
	ProductKubernetes    = "kubernetes"
	ProductDebian        = "debian"
	ProductUbuntu        = "ubuntu"
	ProductPython        = "python"
	ProductJava          = "eclipse-temurin"
	ProductTerraform     = "terraform"
	ProductOpenTofu      = "opentofu"
	ProductRuby          = "ruby"
	ProductPHP           = "php"
	maxCodename          = 32
	maxDeclared          = 256
	maxNeedsPerVersion   = 20
	maxLineSegments      = 8
	firstVersionSegments = 3
)

// Need is a runtime a version declares: the product and the declaration as the version writes it ("^14", "net6.0", ">=2.9,<2.11").
type Need struct {
	Product, Declared string
}

// Line is a release line of a product as the end-of-life data lists it: its name ("24", "3.1", "4.6.2", "3.5-sp1"), the day it was
// released, the day its support ended or ends (zero for none announced), whether the data marks it ended without that day (Node.js 1 to
// 3, io.js: Q-VULN-379), its newest version ("24.11.1", "" for none) and its codename as the data writes it ("Bookworm", "Noble Numbat",
// "" for none), by which a Debian or an Ubuntu suite names it.
type Line struct {
	Product, Line string
	ReleaseDate   time.Time
	EOLFrom       time.Time
	Ended         bool
	Latest        string
	Codename      string
}

// State is the verdict on one need.
type State string

// The verdicts on a need.
const (
	// StateSupported: a line that runs the version is supported today.
	StateSupported State = "supported"
	// StateEndOfLife: every line that runs the version has ended, or the declaration lies wholly below the product's oldest line, whose
	// older lines all ended or never existed (Q-VULN-378).
	StateEndOfLife State = "end_of_life"
	// StateUnknown: no line of the data runs the version and the declaration does not lie below the oldest (a range only a newer release
	// admits, a declaration that does not parse, a product without data); never a cap.
	StateUnknown State = "unknown"
)

// Verdict is the judgement of one need.
type Verdict struct {
	Product, Label, Declared string
	State                    State
	// Since is, for StateEndOfLife, the day the last line that runs the version ended; zero otherwise and for a declaration below the
	// oldest line, whose day the data does not know.
	Since time.Time
	// TargetEndOfLife is, for a declaration that names one release line (a NuGet target framework, a Java line), the day that line ended, also when
	// a newer supported line runs the version; zero for a range and for a line that has not ended.
	TargetEndOfLife time.Time
	// Release is, for a suite ([SuiteVerdict]), the release line its codename names ("12", "22.04"); "" otherwise.
	Release string
}

// Judgement is the verdict on a version: each need's, and whether the version is at its runtime's end of life.
type Judgement struct {
	Verdicts []Verdict
	// EndOfLife: the version declares a runtime and every need's verdict is StateEndOfLife (Q-VULN-304: it cannot run on any supported
	// release). A need whose verdict is unknown keeps it false.
	EndOfLife bool
	// Since is the latest Since of the needs when EndOfLife; Names the labels of the products, distinct, joined with ", ".
	Since time.Time
	Names string
}

// rule is how a declaration admits the lines of its product.
type rule struct {
	// admits reports whether a line runs the version.
	admits func(l Line) bool
	// names reports whether the declaration names exactly this line (a target framework names one); nil for a range.
	names func(l Line) bool
	// below reports whether no version from a line's first version on meets the declaration (a range's ceiling); nil for a target
	// framework, a Java line and a suite, which every newer line runs or which name their line.
	below func(l Line) bool
}

type product struct {
	name, label string
	// parse reads a declaration; false for one the product's rule does not read.
	parse func(declared string) (rule, bool)
}

// products is the table of the runtimes the formats declare, by the end-of-life data's name.
func products() []product {
	return []product{
		// npm's engines.node, a node-semver range in loose mode, as npm reads it.
		{ProductNodeJS, "Node.js", rangeRule(func(s string) (reader, bool) { return semverReader(s) })},
		// A NuGet target framework of .NET (netX.Y, netX.Y-<platform>, netcoreappX.Y): the platform runs a target of an older line, so
		// every line from X.Y on runs it.
		{ProductDotNet, ".NET", targetRule(dotNetMinimum)},
		// A NuGet target framework of .NET Framework (netXY, netXYZ): every line from X.Y[.Z] on runs it.
		{ProductDotNetFx, ".NET Framework", targetRule(dotNetFxMinimum)},
		// An Ansible collection's requires_ansible, a PEP 440 specifier set over ansible-core's releases.
		{ProductAnsibleCore, "ansible-core", rangeRule(func(s string) (reader, bool) {
			sp, err := ansibleversion.ParseSpecifier(s)
			if err != nil {
				return reader{}, false
			}
			return reader{contains: sp.Contains, below: sp.Below}, true
		})},
		// A Helm chart's kubeVersion, a constraint of the semantic versions Helm reads: commas and spaces join comparators, "||"
		// separates alternatives. Read in node-semver's loose mode once the commas are spaces, which reads the forms charts write
		// (">=1.19.0-0", ">= 1.21.0-0 < 1.30.0-0", "^1.20", "~1.22", ">=v1.19") as Helm does (Q-VULN-340).
		{ProductKubernetes, "Kubernetes", rangeRule(func(s string) (reader, bool) { return semverReader(strings.ReplaceAll(s, ",", " ")) })},
		// A PyPI version's Requires-Python, a PEP 440 specifier set over Python's releases. pip judges it with pre-releases admitted
		// (a Python 3.14.0rc1 runs a version that requires >=3.9), so a clause is matched as written, without PEP 440's pre-release rule.
		{ProductPython, "Python", rangeRule(func(s string) (reader, bool) {
			set, err := pep440.ParseSpecifiers(s)
			if err != nil {
				return reader{}, false
			}
			read := func(judge func(pep440.Version) bool) func(string) bool {
				return func(v string) bool {
					pv, err := pep440.Parse(v)
					return err == nil && judge(pv)
				}
			}
			return reader{contains: read(set.Match), below: read(set.Below)}, true
		})},
		// A Java line, the number a Maven version's class files name (major_version − 44: 52 is 8, 65 is 21): every line from it on
		// runs it, as a newer .NET runs an older target. endoflife.date's eclipse-temurin names its lines by that number.
		{ProductJava, "Java", targetRule(javaMinimum)},
		// A Terraform module's required_version (formats/terraform.md Q-TF-16): a constraint both clients read with
		// github.com/hashicorp/go-version against their own version, so the same text declares Terraform and OpenTofu.
		{ProductTerraform, "Terraform", rangeRule(goVersionReader)},
		{ProductOpenTofu, "OpenTofu", rangeRule(goVersionReader)},
		// A gem's required_ruby_version (formats/rubygems.md R-GEMS-025), a requirement of Gem::Requirement over Ruby's releases, its
		// constraints joined by ", " as a gemspec writes them. RubyGems judges it with Ruby's own version, pre-releases included, so a
		// constraint is matched as written.
		{ProductRuby, "Ruby", rangeRule(gemRequirementReader)},
		// A Composer version's require.php, a constraint of composer/semver read as Composer reads it (formats/composer.md R-COMPOSER-004,
		// Q-COMPOSER-28).
		{ProductPHP, "PHP", rangeRule(composerReader)},
		// A Debian or an Ubuntu suite ("bookworm", "jammy-security"): the one line whose codename's first word is the suite's codename.
		{ProductDebian, "Debian", suiteRule},
		{ProductUbuntu, "Ubuntu", suiteRule},
	}
}

// semverReader reads a node-semver range in loose mode, as npm reads engines.node.
func semverReader(s string) (reader, bool) {
	r, err := semver.ParseRange(s, semver.Options{Loose: true})
	if err != nil {
		return reader{}, false
	}
	return reader{contains: r.SatisfiesString, below: func(v string) bool {
		pv, err := semver.ParseNode(v, true)
		return err == nil && r.Below(pv)
	}}, true
}

// gemRequirementReader reads a gem's required_ruby_version as RubyGems does ("~> 3.2", ">= 3.1, < 4.1.dev"); its ceiling is a
// constraint's ("<", "<=", "=", "~>").
func gemRequirementReader(declared string) (reader, bool) {
	r, err := gemver.ParseRequirement(declared, ", ")
	if err != nil {
		return reader{}, false
	}
	read := func(judge func(gemver.Version) bool) func(string) bool {
		return func(v string) bool {
			pv, err := gemver.Parse(v)
			return err == nil && judge(pv)
		}
	}
	return reader{contains: read(r.Satisfied), below: read(r.Below)}, true
}

// goVersionReader reads a constraint of Terraform's required_version as both clients do ("~> 1.6", ">= 1.5, < 2.0", "!= 1.7.0"); its
// ceilings are read here, since go-version keeps a comparator's operator to itself.
func goVersionReader(declared string) (reader, bool) {
	c, err := goversion.NewConstraint(declared)
	if err != nil {
		return reader{}, false
	}
	var caps []ceiling
	for _, part := range strings.Split(declared, ",") {
		if cp, ok := goVersionCeiling(part); ok {
			caps = append(caps, cp)
		}
	}
	read := func(judge func(*goversion.Version) bool) func(string) bool {
		return func(v string) bool {
			pv, err := goversion.NewVersion(v)
			return err == nil && judge(pv)
		}
	}
	return reader{contains: read(c.Check), below: read(func(v *goversion.Version) bool {
		return slices.ContainsFunc(caps, func(cp ceiling) bool { return cp.below(v) })
	})}, true
}

// composerReader reads a Composer constraint (">=8.1", "^7.4 || ^8.0"): a line's version is normalized as Composer normalizes it and
// matched as a provider of that version, and the ceiling is the constraint's own (composer/semver Below).
func composerReader(declared string) (reader, bool) {
	c, err := composersemver.ParseConstraints(declared)
	if err != nil {
		return reader{}, false
	}
	read := func(judge func(normalized string) bool) func(string) bool {
		return func(v string) bool {
			n, err := composersemver.Normalize(v)
			return err == nil && judge(n)
		}
	}
	return reader{
		contains: read(func(n string) bool { return composersemver.Satisfies(c, n) }),
		below:    read(func(n string) bool { return composersemver.Below(c, n) }),
	}, true
}

// ceiling is the bound above which a comparator admits nothing: no version from at on, or, inclusive, none above at.
type ceiling struct {
	at        *goversion.Version
	inclusive bool
}

// below reports whether the comparator admits no version from v on.
func (c ceiling) below(v *goversion.Version) bool {
	if c.inclusive {
		return c.at.LessThan(v)
	}
	return c.at.LessThanOrEqual(v)
}

var (
	// goVersionComparator splits a comparator of go-version into its operator and its version, as go-version's own grammar does.
	goVersionComparator = regexp.MustCompile(`^\s*(<=|>=|!=|~>|<|>|=|)\s*(\S+)\s*$`)
	// writtenSegments is the numeric segments a version writes ("1.5" of "v1.5-beta").
	writtenSegments = regexp.MustCompile(`^v?([0-9]+(?:\.[0-9]+)*)`)
)

// goVersionCeiling is the ceiling of one comparator of a go-version constraint (a part between its commas): "< 1.6" admits nothing from
// 1.6 on, "<= 1.5.7" and "= 1.5.7" nothing above 1.5.7, "~> 1.5.0" nothing from 1.6.0 on and "~> 1.5" nothing from 2.0.0 on, as
// go-version keeps every written segment of "~>" but the last. false for one without (">", ">=", "!=", "~> 1") and one it does not read.
func goVersionCeiling(part string) (ceiling, bool) {
	m := goVersionComparator.FindStringSubmatch(part)
	if m == nil {
		return ceiling{}, false
	}
	v, err := goversion.NewVersion(m[2])
	if err != nil {
		return ceiling{}, false
	}
	switch m[1] {
	case "<":
		return ceiling{at: v}, true
	case "<=", "=", "":
		return ceiling{at: v, inclusive: true}, true
	case "~>":
		w := writtenSegments.FindStringSubmatch(m[2])
		if w == nil {
			return ceiling{}, false
		}
		written := strings.Count(w[1], ".") + 1
		if written < 2 {
			return ceiling{}, false
		}
		up := slices.Clone(v.Segments()[:written-1])
		up[len(up)-1]++
		parts := make([]string, len(up))
		for i, n := range up {
			parts[i] = strconv.Itoa(n)
		}
		at, err := goversion.NewVersion(strings.Join(parts, "."))
		if err != nil {
			return ceiling{}, false
		}
		return ceiling{at: at}, true
	}
	return ceiling{}, false
}

// suiteRule is the rule of a suite: the line whose codename the suite names runs it, and no other.
func suiteRule(declared string) (rule, bool) {
	code := SuiteCodename(declared)
	if code == "" {
		return rule{}, false
	}
	return rule{admits: func(l Line) bool { return codenameKey(l.Codename) == code }}, true
}

// SuiteCodename is the codename a Debian suite's name names, lower-cased: the name before its first "-" or "/" ("bookworm-security",
// "buster/updates" and "jammy-updates" name bookworm, buster and jammy). "" for a name that is no codename (letters only, 2 to 32 of
// them), such as "main-2"; an own name such as "internal" or "stable" passes here and names no line of the data.
func SuiteCodename(suite string) string {
	s := strings.ToLower(strings.TrimSpace(suite))
	if i := strings.IndexAny(s, "-/"); i >= 0 {
		s = s[:i]
	}
	if len(s) < 2 || len(s) > maxCodename {
		return ""
	}
	for _, c := range s {
		if c < 'a' || c > 'z' {
			return ""
		}
	}
	return s
}

// codenameKey is the first word of a line's codename, lower-cased: "Noble Numbat" is noble, "Bookworm" bookworm.
func codenameKey(codename string) string {
	first, _, _ := strings.Cut(strings.TrimSpace(codename), " ")
	return strings.ToLower(first)
}

// SuiteVerdict judges a Debian repository's suite by the release its codename names (Q-VULN-340): the line of Debian or Ubuntu whose
// codename it is, supported or at its end of life on the day today. ok is false for a suite whose name names no release of the data (an
// own name, testing or unstable before their release, no data yet): it has no fact.
func SuiteVerdict(suite string, lines map[string][]Line, today time.Time) (v Verdict, ok bool) {
	code := SuiteCodename(suite)
	if code == "" {
		return Verdict{}, false
	}
	for _, product := range []string{ProductDebian, ProductUbuntu} {
		for _, l := range lines[product] {
			if codenameKey(l.Codename) != code {
				continue
			}
			v = judge(Need{Product: product, Declared: suite}, lines[product], today)
			v.Release = l.Line
			return v, true
		}
	}
	return Verdict{}, false
}

// Products returns the names of the products the formats declare, the products the source eol keeps.
func Products() []string {
	var out []string
	for _, p := range products() {
		out = append(out, p.name)
	}
	return out
}

// Label returns a product's name on a screen ("Node.js"); the product's own name for one the table does not know.
func Label(name string) string {
	if p, ok := productOf(name); ok {
		return p.label
	}
	return name
}

func productOf(name string) (product, bool) {
	for _, p := range products() {
		if p.name == name {
			return p, true
		}
	}
	return product{}, false
}

// rangeRule is the rule of a range: a line runs the version when its first version (<line>.0) or its newest version is in the range.
func rangeRule(parse func(string) (reader, bool)) func(string) (rule, bool) {
	return func(declared string) (rule, bool) {
		rd, ok := parse(declared)
		if !ok {
			return rule{}, false
		}
		return rule{
			admits: func(l Line) bool {
				first, ok := firstVersion(l.Line)
				return ok && rd.contains(first) || l.Latest != "" && rd.contains(l.Latest)
			},
			below: func(l Line) bool {
				first, ok := firstVersion(l.Line)
				return ok && rd.below(first)
			},
		}, true
	}
}

// reader is a range's reader: whether a version is in the range, and whether no version from it on is (its ceiling, Q-VULN-378).
type reader struct {
	contains, below func(v string) bool
}

// targetRule is the rule of a target framework or a Java line: the lines from its minimum on run it, and the line equal to its minimum is the one it
// names.
func targetRule(minimum func(string) ([]int, bool)) func(string) (rule, bool) {
	return func(declared string) (rule, bool) {
		lowest, ok := minimum(declared)
		if !ok {
			return rule{}, false
		}
		at := func(l Line) int {
			v, ok := lineVersion(l.Line)
			if !ok {
				return -1
			}
			return compareSegments(v, lowest)
		}
		return rule{admits: func(l Line) bool { return at(l) >= 0 }, names: func(l Line) bool { return at(l) == 0 }}, true
	}
}

// DotNetNeed classifies a NuGet target framework (a folder's short name or a dependency group's, lower-cased): .NET (net5.0 and later,
// with or without a platform; netcoreapp) or .NET Framework (net45, net462, net481). ok is false for a framework that needs no runtime of
// the data (netstandard, portable profiles, Xamarin, UWP, Silverlight).
func DotNetNeed(tfm string) (Need, bool) {
	t := strings.ToLower(strings.TrimSpace(tfm))
	if _, ok := dotNetMinimum(t); ok {
		return Need{Product: ProductDotNet, Declared: t}, true
	}
	if _, ok := dotNetFxMinimum(t); ok {
		return Need{Product: ProductDotNetFx, Declared: t}, true
	}
	return Need{}, false
}

// IsDotNetStandard reports whether a target framework is a .NET Standard one, which every .NET and .NET Framework of its level runs: a
// version with such a target needs no particular runtime.
func IsDotNetStandard(tfm string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(tfm)), "netstandard")
}

// dotNetMinimum reads netX.Y[-platform] (X >= 5) and netcoreappX.Y.
func dotNetMinimum(t string) ([]int, bool) {
	t = strings.ToLower(t)
	if base, _, found := strings.Cut(t, "-"); found {
		t = base
	}
	var rest string
	switch {
	case strings.HasPrefix(t, "netcoreapp"):
		rest = strings.TrimPrefix(t, "netcoreapp")
	case strings.HasPrefix(t, "net") && strings.Contains(t, "."):
		rest = strings.TrimPrefix(t, "net")
	default:
		return nil, false
	}
	v, ok := segments(rest)
	if !ok || len(v) != 2 || strings.HasPrefix(t, "net") && !strings.HasPrefix(t, "netcoreapp") && v[0] < 5 {
		return nil, false
	}
	return v, true
}

// dotNetFxMinimum reads netXY and netXYZ: net45 is 4.5, net462 4.6.2, net481 4.8.1, net35 3.5.
func dotNetFxMinimum(t string) ([]int, bool) {
	digits, ok := strings.CutPrefix(strings.ToLower(t), "net")
	if !ok || len(digits) < 2 || len(digits) > 3 {
		return nil, false
	}
	v := make([]int, 0, len(digits))
	for _, c := range digits {
		if c < '0' || c > '9' {
			return nil, false
		}
		v = append(v, int(c-'0'))
	}
	if v[0] < 1 {
		return nil, false
	}
	return v, true
}

// javaMinimum reads a Java line's number, digits only: "8", "21"; "0", "1.8" and "17-ea" name no line.
func javaMinimum(declared string) ([]int, bool) {
	if declared == "" || strings.TrimLeft(declared, "0123456789") != "" {
		return nil, false
	}
	n, err := strconv.Atoi(declared)
	if err != nil || n < 1 {
		return nil, false
	}
	return []int{n}, true
}

// lineVersion reads the leading numeric segments of a line's name: "24" is [24], "3.1" [3 1], "3.5-sp1" [3 5].
func lineVersion(name string) ([]int, bool) {
	end := 0
	for end < len(name) && (name[end] >= '0' && name[end] <= '9' || name[end] == '.') {
		end++
	}
	return segments(strings.TrimSuffix(name[:end], "."))
}

func segments(s string) ([]int, bool) {
	if s == "" {
		return nil, false
	}
	parts := strings.Split(s, ".")
	if len(parts) > maxLineSegments {
		return nil, false
	}
	out := make([]int, 0, len(parts))
	for _, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return nil, false
		}
		out = append(out, n)
	}
	return out, true
}

// firstVersion is the first version of a line, its segments padded to x.y.z: "24" is 24.0.0, "2.19" 2.19.0.
func firstVersion(name string) (string, bool) {
	v, ok := lineVersion(name)
	if !ok {
		return "", false
	}
	for len(v) < firstVersionSegments {
		v = append(v, 0)
	}
	parts := make([]string, len(v))
	for i, n := range v {
		parts[i] = strconv.Itoa(n)
	}
	return strings.Join(parts, "."), true
}

// compareSegments orders two segment lists, the shorter padded with zeros.
func compareSegments(a, b []int) int {
	for i := range max(len(a), len(b)) {
		var x, y int
		if i < len(a) {
			x = a[i]
		}
		if i < len(b) {
			y = b[i]
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}

// Day is the day of t in UTC at midnight: the end-of-life data's dates and today are compared as days.
func Day(t time.Time) time.Time {
	y, m, d := t.UTC().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// Supported reports whether a line is supported on the day today: not marked ended, and no end announced or an end after today.
func (l Line) Supported(today time.Time) bool {
	return !l.Ended && (l.EOLFrom.IsZero() || l.EOLFrom.After(Day(today)))
}

// Judge judges a version's needs against the lines of their products on the day today (lines by product).
func Judge(needs []Need, lines map[string][]Line, today time.Time) Judgement {
	var out Judgement
	if len(needs) > maxNeedsPerVersion {
		needs = needs[:maxNeedsPerVersion]
	}
	var names []string
	ended := 0
	for _, n := range needs {
		v := judge(n, lines[n.Product], today)
		out.Verdicts = append(out.Verdicts, v)
		if v.State != StateEndOfLife {
			continue
		}
		ended++
		if v.Since.After(out.Since) {
			out.Since = v.Since
		}
		if !slices.Contains(names, v.Label) {
			names = append(names, v.Label)
		}
	}
	out.EndOfLife = len(needs) > 0 && ended == len(needs)
	if !out.EndOfLife {
		out.Since = time.Time{}
	} else {
		out.Names = strings.Join(names, ", ")
	}
	return out
}

func judge(n Need, lines []Line, today time.Time) Verdict {
	v := Verdict{Product: n.Product, Label: Label(n.Product), Declared: n.Declared, State: StateUnknown}
	p, ok := productOf(n.Product)
	if !ok || len(n.Declared) > maxDeclared {
		return v
	}
	r, ok := p.parse(n.Declared)
	if !ok {
		return v
	}
	admitted := 0
	supported := false
	var since time.Time
	for _, l := range lines {
		if r.names != nil && r.names(l) && !l.Supported(today) {
			v.TargetEndOfLife = l.EOLFrom
		}
		if !r.admits(l) {
			continue
		}
		admitted++
		if l.Supported(today) {
			supported = true
		} else if l.EOLFrom.After(since) {
			since = l.EOLFrom
		}
	}
	switch {
	case admitted == 0 && r.below != nil && len(lines) > 0 && r.below(oldest(lines)):
		// Wholly below the oldest line: every older line of the product ended or never existed (Q-VULN-378), on a day the data does not know.
		v.State = StateEndOfLife
	case admitted == 0:
	case supported:
		v.State = StateSupported
	default:
		v.State, v.Since = StateEndOfLife, since
	}
	return v
}

// oldest is the line of the lowest version; a line whose name is no version is never the oldest unless every line's is not.
func oldest(lines []Line) Line {
	low := lines[0]
	lowV, lowOK := lineVersion(low.Line)
	for _, l := range lines[1:] {
		if v, ok := lineVersion(l.Line); ok && (!lowOK || compareSegments(v, lowV) < 0) {
			low, lowV, lowOK = l, v, true
		}
	}
	return low
}

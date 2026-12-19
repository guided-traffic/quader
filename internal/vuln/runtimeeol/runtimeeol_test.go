package runtimeeol

import (
	"os"
	"strings"
	"testing"
	"time"
)

// fixture reads testdata/products-full.json: a cut of endoflife.date's document of 2026-12-06, of eclipse-temurin's of 2026-12-13, of
// terraform's and opentofu's of 2026-12-14, of Node.js 2 and 3 of 2026-12-16, ended without a day, and of ruby's and php's of 2026-12-19
// (8 KB), with go as a product nobody keeps.
func fixture(t *testing.T) map[string][]Line {
	t.Helper()
	raw, err := os.ReadFile("testdata/products-full.json")
	if err != nil {
		t.Fatal(err)
	}
	lines, err := Decode(raw, Products())
	if err != nil {
		t.Fatal(err)
	}
	return lines
}

var today = time.Date(2026, 12, 6, 15, 4, 5, 0, time.UTC)

func on(s string) time.Time {
	t, err := time.Parse(dayLayout, s)
	if err != nil {
		panic(err)
	}
	return t
}

// TestR_VULN_038_TheVerdictOnARuntime: the rule of Q-VULN-304, option (a): a need is at its end of life when lines of its product run the
// version and none of them is supported today; a declaration no line runs has no verdict. A new format whose runtime is a new product
// adds its row here. Literals and the 5 KB fixture, microseconds.
func TestR_VULN_038_TheVerdictOnARuntime(t *testing.T) {
	lines := fixture(t)
	for _, tc := range []struct {
		need          Need
		state         State
		since, target string
	}{
		// npm engines.node (node-semver, loose).
		{Need{ProductNodeJS, ">=0.10.0"}, StateSupported, "", ""},
		{Need{ProductNodeJS, "^14"}, StateEndOfLife, "2023-04-30", ""},
		{Need{ProductNodeJS, "^14 || ^16"}, StateEndOfLife, "2023-04-30", ""}, // 16 is not in the cut: the admitted lines decide
		{Need{ProductNodeJS, ">=14 <21"}, StateEndOfLife, "2026-04-30", ""},
		{Need{ProductNodeJS, "^20 || ^22"}, StateSupported, "", ""},
		{Need{ProductNodeJS, ">=40"}, StateUnknown, "", ""}, // only a line newer than the data admits it
		// Node.js 2 and 3 (io.js) are ended without a day (Q-VULN-379); 0.10 lies below the oldest line, 2 (Q-VULN-378).
		{Need{ProductNodeJS, "^2"}, StateEndOfLife, "", ""},
		{Need{ProductNodeJS, ">=2 <4"}, StateEndOfLife, "", ""},
		{Need{ProductNodeJS, ">=0.10 <12"}, StateEndOfLife, "2021-04-30", ""},
		{Need{ProductNodeJS, "0.10.x"}, StateEndOfLife, "", ""},
		{Need{ProductNodeJS, "0.10.x || >=24"}, StateSupported, "", ""},
		{Need{ProductNodeJS, "not a range ~~"}, StateUnknown, "", ""},
		// NuGet target frameworks: a newer line runs an older target (Q-VULN-304: Newtonsoft.Json's net6.0 runs on .NET 10).
		{Need{ProductDotNet, "net6.0"}, StateSupported, "", "2024-11-12"},
		{Need{ProductDotNet, "net8.0-windows"}, StateSupported, "", "2026-11-10"},
		{Need{ProductDotNet, "net10.0"}, StateSupported, "", ""},
		{Need{ProductDotNet, "netcoreapp3.1"}, StateSupported, "", "2022-12-13"},
		{Need{ProductDotNet, "net12.0"}, StateUnknown, "", ""},
		{Need{ProductDotNetFx, "net45"}, StateSupported, "", "2016-01-12"},
		{Need{ProductDotNetFx, "net35"}, StateSupported, "", ""},
		{Need{ProductDotNetFx, "net481"}, StateSupported, "", ""},
		// A Java line, judged as a target (R-MVN-023): 22 ended, 25 runs it; the cut's lines are 25, 22 and 8.
		{Need{ProductJava, "8"}, StateSupported, "", ""},
		{Need{ProductJava, "22"}, StateSupported, "", "2024-09-17"},
		{Need{ProductJava, "26"}, StateUnknown, "", ""},
		{Need{ProductJava, "1.8"}, StateUnknown, "", ""},
		// Ansible requires_ansible (PEP 440).
		{Need{ProductAnsibleCore, ">=2.9,<2.11"}, StateEndOfLife, "2022-05-23", ""},
		{Need{ProductAnsibleCore, ">=2.15.0"}, StateSupported, "", ""},
		{Need{ProductAnsibleCore, ">=3.0"}, StateUnknown, "", ""},
		{Need{ProductAnsibleCore, "<2.9"}, StateEndOfLife, "", ""}, // below the oldest line, 2.9
		{Need{ProductAnsibleCore, ">=2.5,<2.9"}, StateEndOfLife, "", ""},
		// A Helm chart's kubeVersion (Q-VULN-340): commas join comparators, as Helm reads them.
		{Need{ProductKubernetes, ">=1.19.0-0"}, StateSupported, "", ""},
		{Need{ProductKubernetes, "<1.20.0-0"}, StateEndOfLife, "2021-10-28", ""},
		{Need{ProductKubernetes, ">=1.16.0-0, <1.30.0-0"}, StateEndOfLife, "2025-02-28", ""},
		{Need{ProductKubernetes, ">= 1.21.0-0 < 1.35.0-0"}, StateEndOfLife, "2026-10-27", ""},
		{Need{ProductKubernetes, "^1.20"}, StateSupported, "", ""},
		{Need{ProductKubernetes, ">=v1.40"}, StateUnknown, "", ""},
		{Need{ProductKubernetes, "<1.16.0-0"}, StateEndOfLife, "", ""}, // below the oldest line, 1.19
		{Need{ProductKubernetes, ">=1.10.0-0, <1.19.0-0"}, StateEndOfLife, "", ""},
		// PyPI Requires-Python (PEP 440, R-PYPI-023): 3.14 is supported, 3.1 and 2.7 ended (the cut's lines).
		{Need{ProductPython, ">=3.9"}, StateSupported, "", ""},
		{Need{ProductPython, "<3.9"}, StateEndOfLife, "2020-01-01", ""},
		{Need{ProductPython, "!=3.9.*"}, StateSupported, "", ""},
		{Need{ProductPython, ">=4"}, StateUnknown, "", ""},
		{Need{ProductPython, "<2.7"}, StateEndOfLife, "", ""}, // below the oldest line, 2.7
		{Need{ProductPython, "==2.6.*"}, StateEndOfLife, "", ""},
		// A Terraform module's required_version (go-version, Q-TF-16): the cut's Terraform lines are 1.17 and 1.16 (supported), 1.5 and
		// 1.0; OpenTofu's 1.13 (supported) and 1.6.
		{Need{ProductTerraform, ">= 1.0"}, StateSupported, "", ""},
		{Need{ProductTerraform, "~> 1.5.0"}, StateEndOfLife, "2024-01-17", ""},
		{Need{ProductTerraform, ">= 1.0, < 1.6, != 1.5.0"}, StateEndOfLife, "2024-01-17", ""},
		{Need{ProductOpenTofu, "~> 1.5.0"}, StateEndOfLife, "", ""}, // wholly below OpenTofu's oldest line, 1.6: no day (Q-VULN-378)
		{Need{ProductOpenTofu, ">= 1.6, < 1.7"}, StateEndOfLife, "2025-01-09", ""},
		{Need{ProductOpenTofu, "<= 1.6.0"}, StateEndOfLife, "2025-01-09", ""}, // 1.6.0 is OpenTofu's: not below
		{Need{ProductOpenTofu, ">= 1.0, < 1.6"}, StateEndOfLife, "", ""},
		{Need{ProductOpenTofu, "= 1.5.7"}, StateEndOfLife, "", ""},
		{Need{ProductOpenTofu, "1.5.7"}, StateEndOfLife, "", ""},
		{Need{ProductOpenTofu, "<1.6.0-0"}, StateEndOfLife, "", ""},
		{Need{ProductOpenTofu, "~> 1.5"}, StateSupported, "", ""}, // 1.x
		{Need{ProductOpenTofu, "~> 1"}, StateSupported, "", ""},
		{Need{ProductOpenTofu, ">= 1.7, < 1.8"}, StateUnknown, "", ""}, // between the cut's lines, not below them
		{Need{ProductTerraform, "~> 0.12.0"}, StateEndOfLife, "", ""},  // Terraform's data begins at 1.0; 0.12 ended
		{Need{ProductTerraform, ">= 9.0"}, StateUnknown, "", ""},
		{Need{ProductOpenTofu, "> 1.4, != 1.5.0"}, StateSupported, "", ""},
		{Need{ProductTerraform, "1.x"}, StateUnknown, "", ""},
		// A gem's required_ruby_version (Gem::Requirement, formats/rubygems.md R-GEMS-025): the cut's Ruby lines are 4.0 and 3.3
		// (supported), 3.2 and 2.7.
		{Need{ProductRuby, ">= 3.2"}, StateSupported, "", ""},
		{Need{ProductRuby, "< 4.1.dev, >= 3.2"}, StateSupported, "", ""},
		{Need{ProductRuby, "~> 2.7"}, StateEndOfLife, "2023-03-31", ""},
		{Need{ProductRuby, ">= 2.7, < 3.3"}, StateEndOfLife, "2026-04-01", ""},
		{Need{ProductRuby, "~> 3.2.0"}, StateEndOfLife, "2026-04-01", ""},
		{Need{ProductRuby, "< 2.5"}, StateEndOfLife, "", ""}, // below the oldest line, 2.7
		{Need{ProductRuby, ">= 5.0"}, StateUnknown, "", ""},
		{Need{ProductRuby, "=> 2.7"}, StateUnknown, "", ""},
		// A Composer version's require.php (composer/semver, Q-COMPOSER-28): the cut's PHP lines are 8.4 and 8.2 (supported on the day),
		// 8.1 and 7.4.
		{Need{ProductPHP, ">=8.1"}, StateSupported, "", ""},
		{Need{ProductPHP, "^7.4 || ^8.0"}, StateSupported, "", ""},
		{Need{ProductPHP, "^7.4"}, StateEndOfLife, "2022-11-28", ""},
		{Need{ProductPHP, "~8.1.0"}, StateEndOfLife, "2025-12-31", ""},
		{Need{ProductPHP, ">=7.1 <7.4"}, StateEndOfLife, "", ""}, // below the oldest line, 7.4
		{Need{ProductPHP, ">=9"}, StateUnknown, "", ""},
		// A product the table does not know has no verdict.
		{Need{"go", ">=1.21"}, StateUnknown, "", ""},
	} {
		v := judge(tc.need, lines[tc.need.Product], today)
		if v.State != tc.state || fmtDay(v.Since) != tc.since || fmtDay(v.TargetEndOfLife) != tc.target {
			t.Errorf("%+v: %s since %q target %q, want %s since %q target %q", tc.need, v.State, fmtDay(v.Since), fmtDay(v.TargetEndOfLife), tc.state, tc.since, tc.target)
		}
	}
	if l := Label(ProductJava); l != "Java" {
		t.Errorf("eclipse-temurin is shown as %q", l)
	}
}

func fmtDay(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format(dayLayout)
}

// TestR_VULN_038_AVersionIsAtItsEndOfLifeWhenNoNeedRuns: a version's verdict over its needs: every need at its end of life caps it; one
// supported or one without a verdict does not; no need is no end of life. Microseconds.
func TestR_VULN_038_AVersionIsAtItsEndOfLifeWhenNoNeedRuns(t *testing.T) {
	lines := fixture(t)
	j := Judge([]Need{{ProductNodeJS, "^14"}}, lines, today)
	if !j.EndOfLife || fmtDay(j.Since) != "2023-04-30" || j.Names != "Node.js" || len(j.Verdicts) != 1 || j.Verdicts[0].Label != "Node.js" {
		t.Fatalf("^14: %+v", j)
	}
	if j := Judge([]Need{{ProductDotNet, "net6.0"}, {ProductDotNetFx, "net45"}}, lines, today); j.EndOfLife || !j.Since.IsZero() || j.Names != "" {
		t.Fatalf("two supported targets: %+v", j)
	}
	if j := Judge([]Need{{ProductAnsibleCore, ">=2.9,<2.11"}, {ProductAnsibleCore, ">=3.0"}}, lines, today); j.EndOfLife {
		t.Fatalf("an unknown need capped: %+v", j)
	}
	if j := Judge(nil, lines, today); j.EndOfLife || len(j.Verdicts) != 0 {
		t.Fatalf("no need: %+v", j)
	}
	// No data yet: every need is unknown, nothing is capped.
	if j := Judge([]Need{{ProductNodeJS, "^14"}}, nil, today); j.EndOfLife || j.Verdicts[0].State != StateUnknown {
		t.Fatalf("no data: %+v", j)
	}
}

// TestR_VULN_038_AModuleThatOnlyEndedTerraformLinesRunIsAtItsEndOfLife: a module's required_version is a need of Terraform and one of
// OpenTofu (Q-TF-16). A constraint wholly below a product's oldest line runs on no supported release of it, so it caps with the other
// product's ended lines; one above the newest line stays unknown (Q-VULN-378). The lines of the measured file of 2026-12-16 as literals,
// microseconds.
func TestR_VULN_038_AModuleThatOnlyEndedTerraformLinesRunIsAtItsEndOfLife(t *testing.T) {
	line := func(product, name, ended, latest string) Line {
		l := Line{Product: product, Line: name, Latest: latest}
		if ended != "" {
			l.EOLFrom = on(ended)
		}
		return l
	}
	lines := map[string][]Line{
		ProductTerraform: {
			line(ProductTerraform, "1.17", "", "1.17.3"),
			line(ProductTerraform, "1.15", "2026-10-21", "1.15.9"),
			line(ProductTerraform, "1.6", "2024-04-10", "1.6.6"),
			line(ProductTerraform, "1.5", "2024-01-17", "1.5.7"),
			line(ProductTerraform, "1.0", "2022-05-18", "1.0.11"),
		},
		ProductOpenTofu: {
			line(ProductOpenTofu, "1.13", "2027-08-01", "1.13.11"),
			line(ProductOpenTofu, "1.7", "2025-06-24", "1.7.10"),
			line(ProductOpenTofu, "1.6", "2025-01-09", "1.6.3"),
		},
	}
	module := func(declared string) []Need {
		return []Need{{ProductTerraform, declared}, {ProductOpenTofu, declared}}
	}
	for _, tc := range []struct {
		declared            string
		endOfLife           bool
		since, names        string
		terraform, opentofu State
	}{
		{"~> 1.5.0", true, "2024-01-17", "Terraform, OpenTofu", StateEndOfLife, StateEndOfLife},
		{"~> 0.12.0", true, "", "Terraform, OpenTofu", StateEndOfLife, StateEndOfLife},
		{">= 1.0, < 1.7", true, "2025-01-09", "Terraform, OpenTofu", StateEndOfLife, StateEndOfLife},
		{">= 1.6", false, "", "", StateSupported, StateSupported},
		{"~> 1.15", false, "", "", StateSupported, StateUnknown}, // above OpenTofu's newest line: unknown, never a cap
		{">= 9.0", false, "", "", StateUnknown, StateUnknown},
	} {
		j := Judge(module(tc.declared), lines, today)
		if j.EndOfLife != tc.endOfLife || fmtDay(j.Since) != tc.since || j.Names != tc.names || len(j.Verdicts) != 2 ||
			j.Verdicts[0].State != tc.terraform || j.Verdicts[1].State != tc.opentofu {
			t.Errorf("%s: %+v", tc.declared, j)
		}
	}
}

// TestR_VULN_038_ADayPassesWithoutANewDownload: a line ends on its day by the server's clock, with the data unchanged. Microseconds.
func TestR_VULN_038_ADayPassesWithoutANewDownload(t *testing.T) {
	lines := map[string][]Line{ProductNodeJS: {{Product: ProductNodeJS, Line: "24", EOLFrom: on("2028-04-30"), Latest: "24.23.0"}}}
	need := []Need{{ProductNodeJS, "^24"}}
	if Judge(need, lines, on("2028-04-29").Add(23*time.Hour)).EndOfLife {
		t.Fatal("ended the day before")
	}
	if j := Judge(need, lines, on("2028-04-30")); !j.EndOfLife || fmtDay(j.Since) != "2028-04-30" {
		t.Fatalf("on its day: %+v", j)
	}
	// A line the data marks ended without a day has ended on every day (Q-VULN-379).
	ended := map[string][]Line{ProductNodeJS: {{Product: ProductNodeJS, Line: "3", Ended: true, Latest: "3.3.1"}}}
	if j := Judge([]Need{{ProductNodeJS, "^3"}}, ended, on("2015-09-01")); !j.EndOfLife || !j.Since.IsZero() {
		t.Fatalf("a line ended without a day: %+v", j)
	}
}

// TestR_VULN_038_TheTargetFrameworksOfNuGet: which target frameworks need which runtime; .NET Standard needs none. Microseconds.
func TestR_VULN_038_TheTargetFrameworksOfNuGet(t *testing.T) {
	for tfm, want := range map[string]string{
		"net6.0": ProductDotNet, "NET8.0": ProductDotNet, "net9.0-android": ProductDotNet, "netcoreapp2.1": ProductDotNet,
		"net45": ProductDotNetFx, "net462": ProductDotNetFx, "net20": ProductDotNetFx,
		"netstandard2.0": "", "portable-net45+win8": "", "monoandroid10": "", "uap10.0": "", "net4.5": "", "net": "", "net5": "",
	} {
		n, ok := DotNetNeed(tfm)
		if got := map[bool]string{true: n.Product}[ok]; got != want {
			t.Errorf("%s: %q, want %q", tfm, got, want)
		}
	}
	if !IsDotNetStandard("netstandard1.3") || IsDotNetStandard("net8.0") {
		t.Error("netstandard")
	}
}

// TestR_VULN_056_TheDocumentIsReadWithinItsBounds: the kept products' lines, a product missing, a damaged release and a bound crossed
// refuse the document as a whole; a product nobody keeps is not read. The fixture and a few hundred bytes, milliseconds.
func TestR_VULN_056_TheDocumentIsReadWithinItsBounds(t *testing.T) {
	lines := fixture(t)
	if len(lines) != 13 || len(lines[ProductPHP]) != 4 || len(lines[ProductNodeJS]) != 11 || len(lines[ProductRuby]) != 4 || len(lines[ProductPython]) != 3 || len(lines[ProductJava]) != 3 || len(lines[ProductTerraform]) != 4 ||
		len(lines[ProductOpenTofu]) != 2 || lines["go"] != nil {
		t.Fatalf("the products: %d, nodejs %d", len(lines), len(lines[ProductNodeJS]))
	}
	if u := lines[ProductUbuntu][2]; u.Line != "22.04" || u.Codename != "Jammy Jellyfish" || lines[ProductKubernetes][0].Codename != "" {
		t.Fatalf("the codenames: %+v", u)
	}
	n24 := lines[ProductNodeJS][1]
	if n24.Line != "24" || fmtDay(n24.EOLFrom) != "2028-04-30" || fmtDay(n24.ReleaseDate) != "2025-05-06" || n24.Latest == "" {
		t.Fatalf("node 24: %+v", n24)
	}
	if n3, n14 := lines[ProductNodeJS][9], lines[ProductNodeJS][4]; n3.Line != "3" || !n3.Ended || !n3.EOLFrom.IsZero() || n14.Ended {
		t.Fatalf("a line ended without a day: %+v, %+v", n3, n14)
	}
	fx := lines[ProductDotNetFx][0]
	if fx.Line != "4.8.1" || !fx.EOLFrom.IsZero() || fx.Latest != "" {
		t.Fatalf("dotnetfx 4.8.1: %+v", fx)
	}
	doc := func(releases string) []byte {
		var b strings.Builder
		b.WriteString(`{"result":[{"name":"other","releases":"not read"}`)
		for _, p := range Products() {
			r := `[{"name":"1","releaseDate":"2020-01-01","eolFrom":null,"latest":null}]`
			if p == ProductNodeJS {
				r = releases
			}
			b.WriteString(`,{"name":"` + p + `","releases":` + r + `}`)
		}
		b.WriteString(`]}`)
		return []byte(b.String())
	}
	if _, err := Decode(doc(`[{"name":"24","releaseDate":"2025-05-06","eolFrom":"2028-04-30","latest":{"name":"24.23.0"}}]`), Products()); err != nil {
		t.Fatalf("a valid document: %v", err)
	}
	for name, bad := range map[string][]byte{
		"a missing product":  []byte(`{"result":[{"name":"nodejs","releases":[{"name":"24","releaseDate":"2025-05-06","eolFrom":null}]}]}`),
		"no result":          []byte(`{"total":0}`),
		"a line's name":      doc(`[{"name":"<b>","releaseDate":"2025-05-06","eolFrom":null}]`),
		"a date":             doc(`[{"name":"24","releaseDate":"2025-05-06","eolFrom":"soon"}]`),
		"a line twice":       doc(`[{"name":"24","releaseDate":"2025-05-06","eolFrom":null},{"name":"24","releaseDate":"2025-05-06","eolFrom":null}]`),
		"no release":         doc(`[]`),
		"an empty latest":    doc(`[{"name":"24","releaseDate":"2025-05-06","eolFrom":null,"latest":{"name":""}}]`),
		"an isEol":           doc(`[{"name":"24","releaseDate":"2025-05-06","eolFrom":null,"isEol":"yes"}]`),
		"too many releases":  doc("[" + strings.Repeat(`{"name":"x"},`, MaxReleases) + `{"name":"x"}]`),
		"not JSON":           []byte(`{"result":[`),
		"beyond the bytes":   make([]byte, MaxDumpBytes+1),
		"too many products":  []byte(`{"result":[` + strings.Repeat(`{"name":"p"},`, MaxProducts) + `{"name":"p"}]}`),
		"a product twice":    []byte(strings.Replace(string(doc(`[{"name":"24","releaseDate":"2025-05-06","eolFrom":null}]`)), `{"name":"other"`, `{"name":"nodejs","releases":[{"name":"1","releaseDate":"2020-01-01"}]},{"name":"other"`, 1)),
		"too deeply nested":  []byte(strings.Repeat("[", 100) + strings.Repeat("]", 100)),
		"a release not read": doc(`{"name":"24"}`),
		"a codename":         doc(`[{"name":"24","releaseDate":"2025-05-06","eolFrom":null,"codename":"` + strings.Repeat("x", 65) + `"}]`),
	} {
		if _, err := Decode(bad, Products()); err == nil {
			t.Errorf("%s: decoded", name)
		}
	}
}

// TestR_VULN_056_ASuiteIsJudgedByTheReleaseItsCodenameNames: a Debian repository's suite names a release of Debian or Ubuntu by its
// codename, a suffix of updates, security or backports included; an own name, a suite of no released codename and no data have no fact.
// The 5 KB fixture, microseconds.
func TestR_VULN_056_ASuiteIsJudgedByTheReleaseItsCodenameNames(t *testing.T) {
	lines := fixture(t)
	for _, tc := range []struct {
		suite, product, release string
		state                   State
		since                   string
	}{
		{"bookworm", ProductDebian, "12", StateSupported, ""},
		{"bookworm-security", ProductDebian, "12", StateSupported, ""},
		{"Bullseye-backports", ProductDebian, "11", StateEndOfLife, "2026-08-31"},
		{"buster/updates", ProductDebian, "10", StateEndOfLife, "2024-06-30"},
		{"jammy-updates", ProductUbuntu, "22.04", StateSupported, ""},
		{"noble", ProductUbuntu, "24.04", StateSupported, ""},
		{"focal", ProductUbuntu, "20.04", StateEndOfLife, "2025-05-31"},
	} {
		v, ok := SuiteVerdict(tc.suite, lines, today)
		if !ok || v.Product != tc.product || v.Release != tc.release || v.State != tc.state || fmtDay(v.Since) != tc.since ||
			v.Declared != tc.suite || !v.TargetEndOfLife.IsZero() {
			t.Errorf("%s: %+v (%v)", tc.suite, v, ok)
		}
	}
	for _, suite := range []string{"stable", "internal", "forky", "sid", "main-2", "x", "release2", ""} {
		if v, ok := SuiteVerdict(suite, lines, today); ok {
			t.Errorf("%q has a fact: %+v", suite, v)
		}
	}
	if _, ok := SuiteVerdict("bookworm", nil, today); ok {
		t.Error("a fact without data")
	}
}

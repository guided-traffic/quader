package hexver

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
)

// elixirCase is one line of testdata/elixir.txt: a line of cases.txt and Elixir 1.20.5's verdict on it.
type elixirCase struct {
	kind   string
	args   []string
	result []string
}

func elixirCases(t testing.TB, kind string) []elixirCase {
	t.Helper()
	f, err := os.Open("testdata/elixir.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	argc := map[string]int{"version": 1, "compare": 2, "requirement": 1, "match": 2}
	var out []elixirCase
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Split(sc.Text(), "\t")
		n, ok := argc[fields[0]]
		if !ok || len(fields) < n+2 {
			t.Fatalf("line %q", sc.Text())
		}
		if fields[0] == kind {
			out = append(out, elixirCase{kind: kind, args: fields[1 : n+1], result: fields[n+1:]})
		}
	}
	if len(out) == 0 {
		t.Fatalf("no %s case", kind)
	}
	return out
}

// usesBang is a requirement with "!=" or "!", which Elixir reads and this package refuses (Q-HEX-51).
func usesBang(r string) bool { return strings.Contains(r, "!") }

func preOf(v Version) string {
	if len(v.Pre) == 0 {
		return "-"
	}
	parts := make([]string, len(v.Pre))
	for i, id := range v.Pre {
		if id.IsNum {
			parts[i] = fmt.Sprintf("n%d", id.Num)
		} else {
			parts[i] = "s" + id.Text
		}
	}
	return strings.Join(parts, ".")
}

// R-HEX-003: every version of Elixir's own tests of Version.parse/1 and to_string/1 (version_test.exs at v1.20.5) and the cases
// beyond them read as Elixir 1.20.5 reads them: the verdict, the numbers, the identifiers as numbers or text, the build metadata and
// the string written back.
func TestR_HEX_003_VersionsReadAsElixirReadsThem(t *testing.T) {
	for _, c := range elixirCases(t, "version") {
		s := c.args[0]
		v, err := Parse(s)
		if c.result[0] == "error" {
			if !errors.Is(err, ErrVersion) {
				t.Errorf("%q: read %+v, Elixir refuses it", s, v)
			}
			continue
		}
		if err != nil {
			t.Errorf("%q: %v", s, err)
			continue
		}
		got := []string{"ok", fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch), preOf(v), v.Build, v.String()}
		if got[3] == "" {
			got[3] = "-"
		}
		if strings.Join(got, "\t") != strings.Join(c.result, "\t") {
			t.Errorf("%q: %q, Elixir %q", s, got, c.result)
		}
	}
}

// R-HEX-003: Version.compare/2 of Elixir's tests and the cases beyond them, and hex.pm's sort key in the same order: a pre-release
// before its release, numbers by value and before text, build metadata ignored.
func TestR_HEX_003_VersionsCompareAsElixirComparesThem(t *testing.T) {
	var all []Version
	for _, c := range elixirCases(t, "compare") {
		a, errA := Parse(c.args[0])
		b, errB := Parse(c.args[1])
		if c.result[0] == "error" {
			if errA == nil && errB == nil {
				t.Errorf("%q, %q: both read, Elixir refuses one", c.args[0], c.args[1])
			}
			continue
		}
		if errA != nil || errB != nil {
			t.Errorf("%q, %q: %v, %v", c.args[0], c.args[1], errA, errB)
			continue
		}
		want := map[string]int{"lt": -1, "eq": 0, "gt": 1}[c.result[0]]
		if got := Compare(a, b); got != want {
			t.Errorf("Compare(%q, %q) = %d, Elixir %s", c.args[0], c.args[1], got, c.result[0])
		}
		all = append(all, a, b)
	}
	for _, a := range all {
		for _, b := range all {
			if got, want := bytes.Compare(Precedence(a), Precedence(b)), Compare(a, b); got != want {
				t.Fatalf("Precedence(%s) against Precedence(%s) is %d, Compare %d", a, b, got, want)
			}
		}
	}
}

// R-HEX-003: every requirement of Elixir's tests of the lexer and of Version.parse_requirement/1 and the cases beyond them reads as
// Elixir 1.20.5 reads it, and every match of its tests of Version.match?/3 (==, >, >=, <, <=, ~> with two and three parts, and, or,
// allow_pre) decides as Elixir decides it, with Elixir's default allow_pre true and Hex's false. The one difference is Q-HEX-51's:
// a requirement with "!=" or "!" is refused.
func TestR_HEX_003_RequirementsMatchAsElixirMatchesThem(t *testing.T) {
	for _, c := range elixirCases(t, "requirement") {
		r := c.args[0]
		_, err := ParseRequirement(r)
		want := c.result[0] == "ok" && !usesBang(r)
		if (err == nil) != want {
			t.Errorf("ParseRequirement(%q): %v, Elixir %s", r, err, c.result[0])
		}
	}
	for _, c := range elixirCases(t, "match") {
		vs, rs := c.args[0], c.args[1]
		v, errV := Parse(vs)
		r, errR := ParseRequirement(rs)
		if c.result[0] == "error" || usesBang(rs) {
			if errV == nil && errR == nil {
				t.Errorf("%q against %q: both read, Elixir %s", vs, rs, c.result[0])
			}
			continue
		}
		if errV != nil || errR != nil {
			t.Errorf("%q against %q: %v, %v", vs, rs, errV, errR)
			continue
		}
		for i, allowPre := range []bool{true, false} {
			if got := r.Match(v, allowPre); fmt.Sprint(got) != c.result[i] {
				t.Errorf("%q against %q, allow_pre %v: %v, Elixir %s", vs, rs, allowPre, got, c.result[i])
			}
		}
		if r.String() != rs {
			t.Errorf("String() = %q, written %q", r.String(), rs)
		}
	}
}

// R-HEX-003: what Hex's client does not read is refused, though Elixir reads it (Q-HEX-51): "!=" and "!", and a requirement longer
// than hex.pm's 255 bytes.
func TestR_HEX_003_ARequirementHexDoesNotReadIsRefused(t *testing.T) {
	long := ">= 1.0.0" + strings.Repeat(" ", MaxRequirementBytes-len(">= 1.0.0"))
	if _, err := ParseRequirement(long); err != nil {
		t.Errorf("%d bytes: %v", len(long), err)
	}
	for _, r := range []string{"!= 1.0.0", "!1.0.0", ">= 1.0.0 and != 1.2.0", long + " "} {
		if _, err := ParseRequirement(r); !errors.Is(err, ErrRequirement) {
			t.Errorf("ParseRequirement(%.40q…): %v", r, err)
		}
	}
	// "~>" admits the clauses of R-HEX-003's two examples and nothing past them.
	for _, c := range []struct {
		req, in, out string
	}{{"~> 1.4", "1.4.0", "2.0.0"}, {"~> 1.4", "1.99.99", "1.3.9"}, {"~> 1.4.2", "1.4.2", "1.5.0"}, {"~> 1.4.2", "1.4.99", "1.4.1"}} {
		r, err := ParseRequirement(c.req)
		if err != nil {
			t.Fatal(err)
		}
		if !r.Match(mustParse(t, c.in), false) || r.Match(mustParse(t, c.out), false) {
			t.Errorf("%s: %s in, %s out", c.req, c.in, c.out)
		}
	}
}

func mustParse(t *testing.T, s string) Version {
	t.Helper()
	v, err := Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// R-HEX-003: a release's version is hex.pm's (Q-HEX-50): no build metadata, a pre-release of at most 64 bytes.
func TestR_HEX_003_AReleasesVersionIsHexPms(t *testing.T) {
	pre64 := "1.0.0-" + strings.Repeat("a", MaxPreReleaseBytes)
	for _, s := range []string{"1.4.4", "1.0.0-rc.1", pre64, "99999999999999.99999999999999.99999999999999"} {
		if _, err := CheckRelease(s); err != nil {
			t.Errorf("%q: %v", s, err)
		}
	}
	for _, s := range []string{"1.4.4+build", "1.0.0-rc.1+b", pre64 + "a", "1.0.0-a." + strings.Repeat("1", 14) + "." + strings.Repeat("b", 50), "1.4", "v1.4.4"} {
		if _, err := CheckRelease(s); !errors.Is(err, ErrVersion) {
			t.Errorf("%q: %v", s, err)
		}
	}
}

// R-HEX-003: a name by hex.pm's rule, at its bounds, and hex.pm's reserved names: a valid name, refused for a new package
// (Q-HEX-52).
func TestR_HEX_003_NamesByHexPmsRule(t *testing.T) {
	cases := []struct {
		name  string
		valid bool
	}{
		{"jason", true},
		{"ab", true},
		{"a1", true},
		{"phoenix_live_view", true},
		{"a_b_c", true},
		{"x" + strings.Repeat("9", 62), true},
		{"a", false},
		{"", false},
		{"x" + strings.Repeat("9", 63), false},
		{"Jason", false},
		{"jaSon", false},
		{"1ab", false},
		{"_ab", false},
		{"ab_", false},
		{"a-b", false},
		{"a.b", false},
		{"a b", false},
		{"jäson", false},
		{"ab\n", false},
	}
	for _, c := range cases {
		if err := ValidName(c.name); (err == nil) != c.valid {
			t.Errorf("ValidName(%q) = %v", c.name, err)
		}
		if err := CheckNewName(c.name); (err == nil) != c.valid {
			t.Errorf("CheckNewName(%q) = %v", c.name, err)
		}
	}
	for _, n := range []string{"elixir", "mix", "kernel", "stdlib", "hex", "rebar3", "gleam", "con", "lpt9", "www", "myapp", "api", "static", "gen_http"} {
		if ValidName(n) != nil || !Reserved(n) || !errors.Is(CheckNewName(n), ErrName) {
			t.Errorf("%q: valid %v, reserved %v", n, ValidName(n), Reserved(n))
		}
	}
	n := 0
	for _, g := range hexpmReserved {
		for _, name := range strings.Fields(g) {
			if !Reserved(name) {
				t.Errorf("%q is not reserved", name)
			}
			n++
		}
	}
	if n != 109 {
		t.Errorf("%d names in hex.pm's groups, 109 with typer and dialyzer twice", n)
	}
	// hex.pm still lists names of an older rule (Q-HEX-53): a route and a remote read them, a publish makes none.
	for _, n := range []string{"addressBook", "kavaCosmosApiClient", "exBankID", "yEnc", "wax_", "t__"} {
		if ValidLegacyName(n) != nil || ValidName(n) == nil {
			t.Errorf("%q: legacy %v, new %v", n, ValidLegacyName(n), ValidName(n))
		}
	}
	for _, c := range cases {
		if c.valid && ValidLegacyName(c.name) != nil {
			t.Errorf("ValidLegacyName(%q) = %v", c.name, ValidLegacyName(c.name))
		}
	}
	for _, n := range []string{"a", "Ab", "1ab", "_ab", "a-b", "a.b", "jäson", "x" + strings.Repeat("Z", 63)} {
		if ValidLegacyName(n) == nil {
			t.Errorf("ValidLegacyName(%q) took it", n)
		}
	}
}

// R-HEX-003: the application's names Mix 1.20 and rebar3 build, and PlainApp for those both languages read without quotes. Microseconds.
func TestR_HEX_003_AnApplicationsNameIsOneWord(t *testing.T) {
	for app, plain := range map[string]bool{
		"jason": true, "a": true, "wax_": true, "yEnc": true, "x" + strings.Repeat("y", 254): true,
		"MyApp": false, "my-app": false, "my.app": false, "my@app": false,
	} {
		if err := ValidApp(app); err != nil || PlainApp(app) != plain {
			t.Errorf("%q: %v, plain %v, want %v", app, err, PlainApp(app), plain)
		}
	}
	for _, app := range []string{"", "1app", "_app", "my app", "my,app", `my"app`, "my'app", "my{app", "my]app", "my#app", "my\\app", "my\napp", "jäson", "x" + strings.Repeat("y", 255)} {
		if err := ValidApp(app); !errors.Is(err, ErrApp) || PlainApp(app) && len(app) < 256 {
			t.Errorf("%q: %v, want ErrApp", app, err)
		}
	}
}

// hexpmReserved are the groups of @reserved_names of hex.pm's lib/hexpm/repository/package.ex at 288b29d6f772, as written there.
var hexpmReserved = []string{
	"eex elixir elixirc ex_unit iex logger mix",
	`otp asn1 common_test compiler crypto debugger dialyzer diameter
    edoc eldap erl_docgen erl_interface erts et eunit ftp hipe
    inets jinterface kernel megaco mnesia observer odbc os_mon
    parsetools public_key reltool runtime_tools sasl snmp ssh
    ssl stdlib syntax_tools toolbar tools typer wx xmerl`,
	"tftp httpc httpd",
	"erlang typer to_erl run_erl escript erlc erl epmd dialyzer ct_run rebar rebar3 hex hexpm mix_hex flock phx gleam",
	"net http net_http gen_http",
	`nul con prn aux com1 com2 com3 com4 com5 com6 com7 com8 com9 lpt1 lpt2
    lpt3 lpt4 lpt5 lpt6 lpt7 lpt8 lpt9`,
	"package organization www myapp lock locked all assets",
	"api docs preview search staging stats static",
}

// FuzzR_HEX_003_ParseRequirement holds the requirement reader to its bounds and its own reading: whatever it takes is at most
// 255 bytes, is written back as it came, has comparisons whose versions read again as written, and matches without a panic.
func FuzzR_HEX_003_ParseRequirement(f *testing.F) {
	for _, c := range []string{
		"~> 1.4", "~> 1.0 or ~> 2.0", ">= 2.0.0 and < 2.1.0", "== 1.0.0-rc.1+b", "1.2.3", "!= 1.0.0", "~> 1.11-dev",
		"< 0.2.0 and >= 0.1.0 or >= 0.7.0", "    >     2.4.0", "== == 1.0.0", ">>=",
	} {
		f.Add(c, "1.4.4")
	}
	f.Fuzz(func(t *testing.T, s, version string) {
		r, err := ParseRequirement(s)
		if err != nil {
			return
		}
		if len(s) > MaxRequirementBytes || r.String() != s || len(r.Any) == 0 {
			t.Fatalf("%q read as %+v", s, r)
		}
		for _, g := range r.Any {
			for _, c := range g {
				text := c.Version.String()
				if !c.HasPatch {
					text = strings.Replace(text, fmt.Sprintf("%d.%d.0", c.Version.Major, c.Version.Minor),
						fmt.Sprintf("%d.%d", c.Version.Major, c.Version.Minor), 1)
				}
				if !strings.Contains(s, text) {
					t.Fatalf("%q: the operand %q is not in it", s, text)
				}
			}
		}
		if v, err := Parse(version); err == nil {
			_ = r.Match(v, false)
			_ = r.Match(v, true)
		}
	})
}

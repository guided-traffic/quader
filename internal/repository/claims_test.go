package repository

import (
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// npmNames is the name rule of npm-like formats: names compare as written, so a
// pattern and a name are folded by doing nothing (R-AUTHZ-005).
type npmNames struct{}

func (npmNames) Normalize(name string) (string, bool) { return name, name != "" }

// npmCatalog holds a format with npm's name semantics, scoped names and priority
// members, registered the way a real format registers itself. R-NPM-033 is tested
// against it because the repository model cannot import the npm format.
func npmCatalog() *catalog.Registry {
	r := catalog.NewRegistry()
	r.Register(scopedEntry("npmlike"))
	r.Register(catalog.Entry{Facts: catalog.Facts{
		ID: "pathfmt", Classes: []Class{Local, Remote, Virtual}, Layout: "pathfmt", ProtocolBasePath: "/files/{project}/{key}/",
		PatternSubject: SubjectPath,
	}})
	return r
}

// scopedEntry is a format with package names whose virtual repositories serve their remote members by two lists, as Debian's do.
func scopedEntry(id catalog.ID) catalog.Entry {
	return catalog.Entry{Facts: catalog.Facts{
		ID: id, Classes: []Class{Local, Remote, Virtual}, Layout: string(id), ProtocolBasePath: "/api/" + string(id) + "/{project}/{key}/",
		PatternSubject: SubjectName, PackageNames: true, PriorityMembers: true, PinsAndClaims: true,
		SettingsSchema: []byte(`{"type":"object","additionalProperties":false,"properties":{"label":{"type":"string"},
			"suites":{"type":"array","default":[],"items":{"type":"string"}},"components":{"type":"array","default":["main"],"items":{"type":"string"}}}}`),
		NameScope: []string{"suites", "components"},
	}, Names: npmNames{}}
}

// scopedCatalog is a catalog of that format alone.
func scopedCatalog(id catalog.ID) *catalog.Registry {
	r := catalog.NewRegistry()
	r.Register(scopedEntry(id))
	return r
}

func mustPattern(t *testing.T, p string) ClaimPattern {
	t.Helper()
	c, err := ParseClaimPattern(p)
	if err != nil {
		t.Fatalf("ParseClaimPattern(%q): %v", p, err)
	}
	return c
}

func TestClaimPatternForms(t *testing.T) {
	valid := map[string]string{ // pattern -> the folded form that is stored
		"left-pad":        "left-pad",
		"@acme/util":      "@acme/util",
		"@acme/*":         "@acme/*",
		"@acme/**":        "@acme/**",
		"acme-*":          "acme-*",
		"*":               "*",
		"**":              "**",
		"***":             "**",
		`a\*b`:            `a\*b`,
		`a\?b*`:           `a\?b*`,
		`a\\b`:            `a\\b`,
		"Acme.Internal.*": "Acme.Internal.*",
	}
	for in, want := range valid {
		t.Run("R-REPO-023 accepts "+in, func(t *testing.T) {
			if got := mustPattern(t, in).String(); got != want {
				t.Fatalf("String() = %q, want %q", got, want)
			}
		})
	}
	for _, in := range []string{
		"", "@*/*", "a*b", "*a", "a?b", "?", "a/*/b", "*/x", "a**b", `a\`, "@acme/*x", "a\x01*",
	} {
		t.Run("R-REPO-023 R-NPM-033 refuses "+in, func(t *testing.T) {
			if _, err := ParseClaimPattern(in); err == nil {
				t.Fatalf("%q was accepted; claim and pin-rule patterns are an exact name or a literal and one trailing * or **", in)
			}
		})
	}
	t.Run("R-REPO-023 a pattern has at most 1024 bytes", func(t *testing.T) {
		for _, in := range []string{strings.Repeat("a", 1024), strings.Repeat("a", 1022) + "**", strings.Repeat("\U00010348", 256)} {
			if _, err := ParseClaimPattern(in); err != nil {
				t.Errorf("a pattern of %d bytes is refused: %v", len(in), err)
			}
		}
		for _, in := range []string{strings.Repeat("a", 1025), strings.Repeat("\U00010348", 257)} {
			if _, err := ParseClaimPattern(in); err == nil || !strings.Contains(err.Error(), "at most 1024 bytes") {
				t.Errorf("a pattern of %d bytes: %v, want the refusal that names 1024 bytes", len(in), err)
			}
		}
	})
}

// TestR_REPO_023_AClaimMatchesAsThePatternItIs: the direct comparison of a claim and the lookup of the index answer what the matcher of
// R-AUTHZ-005 answers, over every pattern of up to three letters and every name of up to four of an alphabet with "/", a letter of two
// bytes and an escaped "*". About 87,000 pairs, tens of milliseconds.
func TestR_REPO_023_AClaimMatchesAsThePatternItIs(t *testing.T) {
	words := []string{""}
	for from := 0; len(words) < 341; {
		to := len(words)
		for _, w := range words[from:to] {
			for _, c := range []string{"a", "/", "ä", "*"} {
				words = append(words, w+c)
			}
		}
		from = to
	}
	type compiled struct {
		claim ClaimPattern
		pat   *Pattern
	}
	var all []compiled
	var index patSet[int]
	for _, w := range words[:85] {
		for _, wild := range []string{"", "*", "**"} {
			raw := strings.ReplaceAll(w, "*", `\*`) + wild
			if raw == "" {
				continue
			}
			pat, err := CompilePattern(SubjectName, raw)
			if err != nil {
				t.Fatalf("CompilePattern(%q): %v", raw, err)
			}
			index.add(mustPattern(t, raw), len(all))
			all = append(all, compiled{mustPattern(t, raw), pat})
		}
	}
	for _, name := range words[1:] {
		var want []int
		for i, c := range all {
			got := c.claim.Match(name)
			if got != c.pat.Match(name) {
				t.Fatalf("%q covers %q: %v, the matcher says %v", c.claim, name, got, !got)
			}
			if got {
				want = append(want, i)
			}
		}
		var found []int
		for _, e := range index.matches(name) {
			found = append(found, e.val)
		}
		slices.Sort(found)
		if !slices.Equal(found, want) {
			t.Fatalf("the index finds %v for %q, want %v", found, name, want)
		}
	}
}

// TestR_REPO_023_ANameNoClaimHoldsIsRefusedWithItsReason: the first publish of a name whose exact claim is longer than a pattern may be
// is refused as invalid with a sentence that names the bound, with local.autoClaim on and off alike and before any statement (the
// transaction is nil): by the length of its claim, in which a "*" of the name counts twice. Microseconds.
func TestR_REPO_023_ANameNoClaimHoldsIsRefusedWithItsReason(t *testing.T) {
	rt := &Routing{cat: npmCatalog()}
	for _, autoClaim := range []bool{true, false} {
		local := Repository{Format: "npmlike", Class: Local, autoClaim: autoClaim}
		for _, name := range []string{strings.Repeat("a", 1025), strings.Repeat("*", 513)} {
			_, err := rt.AutoClaim(t.Context(), nil, local, name, OwnName, Caller{}, ShadowBasis{})
			e, ok := errs.As(err)
			if !ok || e.Kind != errs.Invalid || !strings.Contains(e.Detail, "at most 1024 bytes") {
				t.Errorf("autoClaim %v, a name of %d bytes: %v, want an invalid name and the bound", autoClaim, len(name), err)
			}
		}
	}
}

// TestMostSpecificIsTotal checks, over every pattern of the two forms and every
// name of a small alphabet, that two different patterns that cover one name
// always differ in rank: "most specific wins" is then a total order and a name
// has one deciding pattern (R-REPO-023, Terms: Most specific wins).
func TestMostSpecificIsTotal(t *testing.T) {
	alphabet := []string{"a", "b", "/"}
	var names []string
	var gen func(prefix string, depth int)
	gen = func(prefix string, depth int) {
		if prefix != "" {
			names = append(names, prefix)
		}
		if depth == 0 {
			return
		}
		for _, c := range alphabet {
			gen(prefix+c, depth-1)
		}
	}
	gen("", 5)
	literals := append([]string{""}, names...)
	var patterns []ClaimPattern
	for _, l := range literals {
		for _, suffix := range []string{"*", "**"} {
			if c, err := ParseClaimPattern(l + suffix); err == nil {
				patterns = append(patterns, c)
			}
		}
	}
	for _, n := range names {
		if c, err := ParseClaimPattern(n); err == nil {
			patterns = append(patterns, c)
		}
	}
	checked := 0
	for _, name := range names {
		var hits []ClaimPattern
		for _, p := range patterns {
			if p.Match(name) {
				hits = append(hits, p)
			}
		}
		for i := range hits {
			for j := i + 1; j < len(hits); j++ {
				checked++
				if hits[i].sameRank(hits[j]) && hits[i].String() != hits[j].String() {
					t.Fatalf("name %q: %q and %q match with the same rank", name, hits[i], hits[j])
				}
				// Overlaps must agree with the matcher: both match this name.
				if !hits[i].Overlaps(hits[j]) || !hits[j].Overlaps(hits[i]) {
					t.Fatalf("name %q: %q and %q both match but Overlaps says no", name, hits[i], hits[j])
				}
			}
		}
	}
	if checked < 1000 {
		t.Fatalf("only %d pairs checked", checked)
	}
	t.Run("R-REPO-023 the documented order", func(t *testing.T) {
		order := []string{"@acme/billing-core", "@acme/billing-*", "@acme/*", "@acme/**", "*", "**"}
		// "*" does not cover a scoped name; the order is for the patterns that do,
		// and "*" and "**" compare by the same rule for an unscoped one.
		for i := 0; i < 4-1; i++ {
			a, b := mustPattern(t, order[i]), mustPattern(t, order[i+1])
			if !a.moreSpecific(b) {
				t.Errorf("%q is not more specific than %q", a, b)
			}
		}
		if !mustPattern(t, "*").moreSpecific(mustPattern(t, "**")) {
			t.Error(`"*" is not more specific than "**"`)
		}
		if !mustPattern(t, "left-pad").moreSpecific(mustPattern(t, "left-*")) {
			t.Error("an exact name is not more specific than a prefix")
		}
	})
	t.Run("R-REPO-023 patterns that cannot cover one name do not overlap", func(t *testing.T) {
		cases := []struct {
			a, b string
			want bool
		}{
			{"@acme/*", "@acme/billing-*", true},
			{"@acme/*", "@acme/a/b", false}, // * stops at /
			{"@acme/**", "@acme/a/b", true},
			{"@acme/*", "@other/*", false},
			{"@acme/*", "left-pad", false},
			{"*", "@acme/*", false},
			{"**", "@acme/*", true},
			{"left-pad", "left-pad", true},
			{"left-*", "left-pad", true},
			{"left-*", "right-*", false},
		}
		for _, c := range cases {
			if got := mustPattern(t, c.a).Overlaps(mustPattern(t, c.b)); got != c.want {
				t.Errorf("Overlaps(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
			}
		}
	})
}

func claimRows(t *testing.T, rows ...q.ListNamespaceClaimsRow) *claimIndex {
	t.Helper()
	return buildClaimIndex(rows, slog.New(slog.DiscardHandler))
}

func TestClaimIndexLookup(t *testing.T) {
	x := claimRows(t,
		q.ListNamespaceClaimsRow{RepoID: 1, Format: "npmlike", Pattern: "@acme/*", Source: SourceManual, Scope: ScopeGlobal},
		q.ListNamespaceClaimsRow{RepoID: 2, Format: "npmlike", Pattern: "@acme/billing-*", Source: SourceManual, Scope: ScopeMembers},
		q.ListNamespaceClaimsRow{RepoID: 3, Format: "npmlike", Pattern: "@acme/billing-core", Source: SourceAuto, Scope: ScopeMembers},
		q.ListNamespaceClaimsRow{RepoID: 4, Format: "npmlike", Pattern: "@acme/**", Source: SourceManual, Scope: ScopeMembers},
		q.ListNamespaceClaimsRow{RepoID: 1, Format: "npmlike", Pattern: "*", Source: SourceManual, Scope: ScopeMembers},
		q.ListNamespaceClaimsRow{RepoID: 9, Format: "otherfmt", Pattern: "@acme/*", Source: SourceManual, Scope: ScopeGlobal},
	)
	type hit struct {
		repo    int64
		pattern string
	}
	got := func(format, name string) []hit {
		var out []hit
		for _, h := range x.lookup(format, name) {
			out = append(out, hit{h.repoID, h.pattern.String()})
		}
		return out
	}
	cases := []struct {
		name string
		want []hit
	}{
		{"@acme/billing-core", []hit{{3, "@acme/billing-core"}, {2, "@acme/billing-*"}, {1, "@acme/*"}, {4, "@acme/**"}}},
		{"@acme/billing-ui", []hit{{2, "@acme/billing-*"}, {1, "@acme/*"}, {4, "@acme/**"}}},
		{"@acme/a/b", []hit{{4, "@acme/**"}}},
		{"left-pad", []hit{{1, "*"}}},
		{"@other/x", nil},
		{"", nil},
	}
	for _, c := range cases {
		t.Run("R-REPO-023 R-NPM-033 lookup "+c.name, func(t *testing.T) {
			if g := got("npmlike", c.name); !slices.Equal(g, c.want) {
				t.Fatalf("lookup = %v, want %v", g, c.want)
			}
		})
	}
	t.Run("R-REPO-023 a claim of another format is not seen", func(t *testing.T) {
		if g := got("otherfmt", "@acme/x"); len(g) != 1 || g[0].repo != 9 {
			t.Fatalf("lookup = %v", g)
		}
	})
	t.Run("R-REPO-023 equal patterns of two repositories decide together", func(t *testing.T) {
		x := claimRows(t,
			q.ListNamespaceClaimsRow{RepoID: 5, Format: "npmlike", Pattern: "@acme/*", Scope: ScopeMembers, Source: SourceManual},
			q.ListNamespaceClaimsRow{RepoID: 2, Format: "npmlike", Pattern: "@acme/*", Scope: ScopeMembers, Source: SourceManual},
			q.ListNamespaceClaimsRow{RepoID: 7, Format: "npmlike", Pattern: "@acme/**", Scope: ScopeMembers, Source: SourceManual},
		)
		top := mostSpecific(x.lookup("npmlike", "@acme/x"))
		if len(top) != 2 || top[0].repoID != 2 || top[1].repoID != 5 {
			t.Fatalf("most specific = %+v", top)
		}
	})
	t.Run("R-REPO-023 a stored claim that does not parse protects nothing and does not stop the others", func(t *testing.T) {
		x := claimRows(t,
			q.ListNamespaceClaimsRow{RepoID: 1, Format: "npmlike", Pattern: "a*b", Scope: ScopeGlobal, Source: SourceManual},
			q.ListNamespaceClaimsRow{RepoID: 2, Format: "npmlike", Pattern: "ab", Scope: ScopeGlobal, Source: SourceManual},
		)
		if h := x.lookup("npmlike", "ab"); len(h) != 1 || h[0].repoID != 2 {
			t.Fatalf("hits = %+v", h)
		}
	})
}

func TestPinIndexBest(t *testing.T) {
	rules := []PinRule{
		{Packages: []string{"@partner/*"}, Members: []string{"partner-remote"}},
		{Packages: []string{"@partner/sdk", "@vendor/**"}, Members: []string{"sdk-local"}},
		{Packages: []string{"**"}, Members: []string{"everything"}},
	}
	p := newPinIndex(npmCatalog(), "npmlike", rules, slog.New(slog.DiscardHandler), "v")
	cases := []struct {
		name, member, pattern string
		ok                    bool
	}{
		{"@partner/sdk", "sdk-local", "@partner/sdk", true},
		{"@partner/other", "partner-remote", "@partner/*", true},
		{"@vendor/a/b", "sdk-local", "@vendor/**", true},
		{"left-pad", "everything", "**", true},
	}
	for _, c := range cases {
		t.Run("R-REPO-023 the most specific pattern selects the rule: "+c.name, func(t *testing.T) {
			m, ok := p.best(c.name)
			if ok != c.ok || !m.names(c.member) || m.pattern.String() != c.pattern {
				t.Fatalf("best = %+v %v, want %s via %s", m, ok, c.member, c.pattern)
			}
		})
	}
	if _, ok := (*pinIndex)(nil).best("x"); ok {
		t.Fatal("a repository without pin rules selected a rule")
	}
}

// TestR_REPO_023_AFirstPublishDecidesOnTheManualClaimsItsExactClaimAndACount: the decision of an automatic claim outside every virtual
// repository, where it asks nothing of the database.
func TestR_REPO_023_AFirstPublishDecidesOnTheManualClaimsItsExactClaimAndACount(t *testing.T) {
	manual := make([]string, MaxClaims)
	for i := range manual {
		manual[i] = "other-" + strconv.Itoa(i)
	}
	for name, tc := range map[string]struct {
		st   q.AutoClaimStateRow
		want AutoClaimResult
	}{
		"nothing claims it":                                 {q.AutoClaimStateRow{}, AutoClaimResult{Created: true, Pattern: "@acme/ui"}},
		"a manual prefix covers it":                         {q.AutoClaimStateRow{Manual: []string{"@acme/*"}}, AutoClaimResult{Reason: AutoClaimCovered}},
		"its exact claim is held":                           {q.AutoClaimStateRow{Held: true, AutoClaims: 1}, AutoClaimResult{Reason: AutoClaimCovered}},
		"as many manual claims as there may be":             {q.AutoClaimStateRow{Manual: manual}, AutoClaimResult{Created: true, Pattern: "@acme/ui"}},
		"one automatic claim below the limit":               {q.AutoClaimStateRow{AutoClaims: MaxAutoClaims - 1}, AutoClaimResult{Created: true, Pattern: "@acme/ui"}},
		"as many automatic claims as there may be":          {q.AutoClaimStateRow{AutoClaims: MaxAutoClaims}, AutoClaimResult{Reason: AutoClaimLimit}},
		"at the limit, under a manual prefix":               {q.AutoClaimStateRow{AutoClaims: MaxAutoClaims, Manual: []string{"@acme/*"}}, AutoClaimResult{Reason: AutoClaimCovered}},
		"at the limit, a name that has its exact claim yet": {q.AutoClaimStateRow{AutoClaims: MaxAutoClaims, Held: true}, AutoClaimResult{Reason: AutoClaimCovered}},
	} {
		got, err := decideAutoClaim(t.Context(), nil, Repository{}, "@acme/ui", tc.st)
		if err != nil || got != tc.want {
			t.Errorf("%s: %+v, %v; want %+v", name, got, err, tc.want)
		}
	}
}

// TestR_REPO_023_AutomaticClaimsTakeNoPlaceOfAManualOne: the prefix claim that protects the names a full repository claims no longer is
// accepted there, and only manual claims count against their limit.
func TestR_REPO_023_AutomaticClaimsTakeNoPlaceOfAManualOne(t *testing.T) {
	auto := make(map[string]bool, MaxAutoClaims)
	for i := range MaxAutoClaims {
		auto["n"+strconv.Itoa(i)] = true
	}
	write := func(n int) error {
		in := ClaimInput{}
		for i := range n {
			in.Claims = append(in.Claims, ClaimEntry{Pattern: "acme-" + strconv.Itoa(i) + "-*"})
		}
		v := &validation{}
		validateClaimWrite(v, parseClaimInput(npmCatalog(), "npmlike", in, len(auto), v), auto)
		return v.err()
	}
	for _, n := range []int{1, MaxClaims} {
		if err := write(n); err != nil {
			t.Errorf("%d manual claims beside %d automatic ones: %v", n, len(auto), err)
		}
	}
	if err := write(MaxClaims + 1); err == nil {
		t.Errorf("%d manual claims are accepted", MaxClaims+1)
	}
}

// TestR_REPO_023_OverlappingClaimsAreThoseThatShareAName: the overlap a write warns of answers what a comparison of every pair answers,
// for exact claims and prefixes of either side and every scope.
func TestR_REPO_023_OverlappingClaimsAreThoseThatShareAName(t *testing.T) {
	patterns := []string{"a", "a/b", "a/*", "a/**", "ab*", "b", "*", "**", `a\*`}
	want := wantClaims{scope: map[string]string{}}
	for i, p := range patterns {
		want.order = append(want.order, p)
		want.scope[p] = []string{ScopeMembers, ScopeGlobal}[i%2]
	}
	for _, p := range patterns {
		for _, o := range []q.ListOtherClaimsRow{{Pattern: p, Scope: ScopeMembers}, {Pattern: p, Scope: ScopeMembers, SharesVirtual: true}, {Pattern: p, Scope: ScopeGlobal}} {
			for i, over := range overlapping(want, []q.ListOtherClaimsRow{o}) {
				mine := want.order[i]
				inEffect := want.scope[mine] == ScopeGlobal || o.Scope == ScopeGlobal || o.SharesVirtual
				if wanted := inEffect && mustPattern(t, mine).Overlaps(mustPattern(t, p)); over != wanted {
					t.Errorf("%q (%s) and %+v overlap: %v, want %v", mine, want.scope[mine], o, over, wanted)
				}
			}
		}
	}
}

// TestR_REPO_061_AReplayedAutoClaimIsDecidedByTheNameItProtects: the replay of an automatic claim asks whether the name is covered, not
// the pattern's text, in which a `\`, `*` or `?` of the name carries a backslash. Each claim that covers the one and not the other is
// asked once as a claim of another repository and once as a manual one of the repository.
func TestR_REPO_061_AReplayedAutoClaimIsDecidedByTheNameItProtects(t *testing.T) {
	r := &replayer{cat: npmCatalog(), format: "npmlike"}
	for _, tc := range []struct {
		entry, claim string
		covered      bool
	}{
		{"lib", "lib", true},
		{"lib", "li*", true},
		{"lib", `lib\\*`, false},
		{`a\\b`, `a\\b`, true},
		{`a\*b`, `a\*b`, true},
		{`a\?b`, `a\?b`, true},
		{`a\\b`, `a\\\\*`, false},
		{`a\*b`, `a\\*`, false},
		{`a\?b`, `a\\*`, false},
	} {
		folded, why := r.foldClaims([]claimChange{{Pattern: tc.entry, Scope: ScopeMembers}}, SourceAuto)
		if why != "" {
			t.Fatalf("%q: %s", tc.entry, why)
		}
		if got := otherClaimCovers(folded[0].literal, []q.ListOtherClaimsOfNameRow{{Pattern: tc.claim, Scope: ScopeMembers, SharesVirtual: true}}); got != tc.covered {
			t.Errorf("another repository's claim %q covers the name of the entry %q: %v, want %v", tc.claim, tc.entry, got, tc.covered)
		}
		if got := ownStateCovers(folded[0].literal, q.AutoClaimStateRow{Manual: []string{tc.claim}}); got != tc.covered {
			t.Errorf("the repository's claim %q covers the name of the entry %q: %v, want %v", tc.claim, tc.entry, got, tc.covered)
		}
	}
}

// TestR_REPO_061_AReplayNotesEachKindOfClaimAboveItsOwnLimit: the replay of the revocation journal stops at no limit and says which one
// the repository passed.
func TestR_REPO_061_AReplayNotesEachKindOfClaimAboveItsOwnLimit(t *testing.T) {
	for _, tc := range []struct {
		manual, auto int64
		want         string
	}{
		{MaxClaims, MaxAutoClaims, ""},
		{MaxClaims + 1, 0, "web/full holds 1001 manual claims, above the limit of 1000"},
		{0, MaxAutoClaims + 1, "web/full holds 10001 automatic claims, above the limit of 10000"},
	} {
		if got := aboveClaimLimit("web/full", tc.manual, tc.auto); (got == "") != (tc.want == "") || !strings.HasPrefix(got, tc.want) {
			t.Errorf("%d manual, %d automatic: %q, want %q", tc.manual, tc.auto, got, tc.want)
		}
	}
}

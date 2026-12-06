package repository

import "testing"

// TestR_UI_220_HowAClaimCoversANamespace: a claim covers every name of a namespace, some of them, or none, by its literal and its
// wildcard; a "*" does not cross a "/" (R-AUTHZ-005), so it covers only the first level of a nested namespace.
func TestR_UI_220_HowAClaimCoversANamespace(t *testing.T) {
	for _, c := range []struct {
		pattern, prefix string
		deep            bool
		want            string
	}{
		{"acme.*", "acme.", false, CoversAll},
		{"acme*", "acme.", false, CoversAll},
		{"**", "acme.", false, CoversAll},
		{"acme.tools", "acme.", false, CoversSome},
		{"acme.t*", "acme.", false, CoversSome},
		{"acmex.*", "acme.", false, ""},
		{"other.*", "acme.", false, ""},
		{"@acme/*", "@acme/", false, CoversAll},
		{"*", "@acme/", false, ""},
		{"@*", "@acme/", false, ""},
		{"@acme/**", "@acme/", false, CoversAll},
		{"team/*", "team/", true, CoversSome},
		{"team/**", "team/", true, CoversAll},
		{"team/app/image", "team/", true, CoversSome},
		{"t*", "team/app/", true, ""},
	} {
		p, err := ParseClaimPattern(c.pattern)
		if err != nil {
			t.Fatalf("%s: %v", c.pattern, err)
		}
		if got := p.Within(c.prefix, c.deep); got != c.want {
			t.Errorf("%q within %q (deep %v): %q, want %q", c.pattern, c.prefix, c.deep, got, c.want)
		}
	}
}

// TestR_AUTHZ_024_HowAGrantPatternCoversANamespace: a name pattern of a grant covers every name of a namespace only where it is
// proven (a literal with one trailing wildcard), some where a name of it may match, none where its literal lead parts from the
// prefix; the most specific claim that covers every name decides a namespace's reservation. Unit tier, no data, < 10 ms.
func TestR_AUTHZ_024_HowAGrantPatternCoversANamespace(t *testing.T) {
	for _, c := range []struct {
		pattern, prefix string
		deep            bool
		want            string
	}{
		{"@acme/*", "@acme/", false, CoversAll},
		{"@acme/**", "@acme/", false, CoversAll},
		{"@acme/ui", "@acme/", false, CoversSome},
		{"@acme/*-internal", "@acme/", false, CoversSome},
		{"*-internal", "@acme/", false, CoversSome},
		{"@other/*", "@acme/", false, ""},
		{"@acmex?/*", "@acme/", false, ""},
		{"team/*", "team/", true, CoversSome},
	} {
		p, err := CompilePattern(SubjectName, c.pattern)
		if err != nil {
			t.Fatalf("%s: %v", c.pattern, err)
		}
		if got := p.Within(c.prefix, c.deep); got != c.want {
			t.Errorf("%q within %q (deep %v): %q, want %q", c.pattern, c.prefix, c.deep, got, c.want)
		}
	}
	if p, _ := CompilePattern(SubjectPath, "@acme/**"); p.Within("@acme/", false) != "" {
		t.Error("a path pattern says nothing about names")
	}
	if got := CoveringAll([]string{"@acme/ui", "**", "@acme/*", "@ac*", "bad?"}, "@acme/", false); got != "@acme/*" {
		t.Errorf("the most specific reservation of every name: %q", got)
	}
	if got := CoveringAll([]string{"@acme/ui"}, "@acme/", false); got != "" {
		t.Errorf("a claim of one name covers no namespace: %q", got)
	}
}

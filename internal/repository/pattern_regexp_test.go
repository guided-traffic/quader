package repository

import (
	"regexp"
	"testing"
)

// TestR_AUTHZ_005_ThePatternAsARegularExpressionMatchesWhatThePatternMatches: the regular expression a listing's statement receives
// (Regexp, Q-API-165) matches exactly what the pattern matches, for every form of the syntax: a literal, "*" and "?" that stop at "/",
// "**" inside a name, "**" as a whole path segment at the start, in the middle and at the end, a backslash escape, the characters a
// regular expression gives a meaning, and characters beyond ASCII. A list matches what any of its patterns matches. Go's regexp stands
// for the database here; the integration test of the listing holds PostgreSQL to the same expressions.
func TestR_AUTHZ_005_ThePatternAsARegularExpressionMatchesWhatThePatternMatches(t *testing.T) {
	names := []string{
		"left-pad", "@acme/sdk", "@acme/sub/deep", "acme.core", "acme.core.tools", "a", "ab", "", "x.y+z", "a(b)", "[x]", "a\\b",
		"größe", "a*b", "a?b", "acme/", "/acme", "a\nb", "library/nginx", "nginx", "$^{}|",
	}
	paths := []string{
		"a", "a/b", "a/b/c", "a/b/c/d", "x/a/b", "a//b", "a/", "/a", "docs/readme.md", "docs/sub/readme.md", "readme.md",
		"@acme/sdk", "@acme/sdk/-/sdk-1.0.0.tgz", "acme.core/index.json", "pkg/_taglist", "größe/x", "a.b/c+d", "a\nb/c",
	}
	cases := []struct {
		subject  PatternSubject
		patterns []string
		inputs   []string
	}{
		{SubjectName, []string{"left-pad"}, names},
		{SubjectName, []string{"@acme/*"}, names},
		{SubjectName, []string{"@acme/**"}, names},
		{SubjectName, []string{"acme.*"}, names},
		{SubjectName, []string{"a?"}, names},
		{SubjectName, []string{"a?b"}, names},
		{SubjectName, []string{"*"}, names},
		{SubjectName, []string{"**"}, names},
		{SubjectName, []string{"a\\*b", "a\\?b"}, names},
		{SubjectName, []string{"x.y+z", "a(b)", "[x]", "a\\\\b", "$^{}|"}, names},
		{SubjectName, []string{"grö*"}, names},
		{SubjectName, []string{"*/*"}, names},
		{SubjectName, []string{"library/*", "nginx"}, names},
		{SubjectPath, []string{"a"}, paths},
		{SubjectPath, []string{"a/*"}, paths},
		{SubjectPath, []string{"a/**"}, paths},
		{SubjectPath, []string{"**/b"}, paths},
		{SubjectPath, []string{"a/**/d"}, paths},
		{SubjectPath, []string{"**"}, paths},
		{SubjectPath, []string{"*/*"}, paths},
		{SubjectPath, []string{"docs/*.md"}, paths},
		{SubjectPath, []string{"docs/**/readme.md"}, paths},
		{SubjectPath, []string{"?"}, paths},
		{SubjectPath, []string{"@acme/sdk", "*/_taglist"}, paths},
		{SubjectPath, []string{"a.b/c+d", "grö*/x"}, paths},
		{SubjectPath, []string{"a\\/b"}, paths},
	}
	checked := 0
	for _, tc := range cases {
		var ps []*Pattern
		for _, s := range tc.patterns {
			p, err := CompilePattern(tc.subject, s)
			if err != nil {
				t.Fatalf("%q: %v", s, err)
			}
			ps = append(ps, p)
		}
		re := regexp.MustCompile(Regexp(ps))
		for _, in := range tc.inputs {
			if tc.subject == SubjectPath && in == "" {
				continue
			}
			want := false
			for _, p := range ps {
				want = want || p.Match(in)
			}
			if got := re.MatchString(RegexpSubject(tc.subject, in)); got != want {
				t.Errorf("%v on %q: the expression %s answers %v, the pattern %v", tc.patterns, in, re, got, want)
			}
			checked++
		}
	}
	if Regexp(nil) != "" {
		t.Error("an empty list has an expression")
	}
	if checked < 500 {
		t.Fatalf("only %d inputs were checked", checked)
	}
}

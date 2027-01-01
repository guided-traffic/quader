//go:build integration

package search

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/textfold"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_API_061_ASuggestionNamesOnlyWhatTheCallerMayRead: the acceptance rows of R-API-061 on the worked rows of R-AUTHZ-035
// (fixture): the levels, the external flag, a token's scope, a path-scoped grant, hidden existence and an endpoint's exposure
// rules decide the suggestions as they decide the lists, before the cut.
func TestR_API_061_ASuggestionNamesOnlyWhatTheCallerMayRead(t *testing.T) {
	f := newFixture(t)
	wantRepos := func(t *testing.T, got suggestions, want ...string) {
		t.Helper()
		if !slices.Equal(got.repos(), want) {
			t.Fatalf("repositories %v, want %v", got.repos(), want)
		}
	}

	t.Run("R-API-061 without a credential, q=npm suggests web/npm-public alone and q=button its @web/button", func(t *testing.T) {
		f := f.at(t)
		wantRepos(t, f.suggest("", "npm"), "web/npm-public")
		if got := f.suggest("", "button").pkgs(); !slices.Equal(got, []string{"@web/button@web/npm-public"}) {
			t.Fatalf("packages %v", got)
		}
	})
	t.Run("R-API-061 Frank, internal: npm-all, npm-internal and npm-public, never npm-private", func(t *testing.T) {
		f := f.at(t)
		wantRepos(t, f.suggest(f.tokFrank, "npm"), "web/npm-all", "web/npm-internal", "web/npm-public")
	})
	t.Run("R-API-061 Erin, external with read on npm-private: npm-private and npm-public, never npm-internal or npm-all", func(t *testing.T) {
		f := f.at(t)
		wantRepos(t, f.suggest(f.tokErin, "npm"), "web/npm-private", "web/npm-public")
		if got := f.suggest(f.tokErin, "button").pkgs(); !slices.Equal(got, []string{"@other/button@web/npm-private", "@web/button@web/npm-private"}) {
			t.Fatalf("packages %v", got)
		}
	})
	t.Run("R-API-061 Frank with a token scoped to mobile/*: npm-public alone, which public opens whatever the scope", func(t *testing.T) {
		f := f.at(t)
		got := f.suggest(f.tokFrankMobile, "npm")
		wantRepos(t, got, "web/npm-public")
		if p := f.suggest(f.tokFrankMobile, "button").pkgs(); !slices.Equal(p, []string{"@web/button@web/npm-public"}) {
			t.Fatalf("packages %v", p)
		}
	})
	t.Run("R-API-061 a package held by several readable repositories is one entry, in the first of them by name", func(t *testing.T) {
		f := f.at(t)
		if got := f.suggest(f.tokFrank, "button").pkgs(); !slices.Equal(got, []string{"@web/button@web/npm-internal"}) {
			t.Fatalf("packages %v", got)
		}
	})
	t.Run("R-API-061 a repository read in part suggests the packages its grant admits only", func(t *testing.T) {
		f := f.at(t)
		got := f.suggest(f.tokCarol, "button").pkgs()
		if !slices.Equal(got, []string{"@web/button@web/npm-internal"}) {
			t.Fatalf("packages %v: carol reads @web/* of npm-private only, and npm-internal by its level", got)
		}
	})
	t.Run("R-API-061 a project shows by its key in a repository's and a package's entry, by its display name in its own", func(t *testing.T) {
		f := f.at(t)
		got := f.suggest(f.tokFrank, "web", "&kind=project")
		if got.Projects == nil || len(got.Projects.Items) != 1 || got.Projects.Items[0].Key != "web" || got.Projects.Items[0].DisplayName != "web" {
			t.Fatalf("projects %+v", got.Projects)
		}
		if len(f.suggest(f.tokFrank, "mobile", "&kind=project").Projects.Items) != 0 {
			t.Fatal("the private project mobile is suggested to Frank")
		}
	})
	t.Run("R-API-061 twenty packages button-<n> in npm-private change neither Frank's answer to q=button nor its more", func(t *testing.T) {
		f := f.at(t)
		before := f.suggest(f.tokFrank, "button", "&limit=1")
		for n := range 20 {
			f.pkg("web/npm-private", fmt.Sprintf("button-%d", n))
		}
		after := f.suggest(f.tokFrank, "button", "&limit=1")
		if !slices.Equal(before.pkgs(), after.pkgs()) || before.Packages.More != after.Packages.More || after.Packages.More {
			t.Fatalf("before %v more=%v, after %v more=%v", before.pkgs(), before.Packages.More, after.pkgs(), after.Packages.More)
		}
		if got := f.suggest(f.tokErin, "button", "&limit=1"); !got.Packages.More {
			t.Fatal("Erin reads npm-private, and its twenty more matches do not set more")
		}
	})
	t.Run("R-API-061 a repository with hideExistence false is suggested no more than any other the caller cannot read", func(t *testing.T) {
		f := f.at(t)
		for _, tok := range []string{"", f.tokFrank, f.tokFrankMobile} {
			if got := f.suggest(tok, "private", "&kind=repository"); len(got.repos()) != 0 || got.Repositories.More {
				t.Fatalf("npm-private is suggested: %v", got.repos())
			}
		}
	})
	t.Run("R-API-061 R-CUR-015 what a request's examination stored is suggested to who decides the requests alone", func(t *testing.T) {
		f := f.at(t)
		suggestsNoExamination(t, f)
	})
	t.Run("R-API-061 on an endpoint with exposure rules, the rules narrow the suggestions", func(t *testing.T) {
		f := f.at(t)
		a := f.st.DoAt(f.r.Addr("customers"), "customers.example.test", "GET", "/api/v1/search/suggestions?q=npm", f.tokBot, nil)
		if a.Status != 200 {
			t.Fatalf("%d %s", a.Status, a.Body)
		}
		if !strings.Contains(string(a.Body), `"key":"npm-public"`) || strings.Contains(string(a.Body), `"key":"npm-internal"`) ||
			strings.Contains(string(a.Body), `"key":"npm-private"`) {
			t.Fatalf("the endpoint exposes npm-public only: %s", a.Body)
		}
		b := f.st.DoAt(f.r.Addr("customers"), "customers.example.test", "GET", "/api/v1/search/suggestions?q=button&kind=package", f.tokBot, nil)
		if b.Status != 200 || strings.Contains(string(b.Body), `"repository":"npm-private"`) || strings.Contains(string(b.Body), `"repository":"npm-internal"`) ||
			strings.Contains(string(b.Body), `@other/button`) {
			t.Fatalf("a package outside the rules is suggested: %d %s", b.Status, b.Body)
		}
	})
	t.Run("R-API-061 users and groups: the administrator gets them, Frank 403 for every text with the same body", func(t *testing.T) {
		f := f.at(t)
		got := f.suggest(f.tokAda, "fr", "&kind=user,group")
		if got.Users == nil || len(got.Users.Items) != 1 || got.Users.Items[0].Username != "frank" || got.Groups == nil || len(got.Groups.Items) != 0 {
			t.Fatalf("users %+v groups %+v", got.Users, got.Groups)
		}
		if g := f.suggest(f.tokAda, "leads", "&kind=group"); len(g.Groups.Items) != 1 || g.Groups.Items[0].Name != "web-leads" || g.Repositories != nil {
			t.Fatalf("groups %+v", g.Groups)
		}
		if u := f.suggest(f.tokAda, "external", "&kind=user"); len(u.Users.Items) != 1 || u.Users.Items[0].Username != "erin" {
			t.Fatalf("a user is matched by its display name: %+v", u.Users)
		}
		a, b := f.get(f.tokFrank, "q=fr&kind=user"), f.get(f.tokFrank, "q=zz&kind=user")
		if a.Status != 403 || b.Status != 403 || a.Problem(t) != b.Problem(t) {
			t.Fatalf("%d %s / %d %s", a.Status, a.Body, b.Status, b.Body)
		}
	})
	t.Run("R-API-078 service accounts and avatars: the administrator's q=bot names the instance-wide bot, Frank 403 for every text", func(t *testing.T) {
		f := f.at(t)
		if sa := f.suggest(f.tokAda, "bot", "&kind=service_account"); sa.ServiceAccounts == nil || len(sa.ServiceAccounts.Items) != 1 ||
			sa.ServiceAccounts.Items[0].Name != "bot" || sa.ServiceAccounts.Items[0].Project != nil {
			t.Fatalf("an instance-wide service account: %+v", sa.ServiceAccounts)
		}
		if u := f.suggest(f.tokAda, "frank", "&kind=user"); len(u.Users.Items) != 1 || u.Users.Items[0].AvatarURL != nil {
			t.Fatalf("a user without an uploaded avatar has avatarUrl null: %+v", u.Users)
		}
		a, b := f.get(f.tokFrank, "q=bo&kind=service_account"), f.get(f.tokFrank, "q=zz&kind=service_account")
		if a.Status != 403 || b.Status != 403 || a.Problem(t) != b.Problem(t) {
			t.Fatalf("service accounts without identities:read: %d %s / %d %s", a.Status, a.Body, b.Status, b.Body)
		}
	})
	t.Run("R-UI-037 tokens: the administrator finds a person's tokens by the owner and one token by its value, Frank 403 for every text", func(t *testing.T) {
		f := f.at(t)
		got := f.suggest(f.tokAda, "frank", "&kind=token")
		if got.Tokens == nil || len(got.Tokens.Items) != 2 {
			t.Fatalf("frank's two tokens: %+v", got.Tokens)
		}
		for _, tk := range got.Tokens.Items {
			if tk.Owner.Name != "frank" || tk.Owner.Kind != "user" || tk.Type != "pat" || tk.State != "active" || tk.Hint == "" {
				t.Fatalf("a token of frank: %+v", tk)
			}
		}
		// A token pasted whole finds its token by the hint the value begins with, and no other.
		one := f.suggest(f.tokAda, f.tokCarol, "&kind=token")
		if len(one.Tokens.Items) != 1 || one.Tokens.Items[0].Owner.Name != "carol" {
			t.Fatalf("carol's token by its value: %+v", one.Tokens)
		}
		a, b := f.get(f.tokFrank, "q=fr&kind=token"), f.get(f.tokFrank, "q=zz&kind=token")
		if a.Status != 403 || b.Status != 403 || a.Problem(t) != b.Problem(t) {
			t.Fatalf("tokens without tokens:read: %d %s / %d %s", a.Status, a.Body, b.Status, b.Body)
		}
	})
}

// suggestsNoExamination: in web/asked, open requests withhold quokka-whole, whose only version no rule delivers, and the version 2.0.0 of
// quokka-part, whose 1.0.0 a rule allows. Frank reads the remote and decides nothing: he is suggested quokka-part alone, with the
// deprecation of the version he sees, and `more` does not count the other. Mona, who manages the remote, is suggested both.
func suggestsNoExamination(t *testing.T, f *fixture) {
	f.pkg("web/asked", "quokka-whole")
	part := f.pkg("web/asked", "quokka-part")
	f.st.Exec(`INSERT INTO npm_versions (version_id, manifest, integrity, shasum, deprecated, file_count, unpacked_size, has_install_script,
			has_shrinkwrap, publish_tag, published_at)
		SELECT id, '{}', 'sha512-x', repeat('0', 40), 'use quokka-next', 1, 1, false, false, 'latest', now()
		  FROM package_versions WHERE package_id = $1 AND version = '1.0.0'`, part)
	f.version(part, "2.0.0")
	for name, version := range map[string]string{"quokka-whole": "1.0.0", "quokka-part": "2.0.0"} {
		id := f.st.Text(`INSERT INTO remote_delivery_requests (id, repo_id, name, state, askers)
			SELECT gen_random_uuid(), r.id, $1, 'open', 1 FROM repositories r WHERE r.key = 'asked' RETURNING id::text`, name)
		f.st.Exec(`INSERT INTO remote_delivery_request_askers (request_id, principal) VALUES ($1::uuid, $2::uuid)`, id, f.frank.ID)
		f.st.Exec(`INSERT INTO remote_examinations (repo_id, name, version, request_id, files)
			SELECT repo_id, name, $2, id, '{}' FROM remote_delivery_requests WHERE id = $1::uuid`, id, version)
	}

	// By a prefix (statement A), by a word of the name (B) and by a part of it (C).
	for _, q := range []string{"quokka", "part quokka", "uokka"} {
		got := f.suggest(f.tokFrank, q, "&kind=package&limit=1")
		if !slices.Equal(got.pkgs(), []string{"quokka-part@web/asked"}) || got.Packages.More {
			t.Errorf("q=%s suggests Frank %v more=%v, want quokka-part alone", q, got.pkgs(), got.Packages.More)
		} else if !got.Packages.Items[0].Deprecated {
			t.Errorf("q=%s: quokka-part is not marked deprecated for Frank, whose latest version of it is 1.0.0", q)
		}
	}
	if got := f.suggest(f.tokFrank, "whole", "&kind=package"); len(got.pkgs()) != 0 {
		t.Errorf("q=whole suggests Frank %v: the only version is a request's examination", got.pkgs())
	}
	got := f.suggest(f.tokMona, "quokka", "&kind=package")
	if !slices.Equal(got.pkgs(), []string{"quokka-part@web/asked", "quokka-whole@web/asked"}) {
		t.Fatalf("Mona decides the requests of web/asked and is suggested %v, want both packages", got.pkgs())
	}
	if got.Packages.Items[0].Deprecated {
		t.Error("quokka-part is marked deprecated for Mona, whose latest version of it is 2.0.0")
	}
}

// TestR_API_062_SuggestionsAreRankedByTheirNames: the ranks of R-API-062 with the server's statements: the repositories of an
// administrator for q=npm, and the packages by name prefix and by word prefix.
func TestR_API_062_SuggestionsAreRankedByTheirNames(t *testing.T) {
	f := newFixture(t)
	for _, n := range []string{"@acme/ui-kit", "@acme/kit-ui", "microsoft.extensions.logging"} {
		f.pkg("web/npm-public", n)
	}
	t.Run("R-API-062 q=npm orders web/npm, then the keys that start with npm, then web/my-npm", func(t *testing.T) {
		f := f.at(t)
		got := f.suggest(f.tokAda, "npm", "&kind=repository&limit=10")
		want := []string{"web/npm", "mobile/npm-local", "web/npm-all", "web/npm-internal", "web/npm-local", "web/npm-private", "web/npm-public", "web/my-npm"}
		if !slices.Equal(got.repos(), want) || got.Repositories.More {
			t.Fatalf("%v more=%v, want %v", got.repos(), got.Repositories.More, want)
		}
	})
	t.Run("R-API-062 web npm, two terms, matches the qualified name", func(t *testing.T) {
		f := f.at(t)
		if got := f.suggest(f.tokFrank, "web public", "&kind=repository").repos(); !slices.Equal(got, []string{"web/npm-public"}) {
			t.Fatalf("%v", got)
		}
	})
	pkgs := func(q string) []string {
		var out []string
		for _, p := range f.suggest(f.tokFrank, q, "&kind=package").Packages.Items {
			out = append(out, p.Name)
		}
		return out
	}
	t.Run("R-API-062 q=@acme/ui suggests @acme/ui-kit before @acme/kit-ui", func(t *testing.T) {
		if got := pkgs("@acme/ui"); !slices.Equal(got, []string{"@acme/ui-kit", "@acme/kit-ui"}) {
			t.Fatalf("%v", got)
		}
	})
	t.Run("R-API-062 q=kit suggests both by words, q=it neither", func(t *testing.T) {
		if got := pkgs("kit"); !slices.Equal(got, []string{"@acme/kit-ui", "@acme/ui-kit"}) {
			t.Fatalf("%v", got)
		}
		if got := pkgs("it"); len(got) != 0 {
			t.Fatalf("an infix of a word is suggested: %v", got)
		}
	})
	t.Run("R-API-062 a word of a dotted name finds it; tsquery syntax in the text is no operator", func(t *testing.T) {
		f := f.at(t)
		if got := pkgs("logging"); !slices.Equal(got, []string{"microsoft.extensions.logging"}) {
			t.Fatalf("%v", got)
		}
		for _, q := range []string{"kit:*|!x", "a & b", "'kit'", "kit%", "k_t"} {
			if a := f.get(f.tokFrank, "kind=package&q="+strings.NewReplacer("&", "%26", "%", "%25", "|", "%7C", "'", "%27", " ", "+").Replace(q)); a.Status != 200 {
				t.Fatalf("q=%s: %d %s", q, a.Status, a.Body)
			}
		}
	})
}

// TestR_API_062_AMisspelledNameIsFoundInEveryKind: the similar rung of the kinds that need no vocabulary (R-API-062, Q-API-7500): a
// repository, a project, a user, a group, a service account and a token are suggested for a text of one word that their name does not
// hold but resembles, after every name that holds it and only to who may read them; the lists of the results page answer the similar
// names when no name holds the text.
func TestR_API_062_AMisspelledNameIsFoundInEveryKind(t *testing.T) {
	f := newFixture(t)
	f.st.ServiceAccount("deploybot")
	f.st.ServiceAccount("pusher")
	t.Run("R-API-062 a repository: Frank finds npm-internal by intrnal, Erin, who may not read it, nothing", func(t *testing.T) {
		f := f.at(t)
		if got := f.suggest(f.tokFrank, "intrnal", "&kind=repository").repos(); !slices.Equal(got, []string{"web/npm-internal"}) {
			t.Fatalf("Frank: %v", got)
		}
		if got := f.suggest(f.tokErin, "intrnal", "&kind=repository"); len(got.repos()) != 0 || got.Repositories.More {
			t.Fatalf("Erin: %v more=%v", got.repos(), got.Repositories.More)
		}
	})
	t.Run("R-API-062 a name that holds the text comes before one that resembles it", func(t *testing.T) {
		f := f.at(t)
		if got := f.suggest(f.tokAda, "internl", "&kind=repository").repos(); !slices.Equal(got, []string{"web/internl-docs", "web/npm-internal"}) {
			t.Fatalf("%v", got)
		}
	})
	t.Run("R-API-062 a project, a user by both names, a group, a service account and a token", func(t *testing.T) {
		f := f.at(t)
		if got := f.suggest(f.tokAda, "mobille", "&kind=project"); len(got.Projects.Items) != 1 || got.Projects.Items[0].Key != "mobile" {
			t.Errorf("projects %+v", got.Projects)
		}
		for q, want := range map[string]string{"carool": "carol [username]", "extrnal": "erin [displayName]", "carol": "carol []"} {
			if got := f.suggest(f.tokAda, q, "&kind=user"); len(got.Users.Items) != 1 || fmt.Sprint(got.Users.Items[0].Username, " ", got.Users.Items[0].SimilarNames) != want {
				t.Errorf("q=%s: users %+v, want %s", q, got.Users, want)
			}
		}
		if got := f.suggest(f.tokAda, "leadss", "&kind=group"); len(got.Groups.Items) != 1 || got.Groups.Items[0].Name != "web-leads" {
			t.Errorf("groups %+v", got.Groups)
		}
		if got := f.suggest(f.tokAda, "deplybot", "&kind=service_account"); len(got.ServiceAccounts.Items) != 1 || got.ServiceAccounts.Items[0].Name != "deploybot" {
			t.Errorf("service accounts %+v", got.ServiceAccounts)
		}
		if got := f.suggest(f.tokAda, "carool", "&kind=token"); len(got.Tokens.Items) != 1 || got.Tokens.Items[0].Owner.Name != "carol" {
			t.Errorf("tokens %+v", got.Tokens)
		}
	})
	t.Run("R-API-062 two letters swapped in a short word, in every kind", func(t *testing.T) {
		f := f.at(t)
		if got := f.suggest(f.tokFrank, "aksed", "&kind=repository").repos(); !slices.Equal(got, []string{"web/asked"}) {
			t.Errorf("repositories %v", got)
		}
		if got := f.suggest(f.tokAda, "mboile", "&kind=project"); len(got.Projects.Items) != 1 || got.Projects.Items[0].Key != "mobile" {
			t.Errorf("projects %+v", got.Projects)
		}
		for q, want := range map[string]string{"carlo": "carol", "raeder": "frank"} {
			if got := f.suggest(f.tokAda, q, "&kind=user"); len(got.Users.Items) != 1 || got.Users.Items[0].Username != want {
				t.Errorf("q=%s: users %+v, want %s", q, got.Users, want)
			}
		}
		if got := f.suggest(f.tokAda, "laeds", "&kind=group"); len(got.Groups.Items) != 1 || got.Groups.Items[0].Name != "web-leads" {
			t.Errorf("groups %+v", got.Groups)
		}
		if got := f.suggest(f.tokAda, "pusehr", "&kind=service_account"); len(got.ServiceAccounts.Items) != 1 || got.ServiceAccounts.Items[0].Name != "pusher" {
			t.Errorf("service accounts %+v", got.ServiceAccounts)
		}
		if got := f.suggest(f.tokAda, "carlo", "&kind=token"); len(got.Tokens.Items) != 1 || got.Tokens.Items[0].Owner.Name != "carol" {
			t.Errorf("tokens %+v", got.Tokens)
		}
	})
	t.Run("R-API-062 the lists of the results page name what only resembles the text when nothing holds it", func(t *testing.T) {
		f := f.at(t)
		// names are the keys a list answers, each with its similarNames.
		names := func(tok, path string) (out []string) {
			a := f.st.Do(f.r, "GET", path, tok, nil)
			if a.Status != 200 {
				t.Fatalf("%s: %d %s", path, a.Status, a.Body)
			}
			for _, i := range a.JSON(t)["items"].([]any) {
				row := i.(map[string]any)
				name := fmt.Sprint(row["key"])
				if similar, ok := row["similarNames"]; ok {
					name += fmt.Sprint(" ", similar)
				}
				out = append(out, name)
			}
			return out
		}
		if got := names(f.tokFrank, "/api/v1/repositories?q=intrnal"); !slices.Equal(got, []string{"npm-internal [key]"}) {
			t.Errorf("Frank's repositories for intrnal: %v", got)
		}
		if got := names(f.tokErin, "/api/v1/repositories?q=intrnal"); len(got) != 0 {
			t.Errorf("Erin's repositories for intrnal: %v", got)
		}
		if got := names(f.tokAda, "/api/v1/repositories?q=internl"); !slices.Equal(got, []string{"internl-docs"}) {
			t.Errorf("the repositories for internl, which one name holds: %v", got)
		}
		if got := names(f.tokAda, "/api/v1/projects?q=mobille"); !slices.Equal(got, []string{"mobile [key displayName]"}) {
			t.Errorf("the projects for mobille: %v", got)
		}
		if got := names(f.tokFrank, "/api/v1/projects?q=mobille"); len(got) != 0 {
			t.Errorf("Frank's projects for mobille, which is private: %v", got)
		}
	})
	t.Run("R-API-062 the likeness computed in Go is the database's", func(t *testing.T) {
		f := f.at(t)
		for _, c := range [][2]string{
			{"intrnal", "web/npm-internal"},
			{"plugn", "plugin"},
			{"pluginn", "my-plugin-docs"},
			{"plugen", "plugin"},
			{"pluign", "plugin"},
			{"npmlocal", "npm-local"},
			{"libs", "libfoo"},
			{"lman", "Hans \u00d6lmann"},
			{"team1", "team2/x"},
			{"aaaa", "aaa-aaaaab"},
			{"stup", "Setup guide"},
			{"estup", "the setup"},
			{"setyp", "setup"},
			{"pulgni", "plugin"},
			{"libs", "lib/x"},
			{"\u00f6rebor", "\u00f6rebro"},
			{strings.Repeat("ab", 21), strings.Repeat("ab", 20) + "ba"},
			{"plugin", strings.Repeat("plugin", 50)},
		} {
			want := f.st.Text(`SELECT (CASE WHEN near THEN 1 + s WHEN s >= $3::real THEN s ELSE 0 END)::real::text
				FROM (SELECT strict_word_similarity($1, $2) AS s, EXISTS (SELECT 1 FROM search_words_near($1, $4, $5)) AS near) x`,
				c[0], c[1], textfold.SimilarityThreshold, textfold.NearOf(c[0]).Swaps, textfold.Fold(c[1]))
			if got := strconv.FormatFloat(float64(textfold.NewLikeness(c[0]).Of(c[1])), 'g', -1, 32); got != want {
				t.Errorf("%q and %q: %s, the database says %s", c[0], c[1], got, want)
			}
		}
	})
}

// TestR_API_060_TheSuggestionsOperation: the acceptance rows of R-API-060 over HTTP: the parameter errors, the members of the
// kinds asked, the rate-limit class, and an answer no cache stores.
func TestR_API_060_TheSuggestionsOperation(t *testing.T) {
	f := newFixture(t)
	for _, q := range []string{"q=n", "q=" + strings.Repeat("a", 101), "q=npm&kind=folder", "q=npm&limit=11"} {
		t.Run("R-API-060 "+q[:min(len(q), 20)]+" answers 422", func(t *testing.T) {
			f := f.at(t)
			if a := f.get(f.tokFrank, q); a.Status != 422 || a.Code(t) != "validation_failed" {
				t.Fatalf("%d %s", a.Status, a.Body)
			}
		})
	}
	// The general rate limits are off on the stack's replicas; this one has them on.
	limited := f.st.Start(t, testenv.ReplicaOptions{Name: "limited", Env: []string{"QUADER_API_RATE_LIMITS_ENABLED=true"}})
	t.Run("R-API-060 kind=repository answers only the member repositories, in the read class, never stored", func(t *testing.T) {
		f := f.at(t)
		a := f.st.Do(limited, "GET", "/api/v1/search/suggestions?q=npm&kind=repository", f.tokFrank, nil)
		if a.Status != 200 || !strings.HasPrefix(string(a.Body), `{"repositories":`) || strings.Contains(string(a.Body), `"packages"`) {
			t.Fatalf("%d %s", a.Status, a.Body)
		}
		// The class, with the stack's budget (the defaults of R-API-016 are the configuration's, q=200).
		if p := a.Header.Get("RateLimit-Policy"); !strings.HasPrefix(p, `"read";q=`) {
			t.Errorf("RateLimit-Policy %q", p)
		}
		if a.Header.Get("Cache-Control") != "no-store" || a.Header.Get("Link") != "" {
			t.Errorf("Cache-Control %q Link %q", a.Header.Get("Cache-Control"), a.Header.Get("Link"))
		}
	})
	t.Run("R-API-060 without a credential the class is anonymous", func(t *testing.T) {
		f := f.at(t)
		if p := f.st.Do(limited, "GET", "/api/v1/search/suggestions?q=npm", "", nil).Header.Get("RateLimit-Policy"); !strings.HasPrefix(p, `"anonymous";`) {
			t.Errorf("RateLimit-Policy %q", p)
		}
	})
}

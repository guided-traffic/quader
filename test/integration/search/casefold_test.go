//go:build integration

package search

import (
	"encoding/json"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/guided-traffic/quader/internal/textfold"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_HA_013_ASearchFindsALetterOutsideASCIIInEitherCase: the database orders and classifies text like C (Q-HA-510), so it folds
// ASCII letters only; Quader folds (Q-HA-511). On the worked rows (fixture): a package whose name holds an Ö, stored by SQL without
// its folds as before migration 00172 and folded by the fill of `quader migrate` (as is a row stored with empty folds, Q-HA-571), and
// a person whose display name holds one, are suggested for "ölmann" and for "ÖLMANN"; the package ranks first because statement A
// finds its name's prefix.
func TestR_HA_013_ASearchFindsALetterOutsideASCIIInEitherCase(t *testing.T) {
	f := newFixture(t)
	id := f.st.Number(`INSERT INTO packages (repo_id, name, display_name)
		SELECT r.id, 'Ölmann.werkzeuge', 'Ölmann.Werkzeuge' FROM repositories r JOIN project p ON p.id = r.project_id
		 WHERE p.key = 'web' AND r.key = 'npm-public' RETURNING id`)
	vkey, pre := f.st.VersionKey("npm", "1.0.0")
	f.st.Exec(`INSERT INTO package_versions (package_id, version, display_version, sort_key, prerelease) VALUES ($1, '1.0.0', '1.0.0', $2, $3)`, id, vkey, pre)
	// A row a writer before Q-HA-571 stored with empty folds (a journal replay's) is a row without its folds: the fill folds it too.
	empty := f.st.Number(`INSERT INTO packages (repo_id, name, display_name, name_fold, display_fold, search_words)
		SELECT r.id, 'Replayed.Image', 'Replayed.Image', '', '', '' FROM repositories r JOIN project p ON p.id = r.project_id
		 WHERE p.key = 'web' AND r.key = 'npm-public' RETURNING id`)
	f.st.FoldText()
	if got := f.st.Text(`SELECT name_fold || '|' || display_fold || '|' || search_words FROM packages WHERE id = $1`, id); got != "ölmann.werkzeuge|ölmann.werkzeuge|ölmann werkzeuge" {
		t.Fatalf("the fill wrote %q", got)
	}
	if got := f.st.Text(`SELECT name_fold || '|' || display_fold || '|' || search_words FROM packages WHERE id = $1`, empty); got != "replayed.image|replayed.image|replayed image" {
		t.Fatalf("the fill wrote %q over the empty folds", got)
	}
	hans := f.st.User("hans")
	f.st.Exec(`UPDATE app_user SET display_name = 'Hans Ölmann' WHERE principal_id = $1::uuid`, hans.ID)

	for _, q := range []string{"ölmann", "ÖLMANN"} {
		t.Run("R-API-064 the package Ölmann.Werkzeuge is the first suggestion for "+q, func(t *testing.T) {
			f := f.at(t)
			if got := f.suggest(f.tokAda, q, "&kind=package").pkgs(); len(got) == 0 || got[0] != "Ölmann.Werkzeuge@web/npm-public" {
				t.Fatalf("packages %v", got)
			}
		})
		t.Run("R-API-029 the package list finds Ölmann.Werkzeuge by q="+q+", first by relevance", func(t *testing.T) {
			f := f.at(t)
			a := f.st.Do(f.r, "GET", "/api/v1/packages?sort=relevance&q="+url.QueryEscape(q), f.tokAda, nil)
			var list struct {
				Items []struct{ Name string } `json:"items"`
			}
			if a.Status != 200 || json.Unmarshal(a.Body, &list) != nil || len(list.Items) == 0 || list.Items[0].Name != "Ölmann.Werkzeuge" {
				t.Fatalf("%d %s", a.Status, a.Body)
			}
		})
		t.Run("R-API-062 the person Hans Ölmann is suggested for "+q, func(t *testing.T) {
			f := f.at(t)
			var names []string
			if s := f.suggest(f.tokAda, q, "&kind=user"); s.Users != nil {
				for _, u := range s.Users.Items {
					names = append(names, u.Username)
				}
			}
			if !slices.Equal(names, []string{"hans"}) {
				t.Fatalf("users %v", names)
			}
		})
	}
}

// TestR_HA_013_NoIndexOrStoredColumnFoldsCase reads the migrated schema: no index (its expression or its predicate), no stored
// generated column and no function of the schema folds or classifies a letter, and a stored or indexed text vector is built of words
// Quader folded (Q-HA-511). The full-text search of the documentation finds an entry whose text holds "Ölmann" by "ölmann" and by
// "ÖLMANN": the parser under C reads the folded words as they are.
func TestR_HA_013_NoIndexOrStoredColumnFoldsCase(t *testing.T) {
	st := testenv.NewStack(t, testenv.StackOptions{Name: "casefold"})
	fold := regexp.MustCompile(`(?i)\b(lower|upper|initcap|casefold)\(|\bilike\b|~\*|~~\*|\[\[:(alpha|alnum|upper|lower|word):\]\]|jsonb_to_tsvector`)
	vector := regexp.MustCompile(`to_tsvector\('simple'::regconfig, (COALESCE\()?(\w+)`)
	var defs []string
	st.Query(`SELECT 'index ' || indexname || ': ' || indexdef FROM pg_indexes WHERE schemaname = current_schema()
	          UNION ALL
	          SELECT 'column ' || c.relname || '.' || a.attname || ': ' || pg_get_expr(d.adbin, d.adrelid)
	            FROM pg_attribute a JOIN pg_class c ON c.oid = a.attrelid JOIN pg_namespace n ON n.oid = c.relnamespace
	            JOIN pg_attrdef d ON d.adrelid = a.attrelid AND d.adnum = a.attnum
	           WHERE n.nspname = current_schema() AND a.attgenerated = 's'
	          UNION ALL
	          SELECT 'function ' || p.proname || ': ' || p.prosrc FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
	           WHERE n.nspname = current_schema()`, func(r pgx.Rows) error {
		var d string
		if err := r.Scan(&d); err != nil {
			return err
		}
		defs = append(defs, d)
		return nil
	})
	if len(defs) < 100 {
		t.Fatalf("read %d definitions of the schema; the query reads the wrong schema", len(defs))
	}
	for _, d := range defs {
		if m := fold.FindString(d); m != "" {
			t.Errorf("%s folds case in the database (%s)", d, m)
		}
		for _, m := range vector.FindAllStringSubmatch(d, -1) {
			if !strings.HasSuffix(m[2], "_words") && m[2] != "search_text" {
				t.Errorf("%s builds a vector of %s, which is no text of folded words", d, m[2])
			}
		}
	}

	st.Repository("galaxy", "local", "ansible", `{}`)
	st.Exec(`INSERT INTO ansible_version_docs (repo_id, name, version, source, generator, entry_count, total_bytes)
	         SELECT id, 'acme.tools', '1.0.0', 'generated', 1, 1, 0 FROM repositories WHERE key = 'galaxy'`)
	st.Exec(`INSERT INTO ansible_doc_entries (repo_id, name, version, content_type, content_name, has_docs, search_text)
	         SELECT id, 'acme.tools', '1.0.0', 'module', 'pruefer', false, $1 FROM repositories WHERE key = 'galaxy'`,
		textfold.WordText("Prüft die Werkzeuge von Hans Ölmann"))
	for _, q := range []string{"ölmann", "ÖLMANN", "Ölm prüft"} {
		t.Run("R-ANS-036 the documentation's full text finds Ölmann by "+q, func(t *testing.T) {
			st := st.For(t)
			if n := st.Number(`SELECT count(*) FROM ansible_doc_entries WHERE search @@ prefix_tsquery($1)`, textfold.PrefixQuery(q)); n != 1 {
				t.Fatalf("%d entries for %s", n, textfold.PrefixQuery(q))
			}
		})
	}

	// The longest pattern a text gives compiles; the pattern of a longer text matches nothing, alone and anchored as a whole name is.
	t.Run("R-HA-013 the pattern of a text is bounded", func(t *testing.T) {
		st := st.For(t)
		for n, want := range map[int]string{1024: "true|true", 1025: "false|false"} {
			text := strings.Repeat("ö", n)
			if got := st.Text(`SELECT ($1::text ~ $2) || '|' || ($1 ~ ('^' || $2 || '$'))`, text, textfold.Pattern(text)); got != want {
				t.Errorf("%d characters match their own pattern: %s, want %s", n, got, want)
			}
		}
		if got := st.Text(`SELECT (E'' ~ $1) || '|' || (E'a\nb' ~ $1)`, textfold.Pattern(strings.Repeat("a", 1025))); got != "false|false" {
			t.Errorf("the pattern of a longer text matches an empty text or one of two lines: %s", got)
		}
	})
}

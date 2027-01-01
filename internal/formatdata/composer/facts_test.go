package composer

import (
	"context"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/packages/dependents"
	"github.com/guided-traffic/quader/internal/packages/runtimes"
	"github.com/guided-traffic/quader/internal/vuln/runtimeeol"
)

// TestR_COMPOSER_026_TheEntryNamesItsDependenciesAndItsPHP: a version's dependencies are the members of require by their names in lower
// case and their constraints as written, the platform packages and require-dev left out; its runtime is the constraint of require.php,
// none without it. Microseconds, entries of a few hundred bytes.
func TestR_COMPOSER_026_TheEntryNamesItsDependenciesAndItsPHP(t *testing.T) {
	raw := []byte(`{"version":"7.2.1","require":{"php":">=8.2","ext-mbstring":"*","lib-pcre":">=8","Symfony/String":"^6.4|^7.0",` +
		`"psr/container":"^1.1 || ^2.0"},"require-dev":{"psr/log":"^1|^2|^3"}}`)
	want := []dependents.Dependency{
		{Name: "symfony/string", Kind: kindRequire, Range: "^6.4|^7.0"},
		{Name: "psr/container", Kind: kindRequire, Range: "^1.1 || ^2.0"},
	}
	if got := Dependencies(raw); !slices.Equal(got, want) {
		t.Errorf("Dependencies = %+v, want %+v", got, want)
	}
	for _, c := range []struct {
		entry string
		want  []runtimes.Need
	}{
		{`{"require":{"php":">=8.1"}}`, []runtimes.Need{{Product: runtimeeol.ProductPHP, Declared: ">=8.1"}}},
		{`{"require":{"php":"^7.4 || ^8.0","ext-json":"*"}}`, []runtimes.Need{{Product: runtimeeol.ProductPHP, Declared: "^7.4 || ^8.0"}}},
		{`{"require":{"PHP":"~8.1.0"}}`, []runtimes.Need{{Product: runtimeeol.ProductPHP, Declared: "~8.1.0"}}},
		{`{"require":{"ext-json":"*"},"require-dev":{"php":">=8.3"}}`, nil},
		{`{"require":["php"]}`, nil},
		{`not json`, nil},
	} {
		if got := Runtimes([]byte(c.entry)); !slices.Equal(got, c.want) {
			t.Errorf("Runtimes(%s) = %+v, want %+v", c.entry, got, c.want)
		}
	}
	if got := Dependencies([]byte(`{"require":{"php":">=8.1"}}`)); got != nil {
		t.Errorf("an entry that requires the platform alone names %+v", got)
	}
}

// written keeps the arguments of the last statement of a transaction that answers none.
type written struct {
	q.DBTX
	args []any
}

func (w *written) Exec(_ context.Context, _ string, args ...any) (pgconn.CommandTag, error) {
	w.args = args
	return pgconn.CommandTag{}, nil
}

// TestR_COMPOSER_026_ANULInADependencysNameIsNotStored: a composer.json may state a NUL in a name of its require, which no text column
// takes; the row holds the replacement character in its place. Unit, one entry, microseconds.
func TestR_COMPOSER_026_ANULInADependencysNameIsNotStored(t *testing.T) {
	var db written
	entry := []byte(`{"require":{"acme/li\u0000b":"^1.0"}}`)
	if err := dependents.Put(t.Context(), q.New(&db), 1, Dependencies(entry)); err != nil {
		t.Fatal(err)
	}
	if names, ok := db.args[0].([]string); !ok || !slices.Equal(names, []string{"acme/li\uFFFDb"}) {
		t.Errorf("the names written are %q, want the NUL replaced", db.args[0])
	}
}

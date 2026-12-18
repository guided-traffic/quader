package composer

import (
	"testing"

	"github.com/guided-traffic/quader/internal/formats/composer/minify"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// TestR_COMPOSER_005_AStoredEntryKeepsTimeInUTC: the stored members of a version's entry are composer.json's without name, which the row
// holds, and with time rewritten as RFC 3339 in UTC to the second, as Packagist writes it (Q-COMPOSER-15); the members keep their order.
func TestR_COMPOSER_005_AStoredEntryKeepsTimeInUTC(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{`{"name":"acme/hello","time":"2026-01-02 03:04:05","type":"library"}`, `{"time":"2026-01-02T03:04:05+00:00","type":"library"}`},
		{`{"name":"acme/hello","time":"2026-01-02T05:04:05+02:00"}`, `{"time":"2026-01-02T03:04:05+00:00"}`},
		{`{"name":"acme/hello","time":"2026-01-02"}`, `{"time":"2026-01-02T00:00:00+00:00"}`},
		{`{"name":"acme/hello"}`, `{}`},
		{`{"description":"x","name":"acme/hello","license":"MIT"}`, `{"description":"x","license":"MIT"}`},
	} {
		ms, err := minify.ParseEntry([]byte(c.in), untrusted.DefaultLimits())
		if err != nil {
			t.Fatal(err)
		}
		got, err := keptMembers(ms)
		if err != nil || string(got) != c.want {
			t.Errorf("%s: %s %v, want %s", c.in, got, err, c.want)
		}
	}
}

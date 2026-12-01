//go:build integration

package postgres

import (
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
)

// TestR_HA_013_AReplicaRefusesADatabaseThatDoesNotOrderTextLikeC opens a replica on two empty databases of the stack's server
// whose text follows a language: the image's default of the C library, and ICU with C for the operating system's settings. The
// unit test decides over rows; this one shows that the server's row reaches the decision, the provider included (Q-HA-510).
func TestR_HA_013_AReplicaRefusesADatabaseThatDoesNotOrderTextLikeC(t *testing.T) {
	s := getStack(t)
	for _, tc := range []struct{ name, options, found string }{
		{
			"libc en_US.utf8", "TEMPLATE template0 ENCODING 'UTF8' LOCALE_PROVIDER libc LOCALE 'en_US.utf8'",
			"has the provider libc, LC_COLLATE 'en_US.utf8' and LC_CTYPE 'en_US.utf8'",
		},
		{
			"ICU de-DE", "TEMPLATE template0 ENCODING 'UTF8' LOCALE_PROVIDER icu ICU_LOCALE 'de-DE' LC_COLLATE 'C' LC_CTYPE 'C'",
			"has the provider ICU with the locale 'de-DE', LC_COLLATE 'C' and LC_CTYPE 'C'",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			name, _ := s.newDatabaseWith(t, tc.options)
			db, err := postgres.Open(ctxT(t, 30*time.Second), s.config(t, name), "it-collation", meta.RoleWeb, quiet)
			if err == nil {
				db.Close()
				t.Fatal("Open succeeded on a database whose text follows a language")
			}
			for _, want := range []string{tc.found, "CREATE DATABASE \"" + name + "\" TEMPLATE template0 ENCODING 'UTF8' LOCALE_PROVIDER libc LC_COLLATE 'C' LC_CTYPE 'C'"} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("Open: %v\nwant the message to contain %q", err, want)
				}
			}
		})
	}
}

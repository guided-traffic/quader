package postgres

import (
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// TestR_HA_013_ADatabaseStartsOnlyWhenItOrdersAndClassifiesTextLikeC decides over the rows DatabaseLocale reads from the servers
// Quader supports: PostgreSQL 16 knows libc and ICU, 17 adds builtin with C and C.UTF-8, 18 adds PG_UNICODE_FAST (Q-HA-510).
func TestR_HA_013_ADatabaseStartsOnlyWhenItOrdersAndClassifiesTextLikeC(t *testing.T) {
	for _, tc := range []struct {
		name    string
		version int // the server version the row comes from; the decision does not depend on it
		row     q.DatabaseLocaleRow
		ok      bool
	}{
		{"libc C", 16, q.DatabaseLocaleRow{Provider: "c", LcCollate: "C", LcCtype: "C"}, true},
		{"libc POSIX", 18, q.DatabaseLocaleRow{Provider: "c", LcCollate: "POSIX", LcCtype: "POSIX"}, true},
		{"libc C collation, POSIX character type", 17, q.DatabaseLocaleRow{Provider: "c", LcCollate: "C", LcCtype: "POSIX"}, true},
		{"libc, the image's default language", 18, q.DatabaseLocaleRow{Provider: "c", LcCollate: "en_US.utf8", LcCtype: "en_US.utf8"}, false},
		{"libc C collation, language character type", 18, q.DatabaseLocaleRow{Provider: "c", LcCollate: "C", LcCtype: "en_US.utf8"}, false},
		{"libc language collation, C character type", 16, q.DatabaseLocaleRow{Provider: "c", LcCollate: "de_DE.UTF-8", LcCtype: "C"}, false},
		{"libc C.UTF-8 of the C library", 18, q.DatabaseLocaleRow{Provider: "c", LcCollate: "C.UTF-8", LcCtype: "C.UTF-8"}, false},
		{"ICU on 16", 16, q.DatabaseLocaleRow{Provider: "i", LcCollate: "C", LcCtype: "C", ProviderLocale: "en-US"}, false},
		{"ICU und on 18", 18, q.DatabaseLocaleRow{Provider: "i", LcCollate: "C", LcCtype: "C", ProviderLocale: "und"}, false},
		{"builtin C", 17, q.DatabaseLocaleRow{Provider: "b", LcCollate: "C", LcCtype: "C", ProviderLocale: "C"}, true},
		{
			"builtin C with a language character type for the text search parser", 18,
			q.DatabaseLocaleRow{Provider: "b", LcCollate: "C", LcCtype: "en_US.utf8", ProviderLocale: "C"},
			false,
		},
		{
			"builtin C with a language LC_COLLATE", 18,
			q.DatabaseLocaleRow{Provider: "b", LcCollate: "en_US.utf8", LcCtype: "C", ProviderLocale: "C"},
			false,
		},
		{"builtin C.UTF-8", 17, q.DatabaseLocaleRow{Provider: "b", LcCollate: "C", LcCtype: "C", ProviderLocale: "C.UTF-8"}, false},
		{"builtin PG_UNICODE_FAST", 18, q.DatabaseLocaleRow{Provider: "b", LcCollate: "C", LcCtype: "C", ProviderLocale: "PG_UNICODE_FAST"}, false},
		{"a provider of a later version", 19, q.DatabaseLocaleRow{Provider: "x", LcCollate: "C", LcCtype: "C"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			found, ok := localeFits(tc.row)
			if ok != tc.ok {
				t.Fatalf("PostgreSQL %d, %+v: fits %v, want %v (%s)", tc.version, tc.row, ok, tc.ok, found)
			}
			for _, want := range []string{"LC_COLLATE '" + tc.row.LcCollate + "'", "LC_CTYPE '" + tc.row.LcCtype + "'"} {
				if !strings.Contains(found, want) {
					t.Errorf("found = %q, want it to name %s", found, want)
				}
			}
			if tc.row.ProviderLocale != "" && !strings.Contains(found, "'"+tc.row.ProviderLocale+"'") {
				t.Errorf("found = %q, want it to name the locale %q", found, tc.row.ProviderLocale)
			}
		})
	}
}

// TestR_HA_013_TheRefusalNamesTheStatementThatCreatesAFittingDatabase checks the statement of the message.
func TestR_HA_013_TheRefusalNamesTheStatementThatCreatesAFittingDatabase(t *testing.T) {
	got := createDatabaseHint("quader")
	for _, want := range []string{
		`CREATE DATABASE "quader" TEMPLATE template0 ENCODING 'UTF8' LOCALE_PROVIDER libc LC_COLLATE 'C' LC_CTYPE 'C'`,
		"localeCollate: C and localeCType: C",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("hint = %q, want it to contain %q", got, want)
		}
	}
}

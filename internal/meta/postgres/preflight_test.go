package postgres

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// serverRows answers the preflight's two one-row questions, the server's information first and the database's collation after it.
type serverRows struct {
	q.DBTX
	rows [][]any
}

func (s *serverRows) QueryRow(context.Context, string, ...any) pgx.Row {
	if len(s.rows) == 0 {
		return valuesRow(nil)
	}
	row := s.rows[0]
	s.rows = s.rows[1:]
	return valuesRow(row)
}

// valuesRow is one row of a stubbed answer; an empty one is a question the test does not expect.
type valuesRow []any

func (r valuesRow) Scan(dest ...any) error {
	if len(r) != len(dest) {
		return errors.New("no stubbed row for this question")
	}
	for i, d := range dest {
		reflect.ValueOf(d).Elem().Set(reflect.ValueOf(r[i]))
	}
	return nil
}

// TestR_HA_013_AServerOlderThanPostgreSQL18IsRefused: the refusal names the version found and the minimum, and comes before the
// database is asked anything else.
func TestR_HA_013_AServerOlderThanPostgreSQL18IsRefused(t *testing.T) {
	for _, tc := range []struct {
		num     int32
		version string
		refused bool
	}{
		{160016, "16.16", true},
		{170012, "17.12", true},
		{180007, "18.7", false},
		{190000, "19.0", false},
	} {
		t.Run(tc.version, func(t *testing.T) {
			db := &serverRows{rows: [][]any{
				{tc.num, tc.version, "UTF8", "quader_app", false, int32(100), int32(3)},
				{"c", "C", "C", ""},
			}}
			info, err := serverChecks(t.Context(), db, config.Database{Name: "quader"})
			if info.VersionNum != tc.num {
				t.Errorf("the checked server is %d, want %d", info.VersionNum, tc.num)
			}
			if !tc.refused {
				if err != nil {
					t.Fatalf("refused: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatal("the server passes")
			}
			for _, want := range []string{"PostgreSQL " + tc.version + " is older", "the supported minimum 18"} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("the refusal is %q, want it to contain %q", err, want)
				}
			}
			if len(db.rows) != 1 {
				t.Error("the database was asked for its collation although its server is refused")
			}
		})
	}
}

// TestR_HA_013_ADatabaseStartsOnlyWhenItOrdersAndClassifiesTextLikeC decides over the rows DatabaseLocale reads from the servers
// Quader supports: PostgreSQL 18 knows the providers libc, ICU and builtin, the last with C, C.UTF-8 and PG_UNICODE_FAST (Q-HA-510).
func TestR_HA_013_ADatabaseStartsOnlyWhenItOrdersAndClassifiesTextLikeC(t *testing.T) {
	for _, tc := range []struct {
		name string
		row  q.DatabaseLocaleRow
		ok   bool
	}{
		{"libc C", q.DatabaseLocaleRow{Provider: "c", LcCollate: "C", LcCtype: "C"}, true},
		{"libc POSIX", q.DatabaseLocaleRow{Provider: "c", LcCollate: "POSIX", LcCtype: "POSIX"}, true},
		{"libc C collation, POSIX character type", q.DatabaseLocaleRow{Provider: "c", LcCollate: "C", LcCtype: "POSIX"}, true},
		{"libc, the image's default language", q.DatabaseLocaleRow{Provider: "c", LcCollate: "en_US.utf8", LcCtype: "en_US.utf8"}, false},
		{"libc C collation, language character type", q.DatabaseLocaleRow{Provider: "c", LcCollate: "C", LcCtype: "en_US.utf8"}, false},
		{"libc language collation, C character type", q.DatabaseLocaleRow{Provider: "c", LcCollate: "de_DE.UTF-8", LcCtype: "C"}, false},
		{"libc C.UTF-8 of the C library", q.DatabaseLocaleRow{Provider: "c", LcCollate: "C.UTF-8", LcCtype: "C.UTF-8"}, false},
		{"ICU en-US", q.DatabaseLocaleRow{Provider: "i", LcCollate: "C", LcCtype: "C", ProviderLocale: "en-US"}, false},
		{"ICU und", q.DatabaseLocaleRow{Provider: "i", LcCollate: "C", LcCtype: "C", ProviderLocale: "und"}, false},
		{"builtin C", q.DatabaseLocaleRow{Provider: "b", LcCollate: "C", LcCtype: "C", ProviderLocale: "C"}, true},
		{
			"builtin C with a language character type for the text search parser",
			q.DatabaseLocaleRow{Provider: "b", LcCollate: "C", LcCtype: "en_US.utf8", ProviderLocale: "C"},
			false,
		},
		{
			"builtin C with a language LC_COLLATE",
			q.DatabaseLocaleRow{Provider: "b", LcCollate: "en_US.utf8", LcCtype: "C", ProviderLocale: "C"},
			false,
		},
		{"builtin C.UTF-8", q.DatabaseLocaleRow{Provider: "b", LcCollate: "C", LcCtype: "C", ProviderLocale: "C.UTF-8"}, false},
		{"builtin PG_UNICODE_FAST", q.DatabaseLocaleRow{Provider: "b", LcCollate: "C", LcCtype: "C", ProviderLocale: "PG_UNICODE_FAST"}, false},
		{"a provider of a later version", q.DatabaseLocaleRow{Provider: "x", LcCollate: "C", LcCtype: "C"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			found, ok := localeFits(tc.row)
			if ok != tc.ok {
				t.Fatalf("%+v: fits %v, want %v (%s)", tc.row, ok, tc.ok, found)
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

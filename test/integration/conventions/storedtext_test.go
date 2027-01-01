//go:build integration

package conventions

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/guided-traffic/quader/internal/storedtext"
)

// TestR_ARCH_028_StorableIsWhatJsonbTakes: PostgreSQL's jsonb takes a document exactly when storedtext.Storable says so, at the limits of
// numeric too, and takes what storedtext.JSON made of one it refuses for its text; its text takes what storedtext.Clean made. A table of
// bytes in one database, about 0.04 s beside the clone.
func TestR_ARCH_028_StorableIsWhatJsonbTakes(t *testing.T) {
	conn, ctx := schema(t), context.Background()
	takes := func(sql string, v any) bool {
		t.Helper()
		_, err := conn.Exec(ctx, sql, v)
		var pe *pgconn.PgError
		if err != nil && !errors.As(err, &pe) {
			t.Fatal(err)
		}
		return err == nil
	}
	const cast = `SELECT convert_from($1::bytea, 'UTF8')::jsonb`
	for _, doc := range []string{
		`{"a":["b\n\u0001",1.5e3,-0,null]}`, `"\u0000"`, `{"\u0000":1}`, `"\\u0000"`, `"\\\u0000"`, `"\uD83D\uDE00"`, `"\ud83d."`, `"\ud83d"`,
		`"\ude00"`, `"\ud83d\ud83d\ude00"`, "\"Caf\xe9\"", `1e131071`, `1e131072`, `0.1e131071`, `1.5e-16382`, `1.5e-16383`, `1e999999999999999999999`, `{"a":`,
	} {
		if got, want := storedtext.Storable([]byte(doc)), takes(cast, []byte(doc)); got != want {
			t.Errorf("Storable(%q) = %v, and jsonb takes it: %v", doc, got, want)
		}
	}
	for _, doc := range []string{`{"\u0000":"\ud83d\u0000"}`, "\"Caf\xe9\"", `"\\\u0000\ude00"`, `{"a":[1e131072,1.5e-16383,1]}`} {
		if clean := storedtext.JSON([]byte(doc)); !takes(cast, clean) {
			t.Errorf("jsonb refuses %q, which JSON made of %q", clean, doc)
		}
	}
	for _, s := range []string{"a\x00b", "Caf\xe9"} {
		if takes(`SELECT $1::text`, s) || !takes(`SELECT $1::text`, storedtext.Clean(s)) {
			t.Errorf("text takes %q as it is, or refuses it cleaned", s)
		}
	}
}

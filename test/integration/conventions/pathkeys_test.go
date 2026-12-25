//go:build integration

package conventions

import (
	"context"
	"encoding/hex"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/guided-traffic/quader/internal/repository"
)

// keyText is the length of a text or bytea value of an index key and where the length comes from.
type keyText struct {
	bytes int
	why   string
}

// A directory of an upstream and a file's path below it are the two parts of one path of the repository.
const (
	listedFile = 1024 // release.validPath (deb), repodata.MaxLocationBytes (rpm)
	listedDir  = repository.MaxPathBytes - listedFile - 1
)

// shorterPath are the path columns with a bound of their own below repository.MaxPathBytes, which their key needs.
var shorterPath = map[string]keyText{
	"deb_remote_descriptions.index_path": {listedFile, "a file a Release lists"},
	"deb_remote_entries.index_path":      {listedFile, "a file a Release lists"},
	"deb_remote_files.path":              {listedFile, "a file a Release lists"},
	"deb_remote_index_generations.path":  {listedFile, "a file a Release lists"},
	"deb_remote_indexes.path":            {listedFile, "a file a Release lists"},
	"rpm_remote_packages.path":           {listedFile, "a package's location in the metadata"},
}

// besidePath are the longest values the code writes into the other text and bytea columns of a key that holds a path.
var besidePath = map[string]keyText{
	"apk_remote_entries.name":          {128, "the column's check"},
	"apk_remote_entries.version":       {128, "the column's check"},
	"deb_remote_descriptions.dir":      {listedDir, "the directory above the listed file"},
	"deb_remote_descriptions.md5":      {32, "the column's check"},
	"deb_remote_entries.dir":           {listedDir, "the directory above the listed file"},
	"deb_remote_files.dir":             {listedDir, "the directory above the listed file"},
	"deb_remote_files.sha256":          {32, "a digest"},
	"deb_remote_index_generations.dir": {listedDir, "the directory above the listed file"},
	"deb_remote_indexes.dir":           {listedDir, "the directory above the listed file"},
	"pending_sidecars.algorithm":       {6, "sha256, sha512"},
	"pending_sidecars.uploader":        {36, "a principal's or a token's UUID"},
	"remote_cache_entries.variant":     {4, "the generic format's name; a longer variant stands beside a path of its format's own, shorter grammar"},
	"rpm_remote_packages.root":         {listedDir, "the directory above the location"},
	"tf_module_views.name":             {194, "the check of tf_versions"},
	"tf_module_views.version":          {128, "the check of tf_versions"},
	"ui_assets.locale":                 {16, "a locale's tag"},
}

// randomText is n bytes of letters and digits, which no index compresses.
func randomText(r *rand.Rand, n int) string {
	const alphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	b := make([]byte, n)
	for i := range b {
		b[i] = alphabet[r.IntN(len(alphabet))]
	}
	return string(b)
}

// randomPath is a path of n bytes in segments of 200 whose last has one byte: a key that holds the folder twice is longest with it.
func randomPath(r *rand.Rand, n int) string {
	b := []byte(randomText(r, n))
	for i := 200; i < n-3; i += 201 {
		b[i] = '/'
	}
	b[n-2] = '/'
	return string(b)
}

// TestR_STOR_003_EveryKeyHoldsAPathOfTheBound: a btree index row holds at most 2,704 bytes, and PostgreSQL refuses a longer one only
// when text that does not compress arrives, as an internal error. So every btree index of the schema whose key reads a text column named
// path or *_path takes one row with a path of repository.MaxPathBytes random letters beside the longest companions the code writes, in
// a twin of its table without rows, checks and conditions. A table added later is found by the query; a text column beside its path
// needs a line in besidePath. One insert per index, about 30; 60 KB.
func TestR_STOR_003_EveryKeyHoldsAPathOfTheBound(t *testing.T) {
	conn := schema(t)
	ctx := context.Background()
	type column struct{ Name, Type string }
	type index struct {
		Table, Name string
		Keys        []string
		Columns     []column
	}
	rows, err := conn.Query(ctx, `
WITH keys AS (
  SELECT i.indexrelid, i.indrelid, ARRAY(SELECT pg_get_indexdef(i.indexrelid, k, true) FROM generate_series(1, i.indnkeyatts) k ORDER BY k) AS keys
    FROM pg_index i
    JOIN pg_class ic ON ic.oid = i.indexrelid
    JOIN pg_am am ON am.oid = ic.relam AND am.amname = 'btree'
    JOIN pg_namespace n ON n.oid = ic.relnamespace AND n.nspname = 'quader'
), columns AS (
  SELECT k.indexrelid, a.attnum, a.attname::text AS name, format_type(a.atttypid, NULL) AS type
    FROM keys k JOIN pg_attribute a ON a.attrelid = k.indrelid AND a.attnum > 0 AND NOT a.attisdropped
   WHERE array_to_string(k.keys, ' ') ~ ('\m' || a.attname || '\M')
)
SELECT k.indrelid::regclass::text, k.indexrelid::regclass::text, k.keys,
       ARRAY(SELECT c.name FROM columns c WHERE c.indexrelid = k.indexrelid ORDER BY c.attnum),
       ARRAY(SELECT c.type FROM columns c WHERE c.indexrelid = k.indexrelid ORDER BY c.attnum)
  FROM keys k
 WHERE EXISTS (SELECT 1 FROM columns c WHERE c.indexrelid = k.indexrelid AND c.type = 'text' AND c.name ~ '(^|_)path$')
 ORDER BY 1, 2`)
	if err != nil {
		t.Fatal(err)
	}
	indexes, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (index, error) {
		var (
			x            index
			names, types []string
		)
		err := row.Scan(&x.Table, &x.Name, &x.Keys, &names, &types)
		for i := range names {
			x.Columns = append(x.Columns, column{names[i], types[i]})
		}
		return x, err
	})
	if err != nil {
		t.Fatal(err)
	}
	found, used := map[string]bool{}, map[string]bool{}
	r := rand.New(rand.NewPCG(1, 2))
	for _, x := range indexes {
		found[x.Name] = true
		full := randomPath(r, repository.MaxPathBytes)
		var names, values []string
		for _, c := range x.Columns {
			at := x.Table + "." + c.Name
			value := ""
			switch short, isShort := shorterPath[at]; {
			case c.Type == "text" && c.Name == "parent_path":
				value = full[:strings.LastIndexByte(full, '/')]
			case isShort:
				used[at] = true
				value = randomPath(r, short.bytes)
			case c.Type == "text" && (c.Name == "path" || strings.HasSuffix(c.Name, "_path")):
				value = full
			case c.Type == "text", c.Type == "bytea":
				beside, ok := besidePath[at]
				if !ok {
					t.Errorf("%s holds %s beside a path: say in besidePath what the longest value is the code writes, and why", x.Name, at)
					continue
				}
				used[at] = true
				if value = randomText(r, beside.bytes); c.Type == "bytea" {
					value = `\x` + hex.EncodeToString([]byte(value))
				}
			case c.Type == "uuid":
				value = "0193a7c4-5e21-7c3a-9b1e-2f4d6a8c0e12"
			case c.Type == "timestamp with time zone":
				value = "2026-12-24T00:00:00.123456Z"
			case c.Type == "bigint", c.Type == "integer":
				value = "2147483647"
			default:
				t.Errorf("%s: no value for %s of type %s", x.Name, at, c.Type)
				continue
			}
			names, values = append(names, c.Name), append(values, "'"+value+"'")
		}
		// The names come from the catalogue and the values from this test; none holds a quote.
		_, err := conn.Exec(ctx, "CREATE TEMP TABLE twin AS SELECT * FROM quader."+x.Table+" WITH NO DATA;"+
			" CREATE INDEX ON twin ("+strings.Join(x.Keys, ", ")+");"+
			" INSERT INTO twin ("+strings.Join(names, ", ")+") VALUES ("+strings.Join(values, ", ")+");"+
			" DROP TABLE twin")
		if err != nil {
			t.Errorf("%s (%s) does not take a path of the bound: %v", x.Name, strings.Join(x.Keys, ", "), err)
		}
	}
	for _, name := range []string{"items_live_path", "items_trash", "items_children", "items_child_folders", "file_link_repository", "remote_cache_entries_pkey"} {
		if !found[name] {
			t.Errorf("the query did not find %s among %d indexes", name, len(indexes))
		}
	}
	for _, list := range []map[string]keyText{shorterPath, besidePath} {
		for at, v := range list {
			if !used[at] {
				t.Errorf("no key reads %s (%s) any more: take the line out", at, v.why)
			}
		}
	}
}

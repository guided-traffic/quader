package cluster

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

// advisoryName matches the name of an advisory-lock function and its opening parenthesis; advisoryCalls reads the arguments to the
// parenthesis that closes it, however deeply they nest.
var advisoryName = regexp.MustCompile(`(?i)\bpg_(try_)?advisory_(xact_)?(lock|unlock)(_shared|_all)?\s*\(`)

// advisoryCall is one call: its text, the suffix of its name (_shared, _all or ""), and its arguments; closed is false when its
// parenthesis does not close in the source.
type advisoryCall struct {
	text, suffix, args string
	closed             bool
}

// advisoryCalls finds every call of an advisory-lock function in src. The arguments run to the parenthesis that closes the call's,
// counting nested ones and skipping SQL string literals (a doubled quote inside one included), so a key built by a function of a function
// (hashtextextended(… sqlc.arg(…) …)) is read whole.
func advisoryCalls(src string) []advisoryCall {
	var out []advisoryCall
	for _, m := range advisoryName.FindAllStringSubmatchIndex(src, -1) {
		var c advisoryCall
		if m[8] >= 0 { // the group of _shared or _all took part
			c.suffix = strings.ToLower(src[m[8]:m[9]])
		}
		end := closingParen(src, m[1])
		if end < 0 {
			c.text = src[m[0]:min(len(src), m[1]+80)]
			out = append(out, c)
			continue
		}
		c.text, c.args, c.closed = src[m[0]:end+1], src[m[1]:end], true
		out = append(out, c)
	}
	return out
}

// closingParen returns the index of the parenthesis that closes the one before from, or -1.
func closingParen(src string, from int) int {
	depth := 1
	for i := from; i < len(src); i++ {
		switch src[i] {
		case '\'':
			for i++; i < len(src); i++ {
				if src[i] == '\'' {
					if i+1 < len(src) && src[i+1] == '\'' {
						i++
						continue
					}
					break
				}
			}
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

var (
	// categoryLiteral and categoryBound are the first arguments R-ARCH-017 takes: a registered category's number, or a placeholder the
	// caller binds to a constant of locks.go.
	categoryLiteral = regexp.MustCompile(`^\d+$`)
	categoryBound   = regexp.MustCompile(`^(\$\d+|%d|@\w+)(::\w+)?$`)
	// plainKey is the second argument R-ARCH-017 takes: a placeholder, an integer or a column, with casts; never an expression that
	// computes the key, such as a hash of a name.
	plainKey = regexp.MustCompile(`(?i)^(\$\d+|%d|@\w+|sqlc\.n?arg\(\w+\)|\d+|[a-z_]\w*(\.[a-z_]\w*)?)(::\w+)*$`)
)

type lockViolation struct{ file, call, why string }

// checkAdvisoryCalls implements the source test of R-ARCH-017: every advisory
// lock takes the two-argument form, its first argument is a category constant
// (a literal of a registered category or a placeholder bound to a constant of
// locks.go), its second argument a placeholder, an integer or a column and never
// an expression such as a hash, the retired category 2 is never used, and the
// shared form appears only in the backup export code: internal/backup and the
// database half of its snapshot, internal/meta/postgres/backup_snapshot.go
// (Q-BAK-23), and in the transaction-scoped shared locks of locks.go, which the
// pre-commit step of a first publish takes (LockConfigObjectShared,
// LockRepositories, LockSettings, Q-REPO-624), a Debian remote's fill
// (LockRepositoryKey) and a fill checked with settings (LockSettings) take.
func checkAdvisoryCalls(file string, src string) []lockViolation {
	var out []lockViolation
	for _, c := range advisoryCalls(src) {
		bad := func(why string) {
			out = append(out, lockViolation{file, strings.Join(strings.Fields(c.text), " "), why})
		}
		if c.suffix == "_all" {
			continue // pg_advisory_unlock_all() takes nothing and names no lock
		}
		if !c.closed {
			bad("the call's parenthesis does not close, so its arguments cannot be checked")
			continue
		}
		parts := splitArgs(c.args)
		if len(parts) != 2 {
			bad("the single-bigint form (or a wrong argument count); use the two-int4 form with a category")
			continue
		}
		first := strings.TrimSpace(parts[0])
		switch {
		case categoryLiteral.MatchString(first):
			n, _ := strconv.Atoi(first)
			switch int32(n) {
			case LockLease, LockMigration, LockConfig, LockRepository, LockDebRemoteCoordinates, LockDebRemoteDirectory, LockGoModuleFold, LockRepositorySettings:
			case LockFetchRetired:
				bad("category 2 is retired and never reused")
			default:
				bad("first argument is not a registered category")
			}
		case categoryBound.MatchString(first):
			// bound to a category constant of locks.go by the caller
		default:
			bad("first argument must be a category constant of internal/cluster/locks.go")
		}
		if !plainKey.MatchString(strings.TrimSpace(parts[1])) {
			bad("second argument must be a placeholder, an integer or a column: no category hashes or computes its key")
		}
		if c.suffix == "_shared" && !isBackupExportCode(filepath.ToSlash(file)) && !isSharedConfigLock(filepath.ToSlash(file), c.text) {
			bad("the shared form is only for the backup export code and the transaction-scoped shared locks of locks.go")
		}
	}
	return out
}

// splitArgs splits a call's arguments at the commas outside parentheses and SQL string literals.
func splitArgs(s string) []string {
	var parts []string
	depth, start, quoted := 0, 0, false
	for i, r := range s {
		switch {
		case r == '\'':
			quoted = !quoted // '' inside a literal toggles twice
		case quoted:
		case r == '(':
			depth++
		case r == ')':
			depth--
		case r == ',' && depth == 0:
			parts = append(parts, s[start:i])
			start = i + 1
		}
	}
	return append(parts, s[start:])
}

func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("no caller")
	}
	return filepath.Join(filepath.Dir(file), "..", "..")
}

func TestAdvisoryLockCategories(t *testing.T) {
	t.Run("R-ARCH-017 the checker rejects one-argument, retired, ad-hoc and hashed forms, however deep they nest", func(t *testing.T) {
		bad := []string{
			"SELECT pg_advisory_lock(42)",
			"SELECT pg_try_advisory_lock(hashtext('x'))",
			"SELECT pg_advisory_xact_lock(7)",
			"SELECT pg_try_advisory_lock(2, 1)",
			"SELECT pg_try_advisory_lock(99, 1)",
			"SELECT pg_advisory_lock(hashtext('a'), 1)",
			"SELECT pg_advisory_lock_shared(3, 0)",
			"SELECT pg_advisory_unlock_shared(3, 0)",
			"SELECT PG_TRY_ADVISORY_LOCK(5)",
			// A key hashed from a name, nested two deep: the call is read to its closing parenthesis.
			"SELECT pg_advisory_xact_lock(hashtextextended('deb_remote_dir:' || sqlc.arg(repo_id)::bigint::text || ':' || sqlc.arg(dir)::text, 0))",
			"SELECT pg_try_advisory_xact_lock(hashtextextended('ci_jti:' || sqlc.arg(issuer_id)::text || ':' || sqlc.arg(jti)::text, 0))::boolean",
			// The two-key form with a hashed or computed second key.
			"SELECT pg_advisory_xact_lock(7, hashtextextended(sqlc.arg(dir)::text, 0)::int)",
			"SELECT pg_advisory_xact_lock($1::int, hashtext($2))",
			"SELECT pg_advisory_xact_lock(5, $1 + 1)",
			"SELECT pg_advisory_xact_lock(5, 'a,b')",
			// A parenthesis that does not close.
			"SELECT pg_advisory_xact_lock(5, (",
		}
		for _, src := range bad {
			if len(checkAdvisoryCalls("internal/x/x.go", src)) == 0 {
				t.Errorf("%q accepted", src)
			}
		}
		good := []string{
			"SELECT pg_try_advisory_lock($1::int, $2::int)",
			"SELECT pg_try_advisory_lock($1::int, 0)",
			"SELECT pg_advisory_unlock(3, 0)",
			"SELECT pg_advisory_xact_lock(4, 2)",
			"SELECT pg_advisory_xact_lock(5, 17)",
			"SELECT pg_advisory_xact_lock($1::int, $2::int)",
			"SELECT pg_advisory_unlock_all()",
			"SELECT pg_advisory_xact_lock($1::int, id)::text FROM lock_names WHERE name = 'it''s'",
			"SELECT pg_advisory_xact_lock(6, sqlc.arg(repo_id)::int)",
			"SELECT pg_advisory_xact_lock(8, l.id)",
			"SELECT pg_advisory_xact_lock($1::int, id) FROM unnest($2::int[]) AS id",
		}
		for _, src := range good {
			if v := checkAdvisoryCalls("internal/x/x.go", src); len(v) != 0 {
				t.Errorf("%q rejected: %v", src, v)
			}
		}
		if v := checkAdvisoryCalls("internal/backup/export.go", "SELECT pg_advisory_lock_shared(3, 0)"); len(v) != 0 {
			t.Errorf("the shared form in the backup export code was rejected: %v", v)
		}
		if v := checkAdvisoryCalls("internal/cluster/locks.go", "SELECT pg_advisory_xact_lock_shared($1::int, $2::int)"); len(v) != 0 {
			t.Errorf("the transaction-scoped shared lock of locks.go was rejected: %v", v)
		}
		if len(checkAdvisoryCalls("internal/cluster/locks.go", "SELECT pg_advisory_lock_shared($1::int, $2::int)")) == 0 {
			t.Error("a session-scoped shared lock in locks.go was accepted")
		}
		if len(checkAdvisoryCalls("internal/repository/x.go", "SELECT pg_advisory_xact_lock_shared($1::int, $2::int)")) == 0 {
			t.Error("the shared form outside locks.go was accepted")
		}
	})

	t.Run("R-ARCH-017 no Go source and no query of the repository breaks the category rule", func(t *testing.T) {
		root := repoRoot(t)
		var seen int
		for _, dir := range []string{"internal", "cmd"} {
			_ = filepath.WalkDir(filepath.Join(root, dir), func(path string, d os.DirEntry, err error) error {
				if err != nil || d.IsDir() {
					if d != nil && d.IsDir() && (d.Name() == "testdata" || d.Name() == "node_modules") {
						return filepath.SkipDir
					}
					return nil
				}
				name := d.Name()
				isGo := strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go")
				if !isGo && !strings.HasSuffix(name, ".sql") {
					return nil
				}
				if strings.Contains(filepath.ToSlash(path), "/internal/archtest/") || strings.HasSuffix(name, ".sql.go") {
					return nil
				}
				b, err := os.ReadFile(path)
				if err != nil {
					t.Error(err)
					return nil
				}
				rel, _ := filepath.Rel(root, path)
				if strings.HasSuffix(name, ".go") && strings.Contains(string(b), "Code generated") {
					return nil
				}
				// A call holds "_advi" in some case, letters that fold to no other: the expression, which tries every byte under
				// the race detector, reads only the few files that do.
				if !bytes.Contains(bytes.ToLower(b), []byte("_advi")) {
					return nil
				}
				for _, v := range checkAdvisoryCalls(rel, string(b)) {
					t.Errorf("%s: %s: %s", v.file, v.call, v.why)
				}
				seen += len(advisoryCalls(string(b)))
				return nil
			})
		}
		if seen == 0 {
			t.Fatal("the scan found no advisory-lock call at all; it does not look at the right files")
		}
	})

	t.Run("R-ARCH-017 the migration runner uses category 3 as this package registers it", func(t *testing.T) {
		b, err := os.ReadFile(filepath.Join(repoRoot(t), "internal", "meta", "postgres", "migrate.go"))
		if err != nil {
			t.Fatal(err)
		}
		m := regexp.MustCompile(`const lockMigration int32 = (\d+)`).FindSubmatch(b)
		if m == nil {
			t.Fatal("lockMigration not found in internal/meta/postgres/migrate.go")
		}
		if n, _ := strconv.Atoi(string(m[1])); int32(n) != LockMigration {
			t.Fatalf("migrate.go has category %s, locks.go has %d", m[1], LockMigration)
		}
	})
}

// isBackupExportCode reports whether file is part of the backup export, the only code that may take the
// migration lock shared (R-ARCH-017): the backup lane under internal/backup and the pgx half of its snapshot
// protocol, which lives in the infrastructure layer (Q-BAK-23).
func isBackupExportCode(file string) bool {
	return strings.HasPrefix(file, "internal/backup/") || file == "internal/meta/postgres/backup_snapshot.go"
}

// isSharedConfigLock reports whether call is a transaction-scoped shared lock of locks.go: LockConfigObjectShared's,
// LockRepositories', LockRepositoryKey's and LockSettings'.
func isSharedConfigLock(file, call string) bool {
	return strings.HasSuffix(file, "internal/cluster/locks.go") && strings.HasPrefix(strings.ToLower(call), "pg_advisory_xact_lock_shared(")
}

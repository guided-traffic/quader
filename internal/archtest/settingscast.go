package archtest

import (
	"regexp"
	"slices"
	"strings"
)

// The rule of architecture.md R-ARCH-008 and Q-ARCH-1563: a statement that reads a number out of a format's settings member of
// repositories.config casts it only where its text is one to four digits,
//
//	CASE WHEN (r.config -> 'oci' ->> 'days') ~ '^[0-9]{1,4}$' THEN (r.config -> 'oci' ->> 'days')::int END
//
// and reads anything else as "not set". The settings are JSON checked by a schema, and a cast that raises on the text of one row fails
// the statement for every tenant's (7.0 is an integer for JSON Schema and none for ::int). CASE is the one form in which PostgreSQL
// evaluates the test before the cast: a condition in WHERE or FILTER does not. The rule reads the sqlc queries, the migrations and the
// SQL in Go literals (checkSQLTrees), and any member of config that is not one of settingsCastTyped, so a new format has it at once.

// settingsCastWhy is the sentence every violation of the rule carries.
const settingsCastWhy = "a number of a format's settings is cast only where its text is a short run of digits, so one repository's row " +
	"cannot fail the statement for all (R-ARCH-008, Q-ARCH-1563): CASE WHEN (<value>) ~ '^[0-9]{1,4}$' THEN (<value>)::int END"

// settingsCastTyped are the members of config that belong to no format: the repository service decodes each into Go integers, which
// refuses 7.0, before it writes them.
func settingsCastTyped() []string { return []string{"remote", "virtual", "storage"} }

const (
	// settingsPath is a value read out of a config column, `r.config -> 'oci' ->> 'days'` or `config #>> '{rpm,depth}'`; group 1 of it
	// is what follows the column.
	settingsPath = `(?:\w+\.)?"?config\b"?((?:[\s)]*(?:->>?|#>>?)\s*'[^']*')+)`
	numberType   = `(?:smallint|integer|int|int2|int4|int8|bigint|numeric|decimal|real|float|float4|float8|double\s+precision)\b`
)

var (
	// settingsCast is a cast of such a value to a number, bare or as the first argument of COALESCE or NULLIF.
	settingsCast = regexp.MustCompile(`(?i)(?:\bCAST\s*\(\s*)?(?:(?:\bCOALESCE|\bNULLIF)?\s*\(\s*)*\b` + settingsPath +
		`(?:\s*,[^()]*)?[\s)]*(?:::\s*|\bAS\s+)` + numberType)
	// settingsGuard is the test directly before the cast.
	settingsGuard = regexp.MustCompile(`(?i)\bWHEN[\s(]+` + settingsPath + `[\s)]*~\s*'\^\[0-9\]\{1,4\}\$'\s*\)?\s*THEN\s*$`)
	settingsKey   = regexp.MustCompile(`[^\s'{},()>#-]+`)
)

// settingsCastScan returns the casts of one piece of SQL, without its comments, that lack the test of their own value.
func settingsCastScan(from, text string) []Violation {
	if !strings.Contains(strings.ToLower(text), "config") {
		return nil
	}
	var out []Violation
	for _, loc := range settingsCast.FindAllStringSubmatchIndex(text, -1) {
		keys := settingsKey.FindAllString(text[loc[2]:loc[3]], -1)
		if len(keys) == 0 || slices.Contains(settingsCastTyped(), keys[0]) {
			continue
		}
		if g := settingsGuard.FindStringSubmatch(text[:loc[0]]); g != nil && slices.Equal(settingsKey.FindAllString(g[1], -1), keys) {
			continue
		}
		out = append(out, Violation{Rule: "R-ARCH-008", From: from, To: strings.Join(strings.Fields(text[loc[0]:loc[1]]), " "), Detail: settingsCastWhy})
	}
	return out
}

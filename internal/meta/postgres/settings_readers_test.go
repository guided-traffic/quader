package postgres_test

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// How a statement that reads a repository's settings is ordered with a save of them
// (docs/developer/database.md, "Reading a setting in a write").
const (
	save      = "save"       // the read or write of a save, a delete or a replay, under the lock it takes to write the row
	afterLock = "after-lock" // a writer's read in the statement after cluster.LockSettings, shared; by: the function that takes it
	rowShare  = "row-share"  // a read under the row FOR SHARE or stronger, taken in the statement or before it; by: the function
	namedRow  = "named-row"  // the delete of a thing a setting names, under that thing's row, which a save that names it shares; by: the function
	serving   = "serving"    // a read for an answer, which a later request reads again; by: who answers
	job       = "job"        // a read in a job, which its next run reads again; by: the job's kind
	gap       = "gap"        // a road that is not ordered; by: the heading of docs/security that states it
)

// reading is one way a statement is used: its kind and what the kind asks to be named.
type reading struct{ kind, by string }

// settingsReaders is every statement that reads the settings of a repository (repositories.config, or the whole row) with how each of
// its uses is ordered with a save: the named queries of queries/*.sql, the hand-written ones of q/, and the functions and views of the
// migrations, written name().
var settingsReaders = map[string][]reading{
	// The repository's own row.
	"InsertRepository":               {{save, "Service.createTx"}},
	"UpdateRepositoryConfig":         {{save, "Service.updateTx"}},
	"MarkRepositoryDeleting":         {{save, "Service.deleteLocked, Service.deleteNow"}},
	"LockRepositoryForSave":          {{save, "lockRow"}},
	"LockRepositoryByName":           {{save, "lockRow"}},
	"GetRepositoryByID":              {{save, "detachReferences (referencing), finishDelete, the write of a well-known repository's address"}},
	"GetRepositoryByName":            {{serving, "the reads of the management API; a write takes the row's id, format and class from it"}, {save, "a batch's lock pass learns the members an update adds from it, under the lock of virtual membership; updateTx reads the row again under its lock"}, {save, "the single operations on a well-known repository read it under inUpstreamRow"}},
	"ListRepositories":               {{serving, "the replicas' snapshot"}, {save, "checkShadowing"}},
	"ListProjectRepositories":        {{serving, "the lists of the well-known repositories"}, {save, "the writes of the project upstream choose their repositories by it; the reconcile and ApplyUpstreamAccounts read it again under lockUpstreamRows, updateTx reads each row again under its lock"}},
	"LockRepositoriesByKeys":         {{rowShare, "lockMembers"}},
	"LockRepositoryForClaims":        {{rowShare, "Service.putClaimsTx"}},
	"JournalRepositoryLock":          {{save, "the replays of a repository's entries"}},
	"JournalRepositoryLockForClaims": {{rowShare, "replayer.openForClaims"}},
	"JournalRepositorySetConfig":     {{save, "the replays of a repository's entries"}},

	// What a setting names.
	"ClientCertificateReferences": {{namedRow, "clientcerts.Store.Delete"}},
	"OutboundProxyReferences":     {{namedRow, "outboundproxies.Store.Delete"}},
	"ListClientCertificates":      {{serving, "the list and the replicas' snapshot"}},
	"ListOutboundProxies":         {{serving, "the list and the replicas' snapshot"}},

	// Access and distribution.
	"AuthzBuildRepositories":       {{serving, "the replicas' grant index"}},
	"EndpointsRepositoryByName":    {{serving, "ExposureService.Check; the replacement of a rule takes the id, format and class from it"}},
	"BastionGatedRepositories":     {{serving, "the content feed of a Bastion"}},
	"MalwareScanListenerBlob":      {{serving, "the scan listener"}},
	"MalwareSweepBatch":            {{job, "malware-scan"}},
	"MalwareSweepStale":            {{job, "malware-scan"}},
	"BastionCataloguePackageFacts": {{job, "bastion-catalogue"}},
	"GetLiveItem":                  {{serving, "the item of a download"}},
	"GetLiveItems":                 {{serving, "the files a copy asks the source's gates about"}},
	"live_item()":                  {{serving, "GetLiveItem, GetLiveItems"}},

	// The remote's cache, delivery and downloads.
	"ProxyRepositoryKeyShare":         {{afterLock, "fetcher.holdRepository, Store.PutRemoteRoot"}},
	"ProxyUrlMapAdd":                  {{afterLock, "fetcher.addMappings"}},
	"ProxyRepositoryAddress":          {{serving, "fetcher.standing and fetcher.markGone: which of two addresses' answers a fill and a mark keep; every later request judges the kept one by the address of its own settings"}},
	"ProxyEntryState":                 {{serving, "what is stored at a path and whether the upstream deleted it"}},
	"RemoteCacheRetention":            {{afterLock, "Cleaner.batch"}, {job, "remote-cache-cleanup"}},
	"RemoteExaminationHold":           {{afterLock, "Service.stillDue"}},
	"DeliveryRulesRaiseRevisionMode":  {{rowShare, "SwitchTx, AllowStoredTx"}},
	"RemoteCacheDeletable":            {{rowShare, "remotecache.Deleter.Delete"}},
	"UpstreamDownloadRepositoryNames": {{serving, "the list of downloads"}},
	"UpstreamDownloadLimited":         {{serving, "the list of downloads"}},

	// Formats.
	"DebConfiguredArchitectures": {{serving, "IndexTakes, a refusal ahead of the commit; applySums decides again after the lock"}, {save, "IndexSettingsChanged"}},
	"DebAddIndexSums":            {{afterLock, "Raiser.GoesBy, for applySums"}},
	"DebRepositoryOf":            {{job, "deb-index"}},
	"DebVirtualsDue":             {{job, "deb-index-refresh"}},
	"DebRemoteDatesUnjudged":     {{job, "deb-index-refresh"}},
	"DebRemoteUpstreamShared":    {{rowShare, "RecordVerified, Unverify, UpstreamNow"}},
	"DebRemoteRepoMeta":          {{job, "deb-index, deb-remote-parse"}, {serving, "ServesName, a mirror's pass and a read of an index"}},
	"RpmDepth":                   {{afterLock, "Store.moveRows; Raiser.GoesBy, for settleDepth, which reads again what heldDepth read in the body"}},
	"RpmIndexRepository":         {{job, "rpm-index"}},
	"RpmRemoteAbsent":            {{afterLock, "Store.MarkRemoteRootAbsent"}},
	"HexRemoteSettings":          {{afterLock, "fetcher.holdRepository"}},
	"GomodSumServed":             {{serving, "ServeCheck and the check before a fetch"}},
	"NPMRemoteTarballFacts":      {{serving, "the serving of a tarball"}},
	"NPMSearchRemote":            {{serving, "the search of a remote's stored packages"}},
	"HuggingFaceRefDocuments":    {{job, "cleanup"}, {serving, "the names of a model's commits on the screens"}},
	"AnsibleRoleNames":           {{serving, "the lookup of a role by its owner and name"}},
	"PyPIRemotePageState":        {{serving, "a copy from a remote, which renews the project page by it before its transaction"}},
	"VsxMapped":                  {{serving, "the listing of an extension's versions"}},
	"NPMViewStoredRemote":        {{serving, "the package page"}},
	"OCIEarlierImages":           {{serving, "the package page"}},
	"OCIUntaggedRepositories":    {{job, "oci-sweep"}},
	"OCIUntaggedSetting":         {{afterLock, "untaggedRepo.unchanged"}},
	"MavenSweepRepositories":     {{job, "maven-sweep"}},
	"MavenSweepSetting":          {{afterLock, "sweptRepo.unchanged"}},

	// Jobs of the core.
	"QuotaWatchRepositories": {{job, "quota-watch"}},
	"SignatureFetchRemote":   {{job, "signature-fetch"}},
	"SignatureUpstreamKeys":  {{job, "signature-verify"}, {afterLock, "Store.KeysInForce"}},
	"VulnImageDiscover":      {{job, "vuln-image-scan"}},
	"VulnImageDue":           {{job, "vuln-image-scan"}},
	"VulnImageDueCount":      {{job, "vuln-image-scan"}},
	"VulnImageNextNew":       {{job, "vuln-image-scan"}},
	"VulnImageUnanalysed":    {{job, "vuln-image-scan"}},

	// The evaluation of a version, in the transaction that stores it and in the rescan; the reports and the gate of a remote miss.
	"VulnRepositoryInputs":      {{gap, "H-5213"}, {job, "vuln-rescan"}},
	"VulnClaimHolders":          {{gap, "H-5213"}, {job, "vuln-rescan"}},
	"VulnClaimHoldersForItem":   {{gap, "H-5213"}},
	"VulnClaimedMatchesForItem": {{gap, "H-5213"}},
	"VulnApkVersionFacts":       {{gap, "H-5213"}, {job, "vuln-rescan"}},
	"VulnRPMVersionFacts":       {{gap, "H-5213"}, {job, "vuln-rescan"}},
	"VulnApkMissFacts":          {{serving, "EvaluateMiss"}},
	"VulnRPMMissAt":             {{serving, "EvaluateMiss"}},
	"VulnRPMMissVersions":       {{serving, "EvaluateMiss"}},
	"VulnApkHolderFacts":        {{serving, "the vulnerability report"}},
	"VulnApkRepositoryDirs":     {{serving, "the vulnerability report"}},
	"VulnRPMHolderFacts":        {{serving, "the vulnerability report"}},
	"VulnRPMRepositoryFacts":    {{serving, "the vulnerability report"}},
}

// TestR_REPO_011_EveryReaderOfTheSettingsSaysHowItIsOrderedWithASave holds settingsReaders to the SQL: a statement that starts to read
// a repository's settings fails until its uses are in the list. It holds the statements, not their callers: one listed as serving that a
// write's transaction decides by passes. Unit, over the SQL files and the headings of docs/security.
func TestR_REPO_011_EveryReaderOfTheSettingsSaysHowItIsOrderedWithASave(t *testing.T) {
	var queries, objects []string
	for _, f := range sqlFiles(t, "queries/*.sql") {
		queries = append(queries, readSQL(t, f))
	}
	for _, f := range sqlFiles(t, "q/*.go") {
		if !strings.HasSuffix(f, ".sql.go") { // sqlc's output repeats queries/*.sql
			queries = append(queries, readSQL(t, f))
		}
	}
	for _, f := range sqlFiles(t, "migrations/*.sql") {
		objects = append(objects, readSQL(t, f))
	}
	var headings strings.Builder
	for _, f := range sqlFiles(t, "../../../docs/security/*.md") {
		headings.WriteString(readSQL(t, f))
	}
	open := func(id string) bool { return strings.Contains(headings.String(), "\n### "+id+" ·") }

	found := settingsStatements(queries, objects)
	if len(found) == 0 {
		t.Fatal("no statement reads a repository's settings: the test reads nothing")
	}
	for _, p := range readerProblems(found, settingsReaders, open) {
		t.Error(p)
	}
}

// TestR_REPO_011_AReaderThatIsNotListedAsItIsFails: each way the list and the statements can differ is reported.
func TestR_REPO_011_AReaderThatIsNotListedAsItIsFails(t *testing.T) {
	const read = "-- name: Read :one\nSELECT r.config FROM repositories r;\n"
	open := func(id string) bool { return id == "H-1" }
	for name, c := range map[string]struct {
		sql, object string
		list        map[string][]reading
		want        string // part of the one problem; empty for none
	}{
		"listed":                           {sql: read, list: map[string][]reading{"Read": {{serving, "a page"}}}},
		"a new reader":                     {sql: read, want: "Read reads"},
		"a reader without a use":           {sql: read, list: map[string][]reading{"Read": {}}, want: "Read reads"},
		"an entry whose statement is gone": {sql: "-- name: Other :one\nSELECT 1;", list: map[string][]reading{"Read": {{serving, "a page"}}}, want: "Read is listed"},
		"a writing statement as serving":   {sql: "-- name: Read :exec\nINSERT INTO t SELECT r.config FROM repositories r;", list: map[string][]reading{"Read": {{serving, "a page"}}}, want: "writes"},
		"a lock is no write":               {sql: "-- name: Read :one\nSELECT r.config FROM repositories r FOR NO KEY UPDATE;", list: map[string][]reading{"Read": {{serving, "a page"}}}},
		"a gap with its heading":           {sql: read, list: map[string][]reading{"Read": {{gap, "H-1"}}}},
		"a gap without a heading":          {sql: read, list: map[string][]reading{"Read": {{gap, "H-2"}}}, want: "H-2"},
		"an unknown kind":                  {sql: read, list: map[string][]reading{"Read": {{"other", "x"}}}, want: "no kind"},
		"a use that names nothing":         {sql: read, list: map[string][]reading{"Read": {{job, ""}}}, want: "names nothing"},
		"the whole row":                    {sql: "-- name: Read :one\nSELECT x.* FROM project p JOIN repositories AS x ON true;", want: "Read reads"},
		"every column":                     {sql: "-- name: Read :one\nUPDATE repositories SET key = 'a' RETURNING *;", want: "Read reads"},
		"the row as a value":               {sql: "-- name: Read :one\nSELECT to_jsonb(r) FROM repositories r;", want: "Read reads"},
		"the column alone":                 {sql: "-- name: Read :one\nSELECT config -> 'hex' FROM repositories;", want: "Read reads"},
		"the version of the settings":      {sql: "-- name: Read :one\nSELECT r.config_version, count(*) FROM repositories r;"},
		"a parameter and a comment":        {sql: "-- name: Read :one\n-- r.config\nSELECT id FROM repositories WHERE key = sqlc.arg(config);"},
		"another table's settings":         {sql: "-- name: Read :one\nSELECT b.config FROM rubygems_builds b JOIN repositories r ON true;"},
		"a function, and who calls it":     {sql: "-- name: Read :one\nSELECT * FROM f(1);", object: "CREATE FUNCTION f(a int) RETURNS text AS $x$ SELECT r.config FROM repositories r $x$;", list: map[string][]reading{"f()": {{serving, "Read"}}}, want: "Read reads"},
		"a function that was replaced":     {sql: "-- name: Read :one\nSELECT f(1);", object: "CREATE FUNCTION f(a int) RETURNS text AS $x$ SELECT config FROM repositories $x$;\nCREATE OR REPLACE FUNCTION f(a int) RETURNS text AS $x$ SELECT 1 $x$;"},
		"a view, and who selects from it":  {sql: "-- name: Read :one\nSELECT v.a FROM v;", object: "CREATE VIEW v AS SELECT r.config AS a FROM repositories r;", list: map[string][]reading{"v()": {{serving, "Read"}}}, want: "Read reads"},
	} {
		t.Run(name, func(t *testing.T) {
			got := readerProblems(settingsStatements([]string{c.sql}, []string{c.object}), c.list, open)
			if c.want == "" && len(got) != 0 || c.want != "" && (len(got) != 1 || !strings.Contains(got[0], c.want)) {
				t.Errorf("problems %q, want one with %q", got, c.want)
			}
		})
	}
}

// readerProblems says where list differs from the statements found, by name. open says whether a page of docs/security has the heading of
// a gap.
func readerProblems(found map[string]string, list map[string][]reading, open func(string) bool) []string {
	const how = `list it in settingsReaders with how each use is ordered with a save of the settings: save, after-lock, ` +
		`row-share, named-row, serving, job or gap (docs/developer/database.md, "Reading a setting in a write")`
	var out []string
	for _, name := range slices.Sorted(maps.Keys(found)) {
		if len(list[name]) == 0 {
			out = append(out, fmt.Sprintf("%s reads a repository's settings: %s", name, how))
		}
	}
	for _, name := range slices.Sorted(maps.Keys(list)) {
		sql, ok := found[name]
		if !ok {
			out = append(out, name+" is listed in settingsReaders and reads no settings: take the entry out")
			continue
		}
		for _, r := range list[name] {
			if p := readingProblem(r, sql, open); p != "" {
				out = append(out, name+": "+p)
			}
		}
	}
	return out
}

var (
	rowLock = regexp.MustCompile(`(?i)\bfor\s+(no\s+key\s+)?update\b`)
	writes  = regexp.MustCompile(`(?i)\b(insert|update|delete|merge)\b`)
)

// readingProblem is what is wrong with one listed use of the statement sql, "" for nothing.
func readingProblem(r reading, sql string, open func(string) bool) string {
	switch {
	case !slices.Contains([]string{save, afterLock, rowShare, namedRow, serving, job, gap}, r.kind):
		return fmt.Sprintf("%q is no kind", r.kind)
	case r.by == "":
		return "the kind " + r.kind + " names nothing"
	case r.kind == serving && writes.MatchString(rowLock.ReplaceAllString(sql, "")):
		return "a statement that writes is no read for an answer"
	case r.kind == gap && !open(r.by):
		return "no page of docs/security has the heading " + r.by
	}
	return ""
}

var (
	literals  = regexp.MustCompile(`'[^']*'`)
	params    = regexp.MustCompile(`\bsqlc\.n?arg\(\w+\)`)
	dbObjects = regexp.MustCompile(`(?m)^\s*(?:CREATE|create)\s+(?:(?:OR|or)\s+(?:REPLACE|replace)\s+)?(FUNCTION|function|VIEW|view)\s+(\w+)`)
	bodyQuote = regexp.MustCompile(`\$\w*\$`)
	// tableRef is a reference to the table with its alias, if it has one.
	tableRef = regexp.MustCompile(`(?i)(\bas\s+)?\brepositories\b(?:\s+(?:as\s+)?(\w+))?`)
	bareRead = regexp.MustCompile(`(?i)(^|[^.\w])config\b|\b(select|distinct|all|returning)\s+\*|,\s*\*`)
	outputAs = regexp.MustCompile(`(?i)\bas\s+config\b`)
)

// settingsStatements returns the statements that read a repository's settings, by name, with their text: of the named queries in
// queries, and, as name(), of the functions and views the migrations in objects leave. What calls such a function or selects from such a
// view reads them too. It asks for an entry rather than miss a reader: an unqualified config or * counts wherever the statement names the table.
func settingsStatements(queries, objects []string) map[string]string {
	defined := map[string]string{}
	for _, text := range objects {
		text = withoutComments(text)
		for _, m := range dbObjects.FindAllStringSubmatchIndex(text, -1) {
			defined[text[m[4]:m[5]]] = objectBody(strings.EqualFold(text[m[2]:m[3]], "function"), text[m[5]:])
		}
	}
	found := map[string]string{}
	var through []string
	for more := true; more; {
		more = false
		for name, body := range defined {
			if _, have := found[name+"()"]; !have && readsSettings(body, through) {
				found[name+"()"], through, more = body, append(through, name), true
			}
		}
	}
	for _, text := range queries {
		for _, block := range strings.Split(text, "-- name: ")[1:] {
			name, body, _ := strings.Cut(block, " ")
			body, _, _ = strings.Cut(body, "`") // the end of a hand-written statement
			if body = withoutComments(body); readsSettings(body, through) {
				found[name] = body
			}
		}
	}
	return found
}

// withoutComments drops the line comments of sql.
func withoutComments(sql string) string {
	var b strings.Builder
	b.Grow(len(sql))
	for line := range strings.Lines(sql) {
		if code, _, cut := strings.Cut(line, "--"); cut {
			line = code + "\n"
		}
		b.WriteString(line)
	}
	return b.String()
}

// objectBody is the body of a function, between its dollar quotes, or the statement of a view.
func objectBody(function bool, text string) string {
	if !function {
		body, _, _ := strings.Cut(text, ";")
		return body
	}
	at := bodyQuote.FindStringIndex(text)
	if at == nil {
		return text
	}
	body, _, _ := strings.Cut(text[at[1]:], text[at[0]:at[1]])
	return body
}

// readsSettings reports whether a statement reads the settings from the table, or through one of the functions and views named in through.
func readsSettings(sql string, through []string) bool {
	if !strings.Contains(strings.ToLower(sql), "repositories") && !slices.ContainsFunc(through, func(name string) bool { return strings.Contains(sql, name) }) {
		return false // most statements: the expressions below are the slow part
	}
	sql = params.ReplaceAllString(literals.ReplaceAllString(sql, "''"), "''")
	for _, name := range through {
		if regexp.MustCompile(`\b` + name + `\b`).MatchString(sql) {
			return true
		}
	}
	names := []string{}
	for _, m := range tableRef.FindAllStringSubmatch(sql, -1) {
		if m[1] == "" { // "AS repositories" names a column
			names = append(names, "repositories")
			if m[2] != "" {
				names = append(names, m[2])
			}
		}
	}
	if len(names) == 0 {
		return false
	}
	// The row's column, all its columns, or the row as a value.
	row := regexp.MustCompile(`(?i)\b(` + strings.Join(names, "|") + `)\s*\.\s*(config\b|\*)|\(\s*(` + strings.Join(names, "|") + `)\s*\)`)
	return row.MatchString(sql) || bareRead.MatchString(outputAs.ReplaceAllString(sql, ""))
}

func sqlFiles(t *testing.T, pattern string) []string {
	t.Helper()
	files, err := filepath.Glob(pattern)
	if err != nil || len(files) == 0 {
		t.Fatalf("%s: %v, %v", pattern, files, err)
	}
	return files
}

func readSQL(t *testing.T, file string) string {
	t.Helper()
	b, err := os.ReadFile(file) //nolint:gosec // G304: the files of this repository
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

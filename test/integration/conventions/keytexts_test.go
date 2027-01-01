//go:build integration

package conventions

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/guided-traffic/quader/internal/auth/oidc"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/ci"
	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/config"
	ansible "github.com/guided-traffic/quader/internal/formats/ansible/rows"
	"github.com/guided-traffic/quader/internal/formats/apk/apkfile"
	"github.com/guided-traffic/quader/internal/formats/composer/names"
	"github.com/guided-traffic/quader/internal/formats/deb"
	"github.com/guided-traffic/quader/internal/formats/maven2/layout"
	mavenversion "github.com/guided-traffic/quader/internal/formats/maven2/version"
	"github.com/guided-traffic/quader/internal/formats/npm/name"
	"github.com/guided-traffic/quader/internal/formats/nuget/id"
	nugetversion "github.com/guided-traffic/quader/internal/formats/nuget/version"
	"github.com/guided-traffic/quader/internal/formats/oci"
	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
	rpm "github.com/guided-traffic/quader/internal/formats/rpm/rows"
	gems "github.com/guided-traffic/quader/internal/formats/rubygems/names"
	"github.com/guided-traffic/quader/internal/formats/versionkey"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/signatures"
)

// keyText is the longest value in bytes of a text, jsonb or bytea column of an index, or of one element of an array, and what bounds it: the
// code that writes it, or a check the schema cannot be read for.
type keyText struct {
	bytes int
	why   string
}

// A directory of an upstream and a file's path below it are the two parts of one path of the repository.
const (
	listedFile = 1024 // release.validPath (deb), repodata.MaxLocationBytes (rpm)
	listedDir  = repository.MaxPathBytes - listedFile - 1
)

const (
	uuidText = 36
	idText   = 19 // a bigint's digits
	// storedName and storedVersion are the longest name and version a format stores: an artifact's groupId:artifactId, and an RPM
	// package's <epoch>:<version>-<release>.
	storedName    = repository.MaxClaimPatternLength
	storedVersion = 10 + len(":") + repodata.MaxVersionBytes + len("-") + repodata.MaxVersionBytes
	// A folded character has at most three times the bytes it had (textfold.Fold, NFC).
	foldedName = 3 * name.MaxLookupLength // the longest name beyond ASCII; an ASCII name folds to its own length
	// A sort key has at most four bytes for each byte of the version, three marks, and the version again (versionkey.Of).
	sortKeyOf128 = 5*128 + 3
	ciSubject    = uuidText + len(":") + claims.MaxIDBytes
	ecosystem    = 64  // the formats' ecosystems with a release, as "Rocky Linux:9"
	advisoryID   = 128 // osv.ValidID
	identifier   = 64  // a name the code holds as a constant
)

// keyTexts are the columns whose bound the schema does not state, or states wider than the code that writes them.
var keyTexts = map[string]keyText{
	"ansible_collection_versions.sort_key": {sortKeyOf128, "version.SortKey of version.MaxLength"},
	"ansible_doc_fragments.fragment":       {ansible.MaxDocNameLength, "docgen: a longer name is no item"},
	"ansible_tombstones.name":              {129, "the check of ansible_collection_versions"},
	"ansible_tombstones.version":           {128, "the check of ansible_collection_versions"},

	"apk_packages.origin":        {apkfile.MaxNameBytes, "apkfile.ValidName"},
	"apk_packages.path":          {repository.MaxPathBytes, "the path of an item"},
	"apk_remote_entries.dir":     {repository.MaxPathBytes, "the directory of an item"},
	"apk_remote_entries.name":    {apkfile.MaxNameBytes, "apkfile.ValidName"},
	"apk_remote_entries.version": {128, "the version's grammar, in ASCII"},
	"apk_remote_indexes.path":    {repository.MaxPathBytes, "the path of an item"},

	"app_user.list_key":           {4*256 + 1 + 128, "user_list_key: 256 characters of the display name, the user name"},
	"app_user.scim_external_id":   {principal.MaxExternalIDBytes, "principal.checkExternalID"},
	"auth_lockout.account_key":    {len(oidc.LockoutKey), "oidc.LockoutKey"},
	"authz_policy.name":           {32 + 1 + 128, "the column's check"},
	"cli_login.user_code":         {8, "clilogin.newUserCode"},
	"principal.name":              {64 + 1 + 47 + 1 + 64, "the column's check, a CI mapping's"},
	"user_group.scim_external_id": {principal.MaxExternalIDBytes, "principal.checkExternalID"},
	"user_identity.issuer":        {config.MaxLoginIssuerBytes, "config.checkIssuer"},
	"user_identity.provider_id":   {32, "config.ValidProviderID"},
	"user_identity.subject":       {255, "the sub claim (oidc/idtoken.go)"},

	"audit_event.action":     {1024, "audit.maxText"},
	"audit_event.actor_name": {1024, "audit.maxText"},
	"audit_event.actor_type": {identifier, "the actor's kind"},
	"audit_event.details":    {1024, "the key holds a digest (audit_row_key)"},
	"audit_event.project":    {1024, "audit.projectKey"},
	"audit_event.repository": {1024, "audit.repositoryName"},
	"audit_event.trace_id":   {1024, "audit.maxText"},

	"backup_pool_damage.location":     {1024, "the column's check; an endpoint, a bucket and a prefix are ASCII (config.BackupTarget.Location)"},
	"bastion_catalogue.unit":          {len("tfdocs/") + uuidText + 1 + 128, "the Bastion's catalogue/builder.go"},
	"bastion_catalogue_unit.unit":     {len("tfdocs/") + uuidText + 1 + 128, "the Bastion's catalogue/builder.go"},
	"blob_copies.object_key":          {256 + 96, "config.checkKeyPrefix and the name of a blob"},
	"blob_released_copies.object_key": {256 + 96, "config.checkKeyPrefix and the name of a blob"},
	"blob_gc_queue.sha256":            {sha256.Size, "the key of a blob"},

	"break_glass_key_counter.credential_id": {1023, "config.maxSecurityCredentialID"},

	"ci_issuers.issuer":                {ci.MaxIssuerBytes, "the issuer's check"},
	"ci_token_issuances.job_id":        {claims.MaxIDBytes, "ci.checkRecorded"},
	"ci_token_issuances.repository_id": {claims.MaxIDBytes, "ci.checkRecorded"},

	"cluster_epoch.area":     {identifier, "the migrations name the areas"},
	"composer_versions.name": {names.MaxBytes, "names.Valid"},

	"deb_binaries.architecture":        {32, "deb.ValidArchitecture"},
	"deb_binaries.package":             {128, "deb.ValidPackage"},
	"deb_binaries.source":              {128, "deb.ValidPackage"},
	"deb_binaries.version":             {deb.MaxVersionLength, "deb.ValidVersion"},
	"deb_index_sums.architecture":      {32, "deb.ValidArchitecture"},
	"deb_index_sums.component":         {64, "deb.ValidComponent"},
	"deb_remote_coordinates.component": {listedFile, "a part of a file a Release lists"},
	"deb_remote_coordinates.suite":     {listedDir, "a part of the directory above it"},
	"deb_remote_entries.package":       {128, "rows.ValidEntry"},
	"deb_remote_entries.path":          {repository.MaxPathBytes, "the path of an item"},
	"deb_remote_files.dir":             {listedDir, "the directory above the listed file"},
	"deb_remote_files.path":            {listedFile, "a file a Release lists"},
	"deb_remote_floors.dir":            {repository.MaxPathBytes, "the directory of an item"},
	"deb_remote_indexes.dir":           {listedDir, "the directory above the listed file"},
	"deb_remote_indexes.path":          {listedFile, "a file a Release lists"},
	"deb_remote_releases.dir":          {repository.MaxPathBytes, "the directory of an item"},

	"items.name_fold":   {3 * repository.MaxSegmentBytes, "textfold.Fold of a segment"},
	"items.parent_path": {repository.MaxPathBytes, "the folder above a path"},

	"job.dedup_key": {len("deb-remote-parse:") + idText + 1 + listedDir + 1 + listedFile, "the longest key; one of a request is a digest (jobs.RequestKey)"},
	"job.kind":      {identifier, "a constant of the kind"},
	"job.queue":     {identifier, "a constant of the kind"},
	"job.task":      {identifier, "a constant of the task"},

	"limit_assignment.who_ref": {ciSubject, "a CI rule's issuer and project (claims.NameableID)"},
	"limit_block.subject_kind": {identifier, "limits.SubjectKind"},
	"limit_block.subject_ref":  {ciSubject, "a CI job's issuer and repository"},

	"maven_builds.artifact_id": {layout.MaxSegmentBytes, "a segment of the layout"},
	"maven_builds.group_id":    {layout.MaxPackageBytes, "layout.packageTooLong"},
	"maven_builds.version":     {mavenversion.MaxBytes, "the version's check"},
	"maven_files.artifact_id":  {layout.MaxSegmentBytes, "a segment of the layout"},
	"maven_files.group_id":     {layout.MaxPackageBytes, "layout.packageTooLong"},
	"maven_files.path":         {repository.MaxPathBytes, "the path of an item"},
	"maven_files.version":      {mavenversion.MaxBytes, "the version's check"},

	"mirror_pending.name":    {1024, "mirror.fitNames"},
	"mirror_skipped.name":    {1024, "mirror.fitNames"},
	"mirror_skipped.version": {512, "mirror.maxSkipVersion"},

	"npm_packages.name_fold":      {name.MaxNewLength, "a stored name is a new one"},
	"npm_remote_packages.name":    {name.MaxLookupLength, "name.MaxLookupLength"},
	"npm_remote_versions.version": {256, "manifest.maxVersionLength"},
	"npm_tombstones.name":         {name.MaxNewLength, "a stored version's name"},
	"npm_tombstones.version":      {256, "manifest.maxVersionLength"},

	"nuget_symbol_file.symbol_key":  {2*repository.MaxSegmentBytes + 42, "symbols.Identity.Key"},
	"nuget_tombstone.lower_id":      {id.MaxLength, "id.MaxLength"},
	"nuget_tombstone.lower_version": {nugetversion.MaxLength, "version.MaxLength"},
	"nuget_version.lower_id":        {id.MaxLength, "id.MaxLength"},
	"nuget_version.sort_key":        {16 + 3*nugetversion.MaxLength + 1, "version.SortKey"},

	"package_ownership.domain":       {len("repo:") + idText, "authz.domainOf"},
	"package_ownership.format":       {identifier, "a format's ID"},
	"package_ownership.name_fold":    {storedName, "catalog.NameFold of a stored name, no longer than it"},
	"package_ownership.package_name": {storedName, "a stored name"},
	"package_versions.version":       {storedVersion, "a stored version"},
	"packages.name":                  {storedName, "a stored name"},
	"packages.name_fold":             {foldedName, "textfold.Fold of a name"},
	"version_upstream_gone.version":  {storedVersion, "a stored version"},

	"pending_sidecars.path":             {repository.MaxPathBytes, "the path of an item"},
	"pending_sidecars.uploader":         {uuidText, "a principal's or a token's UUID"},
	"remote_cache_entries.path":         {repository.MaxPathBytes, "the path of an item"},
	"remote_cache_entries.tag":          {128, "a tag's grammar"},
	"remote_cache_entries.tag_name":     {oci.MaxFullNameBytes, "oci.MaxFullNameBytes"},
	"remote_cache_entries.tag_sort_key": {sortKeyOf128, "oci_tag_sort_key of a tag"},
	"remote_cache_entries.variant":      {4, "the generic format's name; a longer variant stands beside a path of its format's own, shorter grammar"},
	"remote_url_map.path":               {repository.MaxPathBytes, "the path of an item"},
	"upload_sessions.fill_path":         {repository.MaxPathBytes, "the path of an item"},

	"remote_delivery_requests.name":    {rules.MaxNameLength, "rules.MaxNameLength"},
	"remote_delivery_requests.version": {rules.MaxVersionLength, "rules.MaxVersionLength"},
	"remote_delivery_rules.name":       {rules.MaxNameLength, "rules.MaxNameLength"},
	"remote_delivery_rules.pattern":    {rules.MaxPatternLength, "rules.MaxPatternLength; a rule with a pattern has no name"},
	"remote_delivery_rules.version":    {rules.MaxVersionLength, "rules.MaxVersionLength"},
	"remote_download.name":             {rules.MaxNameLength, "rules.MaxNameLength"},
	"remote_download.version":          {rules.MaxVersionLength, "rules.MaxVersionLength"},
	"remote_download_syncs.subject":    {rules.MaxPatternLength, "rules.MaxPatternLength, rules.MaxNameLength"},
	"remote_examinations.name":         {rules.MaxNameLength, "rules.MaxNameLength"},
	"remote_examinations.version":      {rules.MaxVersionLength, "rules.MaxVersionLength"},

	"rpm_packages.nevra":           {255 + 1 + storedVersion + 1 + repodata.MaxArchBytes, "rpmver.ValidName and repodata's bounds"},
	"rpm_packages.path":            {rpm.MaxPathBytes, "rows.PathFits"},
	"rpm_packages.root":            {rpm.MaxPathBytes, "a folder above the path"},
	"rpm_remote_absent_roots.root": {rpm.MaxPathBytes, "a folder above a path"},
	"rpm_remote_packages.path":     {listedFile, "a package's location in the metadata"},
	"rpm_remote_packages.root":     {listedDir, "the directory above the location"},
	"rpm_remote_roots.root":        {rpm.MaxPathBytes, "a folder above a path"},
	"rpm_root_files.root":          {rpm.MaxPathBytes, "a folder above a path"},
	"rpm_roots.root":               {rpm.MaxPathBytes, "a folder above a path"},
	"rubygems_build_names.name":    {gems.MaxLength, "names.MaxLength"},

	"search_words.word":               {4 * 40, "search_words_of: 40 characters"},
	"secret_key_canary.key_id":        {64, "secrets.keyIDPattern"},
	"signature_attachments.location":  {signatures.MaxLocation, "signatures.MaxLocation"},
	"signature_blocks.issuer":         {512, "store.maxIssuer, of an issuer in ASCII"},
	"signature_blocks.value":          {1024, "store.maxBlockValue, of a value in ASCII"},
	"signatures.key_ids":              {signatures.MaxKeyID, "signatures.MaxKeyID"},
	"signing_attestations.scanned":    {sha256.Size, "the digest of a scanned image"},
	"storage_counts.connection_id":    {32, "the check of storage_connections"},
	"storage_events.connection_id":    {32, "the check of storage_connections"},
	"storage_events.replica":          {264, "a pod's name, or a host's with a process ID"},
	"storage_findings.connection_id":  {32, "the check of storage_connections"},
	"storage_keys.connection_id":      {32, "the check of storage_connections"},
	"storage_limit_state.scope_id":    {uuidText, "a project's or a repository's ID"},
	"system_state.key":                {identifier, "a constant of the code"},
	"tf_module_views.name":            {194, "the check of tf_versions"},
	"tf_module_views.version":         {128, "the check of tf_versions"},
	"tf_tombstones.name":              {194, "the check of tf_versions"},
	"tf_tombstones.version":           {128, "the check of tf_versions"},
	"tf_versions.sort_key":            {sortKeyOf128, "version.Key of version.MaxLength"},
	"ui_assets.locale":                {16, "a locale's tag"},
	"upstream_download_finished.unit": {len("m|") + uuidText + 1 + idText + 1 + storedName + 1 + storedVersion, "proxy.unitOf"},

	"usage_bucket.credential_ref":      {64, "a token's ID, a certificate's serial"},
	"usage_bucket.place":               {len("repository:") + uuidText, "limits.Place.Key"},
	"usage_bucket.subject_ref":         {ciSubject, "a CI job's issuer and repository"},
	"usage_daily_summary.subject_kind": {identifier, "limits.SubjectKind"},
	"usage_limit_event.figure":         {identifier, "limits.Figure"},
	"usage_limit_event.place":          {len("repository:") + uuidText, "limits.Place.Key"},
	"usage_limit_event.subject_kind":   {identifier, "limits.SubjectKind"},
	"usage_limit_event.subject_ref":    {ciSubject, "a CI job's issuer and repository"},

	"vuln_advisory.canonical_id":          {advisoryID, "osv.ValidID"},
	"vuln_advisory.ecosystem":             {ecosystem, "the formats' ecosystems"},
	"vuln_advisory.id":                    {advisoryID, "osv.ValidID"},
	"vuln_advisory.aliases":               {advisoryID, "osv.ValidID"},
	"vuln_advisory.upstream":              {len("CVE-2026-") + 19, "osv's pattern of a CVE ID"},
	"vuln_affected.name":                  {storedName, "the formats' AdvisoryName"},
	"vuln_claimed_match.advisory_id":      {advisoryID, "osv.ValidID"},
	"vuln_claimed_match.ecosystem":        {ecosystem, "the formats' ecosystems"},
	"vuln_claimed_match.name":             {storedName, "the formats' AdvisoryName"},
	"vuln_epss.cve_id":                    {len("CVE-2026-") + 19, "osv's pattern of a CVE ID"},
	"vuln_finding.advisory_id":            {advisoryID, "osv.ValidID"},
	"vuln_finding.ecosystem":              {ecosystem, "the formats' ecosystems"},
	"vuln_finding.package_fold":           {foldedName, "textfold.Fold of a name"},
	"vuln_finding.package_name":           {storedName, "a stored name"},
	"vuln_finding.version":                {storedVersion, "a stored version"},
	"vuln_image_scan.db_digest":           {len("sha256:") + 64, "imagescan.ValidDigest"},
	"vuln_kev.cve_id":                     {len("CVE-2026-") + 19, "osv's pattern of a CVE ID"},
	"vuln_pending_evaluation.advisory_id": {advisoryID, "osv.ValidID"},
	"vuln_pending_evaluation.ecosystem":   {ecosystem, "the formats' ecosystems"},
	"vuln_source_state.ecosystem":         {ecosystem, "the formats' ecosystems"},
	"vuln_source_state.source":            {identifier, "a source's name"},
	"vuln_sync_touched.ecosystem":         {ecosystem, "the formats' ecosystems"},
	"vuln_sync_touched.name":              {storedName, "the formats' AdvisoryName"},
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

// longestValue is a value of n bytes: a path where the column holds one, a folder above the path full beside it, an object for jsonb.
func longestValue(r *rand.Rand, c *keyColumn, n int, full string) string {
	switch {
	case c.Type == "jsonb":
		return `{"n": "` + randomText(r, n-len(`{"n": ""}`)) + `"}`
	case c.Type == "bytea":
		return `\x` + hex.EncodeToString([]byte(randomText(r, n)))
	case c.Name == "parent_path":
		return full[:strings.LastIndexByte(full, '/')]
	case c.Name == "path" && n == len(full):
		return full
	case strings.HasSuffix(c.Name, "path"):
		return randomPath(r, n)
	}
	return randomText(r, n)
}

// keyColumn is a column an index reads, with the checks and foreign keys of its table that name it.
type keyColumn struct {
	Table, Name, Type string
	Checks            []string
	Parents           [][2]string // the referenced table and column
}

// keyBounds answers the longest value of a column: the shortest bound of its checks, of the columns it references and of its line.
type keyBounds struct {
	columns map[string]*keyColumn
	used    map[string]bool
}

// stated is what the schema states for a column.
func (b *keyBounds) stated(at string, depth int) int {
	c := b.columns[at]
	if c == nil || depth > 6 {
		return unbounded
	}
	longest := unbounded
	take := func(n int) {
		if n != unbounded && (longest == unbounded || n < longest) {
			longest = n
		}
	}
	for _, expr := range c.Checks {
		take(checked(expr, c.Name))
	}
	for _, p := range c.Parents {
		parent := p[0] + "." + p[1]
		if line, ok := keyTexts[parent]; ok {
			take(line.bytes)
		}
		take(b.stated(parent, depth+1))
	}
	return longest
}

// of is the bound of a column, false for one without.
func (b *keyBounds) of(at string) (int, bool) {
	stated := b.stated(at, 0)
	line, ok := keyTexts[at]
	if !ok {
		return stated, stated != unbounded
	}
	b.used[at] = true
	return line.bytes, stated == unbounded || line.bytes < stated
}

// TestR_STOR_003_EveryKeyHoldsItsLongestTexts: a btree index row holds at most 2,704 bytes, and PostgreSQL refuses a longer one only when
// text that does not compress arrives, as an internal error. So every text, jsonb and bytea column a btree index of the schema reads has a
// longest value in bytes: the schema states it (a list of values, a length, a regular expression, a column it references), or keyTexts
// does, with what bounds it. An index whose longest values pass 2,000 bytes together, or that holds an expression, takes one row of them
// in a twin of its table without rows, checks and conditions; of the others the sum is enough. Partitions are their table's. A GIN index
// over an array holds each element as a key: keyTexts says the longest element, and a twin takes it. A column of another type without a fixed
// length, and an index of another kind or operator class, fail until the test knows them. About 75 inserts, 190 KB, half a second.
func TestR_STOR_003_EveryKeyHoldsItsLongestTexts(t *testing.T) {
	conn := schema(t)
	ctx := context.Background()
	type index struct {
		Table, Name   string
		Keys          []string
		Columns       []string
		HasExpression bool
	}
	columns := map[string]*keyColumn{}
	rows, err := conn.Query(ctx, `
SELECT c.relname::text, quote_ident(a.attname), format_type(a.atttypid, NULL),
       ARRAY(SELECT pg_get_expr(k.conbin, k.conrelid) FROM pg_constraint k WHERE k.conrelid = c.oid AND k.contype = 'c' AND a.attnum = ANY (k.conkey)),
       ARRAY(SELECT pc.relname::text FROM pg_constraint k JOIN pg_class pc ON pc.oid = k.confrelid
              WHERE k.conrelid = c.oid AND k.contype = 'f' AND a.attnum = ANY (k.conkey) ORDER BY k.oid),
       ARRAY(SELECT quote_ident(pa.attname) FROM pg_constraint k
               JOIN pg_attribute pa ON pa.attrelid = k.confrelid AND pa.attnum = k.confkey[array_position(k.conkey, a.attnum)]
              WHERE k.conrelid = c.oid AND k.contype = 'f' AND a.attnum = ANY (k.conkey) ORDER BY k.oid)
  FROM pg_class c
  JOIN pg_namespace n ON n.oid = c.relnamespace AND n.nspname = 'quader'
  JOIN pg_attribute a ON a.attrelid = c.oid AND a.attnum > 0 AND NOT a.attisdropped
 WHERE c.relkind IN ('r', 'p') AND NOT c.relispartition`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (struct{}, error) {
		var (
			c               keyColumn
			tables, parents []string
		)
		err := row.Scan(&c.Table, &c.Name, &c.Type, &c.Checks, &tables, &parents)
		for i := range tables {
			c.Parents = append(c.Parents, [2]string{tables[i], parents[i]})
		}
		columns[c.Table+"."+c.Name] = &c
		return struct{}{}, err
	}); err != nil {
		t.Fatal(err)
	}
	rows, err = conn.Query(ctx, `
WITH keys AS (
  SELECT i.indexrelid, i.indrelid, tc.relname::text AS table_name, ic.relname::text AS index_name, i.indexprs IS NOT NULL AS has_expression,
         ARRAY(SELECT pg_get_indexdef(i.indexrelid, k, true) FROM generate_series(1, i.indnatts) k ORDER BY k) AS keys
    FROM pg_index i
    JOIN pg_class ic ON ic.oid = i.indexrelid
    JOIN pg_class tc ON tc.oid = i.indrelid AND NOT tc.relispartition
    JOIN pg_am am ON am.oid = ic.relam AND am.amname = 'btree'
    JOIN pg_namespace n ON n.oid = ic.relnamespace AND n.nspname = 'quader'
), columns AS (
  SELECT k.indexrelid, a.attnum, quote_ident(a.attname) AS name, a.attlen
    FROM keys k JOIN pg_attribute a ON a.attrelid = k.indrelid AND a.attnum > 0 AND NOT a.attisdropped
   WHERE array_to_string(k.keys, ' ') ~ ('\m' || a.attname || '\M')
)
SELECT k.table_name, k.index_name, k.keys, ARRAY(SELECT c.name FROM columns c WHERE c.indexrelid = k.indexrelid ORDER BY c.attnum), k.has_expression
  FROM keys k
 WHERE EXISTS (SELECT 1 FROM columns c WHERE c.indexrelid = k.indexrelid AND c.attlen < 0)
 ORDER BY 1, 2`)
	if err != nil {
		t.Fatal(err)
	}
	indexes, err := pgx.CollectRows(rows, pgx.RowToStructByPos[index])
	if err != nil {
		t.Fatal(err)
	}
	found, missing := map[string]bool{}, map[string]bool{}
	bounds := &keyBounds{columns: columns, used: map[string]bool{}}
	inserted, data := 0, 0
	r := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // G404: a test's letters
	for _, x := range indexes {
		found[x.Name] = true
		full := randomPath(r, repository.MaxPathBytes)
		var into, values []string
		sum, whole := 8, true
		for _, name := range x.Columns {
			at := x.Table + "." + name
			c := columns[at]
			value := ""
			switch c.Type {
			case "text", "jsonb", "bytea":
				n, ok := bounds.of(at)
				switch {
				case !ok && keyTexts[at].bytes > 0:
					if !missing[at] {
						t.Errorf("the schema bounds %s at %d bytes, its line in keyTexts at %d: take the line out", at, bounds.stated(at, 0), n)
					}
					missing[at] = true
				case !ok:
					if !missing[at] {
						t.Errorf("%s holds %s: say in keyTexts what the longest value is the code writes, and what bounds it, or give the column a length. Its checks: %q", x.Name, at, c.Checks)
					}
					missing[at], whole = true, false
					continue
				}
				sum += n + 8 // the value's length and its alignment
				value = longestValue(r, c, n, full)
			case "uuid":
				value = "0193a7c4-5e21-7c3a-9b1e-2f4d6a8c0e12"
			case "timestamp with time zone":
				value = "2026-12-24T00:00:00.123456Z"
			case "date":
				value = "2026-12-24"
			case "bigint", "integer":
				value = "2147483647"
			case "smallint":
				value = "32767"
			case "boolean":
				value = "true"
			case "inet":
				value = "2001:db8:ffff:ffff:ffff:ffff:ffff:ffff"
			case "double precision", "numeric":
				value = "0.123456789"
			default:
				t.Errorf("%s reads %s of the type %s, whose longest value this test does not know: give the type a case here", x.Name, at, c.Type)
				continue
			}
			if c.Type != "text" && c.Type != "jsonb" && c.Type != "bytea" {
				sum += 24
			}
			into, values = append(into, name), append(values, "'"+value+"'")
		}
		if !whole || sum <= 2000 && !x.HasExpression {
			continue
		}
		inserted, data = inserted+1, data+sum
		// The names come from the catalogue and the values from this test; none holds a quote.
		_, err := conn.Exec(ctx, "CREATE TEMP TABLE twin AS SELECT * FROM quader."+x.Table+" WITH NO DATA;"+
			" CREATE INDEX ON twin ("+strings.Join(x.Keys, ", ")+");"+
			" INSERT INTO twin ("+strings.Join(into, ", ")+") VALUES ("+strings.Join(values, ", ")+");"+
			" DROP TABLE twin")
		if err != nil {
			t.Errorf("%s (%s) does not take its longest values, %d bytes: %v", x.Name, strings.Join(x.Keys, ", "), sum, err)
		}
	}
	rows, err = conn.Query(ctx, `
SELECT ic.relname::text, am.amname::text, oc.opcname::text, ka.attlen > 0, tc.relname::text, COALESCE(quote_ident(a.attname), ''), format_type(a.atttypid, NULL)
  FROM pg_index i
  JOIN pg_class ic ON ic.oid = i.indexrelid
  JOIN pg_class tc ON tc.oid = i.indrelid AND NOT tc.relispartition
  JOIN pg_am am ON am.oid = ic.relam AND am.amname <> 'btree'
  JOIN pg_namespace n ON n.oid = ic.relnamespace AND n.nspname = 'quader'
  CROSS JOIN LATERAL generate_series(1, i.indnkeyatts) k
  JOIN pg_attribute ka ON ka.attrelid = i.indexrelid AND ka.attnum = k
  JOIN pg_opclass oc ON oc.oid = i.indclass[k - 1]
  LEFT JOIN pg_attribute a ON a.attrelid = i.indrelid AND a.attnum = i.indkey[k - 1] AND a.attnum > 0
 ORDER BY 1, k`)
	if err != nil {
		t.Fatal(err)
	}
	others, err := pgx.CollectRows(rows, pgx.RowToStructByPos[struct {
		Index, Kind, Class string
		FixedKey           bool // the index holds numbers or UUIDs, as the one of trigrams and the one of the paths of a jsonb
		Table, Name        string
		Type               *string
	}])
	if err != nil || len(others) == 0 {
		t.Fatalf("the indexes that are no btree: %v, %v", others, err)
	}
	for _, c := range others {
		switch {
		case c.Kind == "gin" && (c.FixedKey || c.Class == "tsvector_ops"): // PostgreSQL bounds a lexeme at 2 KB
			continue
		case c.Kind != "gin" || c.Class != "array_ops" || c.Name == "" || *c.Type != "text[]" && *c.Type != "bytea[]":
			t.Errorf("%s (%s, %s) is an index whose keys this test does not know: say here how long one is", c.Index, c.Kind, c.Class)
			continue
		}
		at := c.Table + "." + c.Name
		line, ok := keyTexts[at]
		if !ok {
			t.Errorf("a GIN index holds the elements of %s: say in keyTexts what the longest one is the code writes, and what bounds it", at)
			continue
		}
		bounds.used[at] = true
		inserted, data = inserted+1, data+line.bytes
		if _, err := conn.Exec(ctx, "CREATE TEMP TABLE twin (v "+*c.Type+"); CREATE INDEX ON twin USING gin (v);"+
			" INSERT INTO twin VALUES (ARRAY['"+randomText(r, line.bytes)+"']::"+*c.Type+"); DROP TABLE twin"); err != nil {
			t.Errorf("a GIN index does not take the longest element of %s, %d bytes: %v", at, line.bytes, err)
		}
	}
	for _, name := range []string{
		"items_live_path", "items_trash", "items_children", "items_child_folders", "file_link_repository", "remote_cache_entries_pkey",
		"signatures_object_part_subject_publisher", "audit_event_row_idx",
	} {
		if !found[name] {
			t.Errorf("the query did not find %s among %d indexes", name, len(indexes))
		}
	}
	if n := bounds.stated("package_versions.sort_key", 0); n != versionkey.MaxBytes {
		t.Errorf("the schema bounds package_versions.sort_key at %d bytes, versionkey.MaxBytes is %d", n, versionkey.MaxBytes)
	}
	for at, v := range keyTexts {
		if !bounds.used[at] {
			t.Errorf("no key reads %s (%s) any more: take the line out", at, v.why)
		}
	}
	t.Logf("%d indexes, %d lines, %d rows of %d bytes together", len(indexes), len(keyTexts), inserted, data)
}

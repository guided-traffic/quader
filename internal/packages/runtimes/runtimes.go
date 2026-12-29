// Package runtimes keeps the runtimes package versions declare (vulnerability-scanning.md R-VULN-038, Q-VULN-304): one row of the table
// package_runtimes (migration 00209) per runtime a stored version declares, by the product of the end-of-life data (internal/vuln/runtimeeol)
// and the declaration as the version writes it. A format's extractor reads them from the format's own stored rows where those are written
// (a local publish's commit, a remote's fill or describe) and hands them to [Put]; the task describe's entry [Fill] reads what was stored
// before, from the same rows, without reading an archive. A version's mark (package_runtime_reads) is the lock of its rows: [Put] takes it
// first, [Fill] claims it only where no current extractor marked the version. The grades read the rows (VulnRuntimeNeeds) and judge them
// against the release lines.
//
// The formats that declare a runtime are a table ([Formats], formats_test.go of internal/formats/all holds it against the registry): a new
// format whose versions declare one adds its row there and in startRemoteDescribe, an extractor in internal/formatdata/<id> with one unit
// case, and, for a runtime the end-of-life table does not know yet, that table's row (runtimeeol.products).
package runtimes

import (
	"context"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/storedtext"
	"github.com/guided-traffic/quader/internal/vuln/runtimeeol"
)

// Reader is the version of the extractors: a version whose runtimes an older one read is read again by the task describe. Raise it when an
// extractor reads more or other declarations.
const Reader = 2

// MaxDeclared is the most characters of a declaration the table keeps: a longer one is no row.
const MaxDeclared = 256

// The other bounds of a row (the table's checks) and of a version.
const (
	maxProduct = 64
	maxPerItem = 20
)

// Need is a runtime a version declares.
type Need = runtimeeol.Need

// declarations is the table of the formats whose versions declare a runtime, with the products they declare: npm's engines.node, a NuGet
// package's target frameworks (.NET and .NET Framework), an Ansible collection's requires_ansible, a PyPI version's Requires-Python, the
// python a conda version's files depend on, a Helm chart version's kubeVersion, the Java line a Maven version's main JAR needs, a gem
// version's required_ruby_version, a Terraform module's required_version (Terraform and OpenTofu), a Composer version's require.php. OCI
// declares in its facts ([FactProductsOf]); Debian names a release by a repository's suite, not by a field of a version
// (runtimeeol.SuiteVerdict, the index state); generic files and ClamAV definitions declare none.
func declarations() map[string][]string {
	return map[string][]string{
		"ansible":   {runtimeeol.ProductAnsibleCore},
		"composer":  {runtimeeol.ProductPHP},
		"conda":     {runtimeeol.ProductPython},
		"helm":      {runtimeeol.ProductKubernetes},
		"maven":     {runtimeeol.ProductJava},
		"npm":       {runtimeeol.ProductNodeJS},
		"nuget":     {runtimeeol.ProductDotNet, runtimeeol.ProductDotNetFx},
		"pypi":      {runtimeeol.ProductPython},
		"rubygems":  {runtimeeol.ProductRuby},
		"terraform": {runtimeeol.ProductTerraform, runtimeeol.ProductOpenTofu},
	}
}

// Formats returns the formats whose versions declare a runtime, sorted.
func Formats() []string {
	out := make([]string, 0, len(declarations()))
	for f := range declarations() {
		out = append(out, f)
	}
	slices.Sort(out)
	return out
}

// ProductsOf returns the products a format's versions declare and this table keeps; nil for a format that declares none here.
func ProductsOf(format string) []string { return declarations()[format] }

// FactProductsOf returns the products a format's versions declare in facts the format keeps of its own, which the grades read at every
// answer instead of this table (Q-VULN-340): an OCI tag of a Helm chart declares Kubernetes by its kubeVersion, read through the tag's
// manifest digest from the chart's facts, so that a remote's tags, which have no version row, are read as a local one's. A chart is never
// graded by it (N/A, not an image), so a line's end makes no grade due. Nil for every other format.
func FactProductsOf(format string) []string {
	if format == "oci" {
		return []string{runtimeeol.ProductKubernetes}
	}
	return nil
}

// clean makes every text storable (Q-ARCH-1596) and trims it, drops the needs that are no rows of the table (an empty or overlong product
// or declaration) and keeps each once, at most maxPerItem of them.
func clean(in []Need) []Need {
	seen := map[Need]bool{}
	out := make([]Need, 0, len(in))
	for _, n := range in {
		n.Product, n.Declared = strings.TrimSpace(storedtext.Clean(n.Product)), strings.TrimSpace(storedtext.Clean(n.Declared))
		if n.Product == "" || n.Declared == "" || len(n.Product) > maxProduct || utf8.RuneCountInString(n.Declared) > MaxDeclared || seen[n] {
			continue
		}
		seen[n] = true
		if out = append(out, n); len(out) == maxPerItem {
			break
		}
	}
	return out
}

// Queries returns the statements of the transaction tx.
func Queries(tx meta.Tx) (*q.Queries, error) {
	ptx, ok := postgres.Unwrap(tx)
	if !ok {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "runtimes: the transaction is not a PostgreSQL transaction")
	}
	return q.New(ptx), nil
}

// Put replaces the rows of a version with needs and marks the version read by the current extractor, in the transaction of qs. It takes
// the version's mark first, which holds every other writer of the version until the transaction ends. A version that no longer exists
// writes nothing.
func Put(ctx context.Context, qs *q.Queries, versionID int64, needs []Need) error {
	if err := qs.PackageRuntimesMark(ctx, q.PackageRuntimesMarkParams{VersionID: versionID, Reader: Reader}); err != nil {
		return err
	}
	return write(ctx, qs, versionID, needs)
}

// write replaces the rows of a version whose mark the transaction holds.
func write(ctx context.Context, qs *q.Queries, versionID int64, needs []Need) error {
	if err := qs.PackageRuntimesClear(ctx, versionID); err != nil {
		return err
	}
	needs = clean(needs)
	p := q.PackageRuntimesPutParams{VersionID: versionID, Products: make([]string, len(needs)), Declared: make([]string, len(needs))}
	for i, n := range needs {
		p.Products[i], p.Declared[i] = n.Product, n.Declared
	}
	return qs.PackageRuntimesPut(ctx, p)
}

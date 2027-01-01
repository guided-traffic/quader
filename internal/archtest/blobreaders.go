package archtest

import (
	"go/ast"
	"go/types"
	"slices"
	"strings"

	"golang.org/x/tools/go/packages"
)

// blobReaderRule is the requirement the check enforces: a route is handed stored content only after an artifact decision (R-ARCH-008,
// Q-ARCH-149870). The host holds the content it hands out itself; a data port opens a blob by its digest past it.
const blobReaderRule = "R-ARCH-008"

// blobReaders are the functions of the data ports that open a stored blob, "<format>.<type>.<function>", with what calls each: a job, a
// hook, a screen of the API, or the routes whose handler reads it. A new one is a reviewed line: name the route, and say in its handler's
// review what the caller was asked for before the bytes are read.
func blobReaders() map[string]string {
	return map[string]string{
		"ansible.localStore.manifestOf":  "the API's import of a collection's signature, on the archive it decided",
		"ansible.viewStore.readme":       "the package screens",
		"cargo.Store.StoredIndex":        "the fill of a crate: the remote's stored index file",
		"composer.Store.StoredDocument":  "composer.dist.get (Download) and the fill: the remote's stored package document",
		"conan.Store.StoredDocument":     "the fill and the copy: the remote's stored answers",
		"conan.Store.StoredFile":         "conan.recipe.file and conan.package.file (Download) of a virtual repository, for a file below metadata/; the fill and the copy, for a manifest or a recipe",
		"conda.Store.OpenDocument":       "conda.repodata.get and conda.shards.get: the repository's built or stored index, a document",
		"conda.storedPackage.Open":       "the job that reads the link scripts",
		"conda.storedPackage.ReaderAt":   "the job that reads the link scripts",
		"cran.Store.OpenDocument":        "the shadowing check and the package screens: the remote's stored source index",
		"deb.Indexer.openMemberIndex":    "the job that builds a virtual repository's indexes",
		"deb.describeFile":               "the job that describes a cached package",
		"deb.readFile":                   "the job that reads a package's file list",
		"deb.suiteMerge.mergeHeld":       "the job that builds a virtual repository's indexes",
		"helm.Store.StoredProvenance":    "the copy of a chart's provenance file",
		"huggingface.Store.read":         "the package screens: a stored document or the model card",
		"npm.Store.readEntries":          "the job that describes a cached package",
		"npm.Store.rereadVersion":        "the job that reads the stored versions again",
		"npm.Store.scan":                 "the job that describes a cached package",
		"npm.Store.storedTags":           "the package screens: the remote's stored package document",
		"nuget.Indexer.open":             "the job that indexes symbols",
		"nuget.NuspecExtractor.read":     "the job that keeps the .nuspec of the stored packages",
		"nuget.Store.EmbeddedFile":       "nuget.flatcontainer.embedded and nuget.flatcontainer.readme (Metadata), which decide the document's path of the version and Items().Check of the .nupkg, and the package screens",
		"nuget.Store.StoredNuspec":       "nuget.flatcontainer.nuspec (Download) of a remote whose upstream speaks v2, which decides the .nuspec's path and Items().Check of the .nupkg",
		"nuget.reparseOne":               "the job that reads the stored packages again",
		"oci.Store.describeCacheConfig":  "the job that describes an image",
		"oci.Store.describeChart":        "the job that describes an image",
		"oci.Store.describeConfig":       "the job that describes an image",
		"oci.Store.layerHead":            "the job that describes an image",
		"ollama.Store.StoredFile":        "the package screens",
		"pub.Store.StoredListing":        "the fill of an archive: the remote's stored listing",
		"pypi.Store.StoredPage":          "the copy and the yank a remote's fill records: the remote's stored project page",
		"pypi.Store.companion":           "the job that extracts the core metadata",
		"pypi.blobSource.Open":           "the job that extracts the core metadata",
		"rpm.Store.describeFile":         "the job that describes a cached package",
		"rpm.virtualBuild.readLocal":     "the job that builds a virtual repository's metadata",
		"rubygems.Store.OpenBlob":        "rubygems.versions.get, rubygems.names.get and rubygems.specs.get, and the job that builds them: the repository's built index, a document",
		"rubygems.Store.StoredDocument":  "the fill of a gem: the remote's stored info document",
		"stored.Row.Read":                "the functions of the data ports that read a stored document through it, each a line of its own",
		"terraform.Store.StoredDocument": "the fill of a module: the remote's stored location answer",
		"terraform.Store.moduleDoc":      "the job that reads the stored modules and providers again",
		"terraform.Store.readDocs":       "the job that reads the stored modules and providers again",
		"terraform.Store.readSmall":      "the job that reads the stored modules and providers again",
		"vsx.Store.StoredDocument":       "the fill of a .vsix: the remote's stored signature and key",
		"vsx.Store.ViewAssets":           "the package screens",
	}
}

// CheckBlobReaders finds a function of a format's data port that opens a stored blob, itself or through stored.Row.Read, and is not named
// in readers, and a name of readers no function has any more. A use of a method Open, OpenRange or ReaderAt counts, called or taken as a
// value, whose parameters after the context name a blob (a digest and a size) or a stored file (a repository and a path). Test files are
// not loaded.
func CheckBlobReaders(module string, pkgs []*packages.Package, readers map[string]string) []Violation {
	return checkListed(module, pkgs, listed{
		prefix: "internal/formatdata/", list: "blobReaders", lines: readers, uses: opensBlob,
		missing: "opens a stored blob past the host, which holds content to an artifact decision: read it through Host.Items(), or add the line to blobReaders with what calls it",
		stale:   "opens no stored blob any more: take the line out",
	})
}

// upstreamExchangers are the functions of the formats that call RemoteFetcher.Exchange, "<format>.<type>.<function>", with what each reads
// of the answer. The call names no path, asks no populate check and stores nothing, so the host cannot hold it: an upstream's file is never
// read this way, it goes through Remote().Artifact.
func upstreamExchangers() map[string]string {
	return map[string]string{
		"npm.Format.handleAuditForward": "the advisories of a bulk audit request, a list",
		"terraform.freshLocation":       "the address a module registry names for a version, never the archive",
	}
}

// CheckUpstreamExchangers finds a function of a format that calls RemoteFetcher.Exchange, or takes it as a value, and is not named in
// callers, and a name of callers no function has any more. The format kit is no format; test files are not loaded.
func CheckUpstreamExchangers(module string, pkgs []*packages.Package, callers map[string]string) []Violation {
	return checkListed(module, pkgs, listed{
		prefix: "internal/formats/", except: "formattest", list: "upstreamExchangers", lines: callers, uses: exchanges,
		missing: "passes an upstream's answer on past the host, which holds content to an artifact decision: fetch a file through Remote().Artifact, or add the line to upstreamExchangers with what it reads",
		stale:   "calls Exchange no more: take the line out",
	})
}

// listed is a pinned list of functions: those of the packages below prefix whose declaration uses holds for.
type listed struct {
	prefix, except string // except is a folder below prefix that is left out
	list           string
	lines          map[string]string
	uses           func(*types.Info, ast.Decl) bool
	missing, stale string
}

func checkListed(module string, pkgs []*packages.Package, l listed) []Violation {
	var out []Violation
	used := map[string]bool{}
	for _, p := range pkgs {
		format, ok := strings.CutPrefix(rel(module, p.PkgPath), l.prefix)
		if p.TypesInfo == nil || !ok || l.except != "" && (format == l.except || strings.HasPrefix(format, l.except+"/")) {
			continue
		}
		for _, f := range p.Syntax {
			for _, d := range f.Decls {
				name := format + "." + declName(d)
				if !l.uses(p.TypesInfo, d) {
					continue
				}
				used[name] = true
				if l.lines[name] == "" {
					out = append(out, Violation{Rule: blobReaderRule, From: syntaxFile(module, p, f), To: name, Detail: l.missing})
				}
			}
		}
	}
	for name := range l.lines {
		if !used[name] {
			out = append(out, Violation{Rule: blobReaderRule, From: l.list, To: name, Detail: l.stale})
		}
	}
	sortViolations(out)
	return out
}

// opensBlob reports whether a declaration uses a method that opens a stored blob.
func opensBlob(info *types.Info, d ast.Decl) bool {
	return usesMethod(info, d, func(fn *types.Func) bool {
		return slices.Contains([]string{"Open", "OpenRange", "ReaderAt"}, fn.Name()) && namesBlob(fn.Signature().Params()) || readsRow(fn)
	})
}

// readsRow reports whether a function is stored.Row.Read, by which the data ports of the formats read a stored document (Q-ARCH-150040): it
// opens the blob for its caller, which is the function to review.
func readsRow(fn *types.Func) bool {
	recv := fn.Signature().Recv()
	return fn.Name() == "Read" && recv != nil && strings.HasSuffix(recv.Type().String(), "/internal/formatdata/stored.Row")
}

// exchanges reports whether a declaration uses RemoteFetcher.Exchange: a method of that name whose third parameter is formats.Exchange.
func exchanges(info *types.Info, d ast.Decl) bool {
	return usesMethod(info, d, func(fn *types.Func) bool {
		ps := fn.Signature().Params()
		return fn.Name() == "Exchange" && ps.Len() == 3 && strings.HasSuffix(ps.At(2).Type().String(), "/internal/formats.Exchange")
	})
}

// usesMethod reports whether a declaration calls or takes as a value a function that is accepts.
func usesMethod(info *types.Info, d ast.Decl, is func(*types.Func) bool) bool {
	found := false
	ast.Inspect(d, func(n ast.Node) bool {
		if s, ok := n.(*ast.SelectorExpr); ok && !found {
			fn, _ := info.Uses[s.Sel].(*types.Func)
			found = fn != nil && is(fn)
		}
		return !found
	})
	return found
}

// namesBlob reports whether parameters are a context, then a digest of 32 bytes or a byte slice and an int64, or a repository and a string.
func namesBlob(ps *types.Tuple) bool {
	if ps.Len() < 3 || ps.At(0).Type().String() != "context.Context" {
		return false
	}
	second, third := ps.At(1).Type(), ps.At(2).Type()
	if strings.HasSuffix(second.String(), "/internal/items.RepoRef") {
		return types.Identical(third.Underlying(), types.Typ[types.String])
	}
	var elem types.Type
	switch t := second.Underlying().(type) {
	case *types.Array:
		elem = t.Elem()
	case *types.Slice:
		elem = t.Elem()
	default:
		return false
	}
	return types.Identical(elem, types.Typ[types.Uint8]) && types.Identical(third, types.Typ[types.Int64])
}

// declName is the name of a function, with its receiver's type before it; "var" for a declaration that is none.
func declName(d ast.Decl) string {
	fn, ok := d.(*ast.FuncDecl)
	if !ok {
		return "var"
	}
	if fn.Recv == nil || len(fn.Recv.List) == 0 {
		return fn.Name.Name
	}
	t := fn.Recv.List[0].Type
	if s, ok := t.(*ast.StarExpr); ok {
		t = s.X
	}
	if g, ok := t.(*ast.IndexExpr); ok {
		t = g.X
	}
	if id, ok := t.(*ast.Ident); ok {
		return id.Name + "." + fn.Name.Name
	}
	return fn.Name.Name
}

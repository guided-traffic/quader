package conda

import (
	"encoding/hex"
	"net/http"
	"net/url"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/condapkg"
)

// The names of the routes: "conda.<resource>.<operation>" (R-CONDA-002).
const (
	routeShardsGet   = "conda.shards.get"
	routeShardGet    = "conda.shard.get"
	routeRepodataGet = "conda.repodata.get"
	routeFileGet     = "conda.file.get"
	routeFilePut     = "conda.file.put"
	routeTermsGet    = "conda.terms.get"

	paramName = "name"
)

// The documents of a subdir (R-CONDA-006, R-CONDA-007).
const (
	// FileShardIndex is a subdir's shard index of CEP-16.
	FileShardIndex = "repodata_shards.msgpack.zst"
	// FileRepodata and FileRepodataZst are a subdir's classic index of CEP-36, plain and compressed.
	FileRepodata    = "repodata.json"
	FileRepodataZst = FileRepodata + ".zst"
	// shardExt ends the name of a shard, `<hex>.msgpack.zst`.
	shardExt = ".msgpack.zst"
)

// pathKind is what a path of a conda repository is.
type pathKind uint8

const (
	// kindFile is `<subdir>/<file>`, a package file of CEP-26's name.
	kindFile pathKind = iota + 1
	// kindShardIndex is `<subdir>/repodata_shards.msgpack.zst`.
	kindShardIndex
	// kindShard is `<subdir>/<hex>.msgpack.zst`, a shard by the SHA-256 of its bytes.
	kindShard
	// kindRepodata is `<subdir>/repodata.json` and kindRepodataZst `<subdir>/repodata.json.zst`.
	kindRepodata
	kindRepodataZst
)

// condaPath is a path of a channel (R-CONDA-002): a subdir and one document or file below it.
type condaPath struct {
	kind   pathKind
	subdir string
	// file is the package file of a kindFile path.
	file condapkg.FileName
	// hash is the shard's name of a kindShard path.
	hash [32]byte
}

// path is the repository path the value names.
func (p condaPath) path() string {
	switch p.kind {
	case kindFile:
		return p.subdir + "/" + p.file.String()
	case kindShardIndex:
		return p.subdir + "/" + FileShardIndex
	case kindShard:
		return shardPath(p.subdir, p.hash)
	case kindRepodata:
		return p.subdir + "/" + FileRepodata
	}
	return p.subdir + "/" + FileRepodataZst
}

// shardPath is the path of a shard of a subdir.
func shardPath(subdir string, sum [32]byte) string {
	return subdir + "/" + hex.EncodeToString(sum[:]) + shardExt
}

// filePath is the path of a package file of a subdir.
func filePath(subdir, file string) string { return subdir + "/" + file }

// parsePath reads an unescaped repository path; ok is false for one outside the channel's layout: a subdir that is none of CEP-26's, a
// second level, or a last segment that is no document and no package file name (R-CONDA-002).
func parsePath(p string) (condaPath, bool) {
	subdir, last, ok := strings.Cut(p, "/")
	if !ok || !condapkg.ValidSubdir(subdir) || last == "" || strings.Contains(last, "/") {
		return condaPath{}, false
	}
	out := condaPath{subdir: subdir}
	switch last {
	case FileShardIndex:
		out.kind = kindShardIndex
		return out, true
	case FileRepodata:
		out.kind = kindRepodata
		return out, true
	case FileRepodataZst:
		out.kind = kindRepodataZst
		return out, true
	}
	if h, found := strings.CutSuffix(last, shardExt); found {
		if len(h) != 2*len(out.hash) || strings.ToLower(h) != h {
			return condaPath{}, false
		}
		if _, err := hex.Decode(out.hash[:], []byte(h)); err != nil {
			return condaPath{}, false
		}
		out.kind = kindShard
		return out, true
	}
	f, err := condapkg.ParseFileName(last)
	if err != nil {
		return condaPath{}, false
	}
	out.kind, out.file = kindFile, f
	return out, true
}

// decoded unescapes the segments of an escaped repository path; ok is false for a malformed escape, an empty segment and one that
// decodes to a slash, which no path of the layout holds.
func decoded(escaped string) (string, bool) {
	parts := strings.Split(strings.TrimPrefix(escaped, "/"), "/")
	for i, s := range parts {
		d, err := url.PathUnescape(s)
		if err != nil || d == "" || strings.Contains(d, "/") {
			return "", false
		}
		parts[i] = d
	}
	return strings.Join(parts, "/"), true
}

// matchKind matches the paths of the kinds given; a package file's params name its package.
func matchKind(kinds ...pathKind) func(string) (formats.Params, bool) {
	return func(escaped string) (formats.Params, bool) {
		p, ok := decoded(escaped)
		if !ok {
			return nil, false
		}
		cp, ok := parsePath(p)
		if !ok {
			return nil, false
		}
		for _, k := range kinds {
			if cp.kind == k {
				ps := formats.Params{}
				if cp.kind == kindFile {
					ps[paramName] = cp.file.Name
				}
				return ps, true
			}
		}
		return nil, false
	}
}

// matchTerms matches terms.json at the channel's root.
func matchTerms(escaped string) (formats.Params, bool) {
	if strings.TrimPrefix(escaped, "/") != FileTerms {
		return nil, false
	}
	return formats.Params{}, true
}

func (f *Format) buildRoutes() []formats.Route {
	const read, deploy = formats.ActionRead, formats.ActionDeploy
	files := []string{
		"noarch/acme-hello-1.0.0-py_0.conda", "linux-64/numpy-2.3.5-py313h17eae1a_0.conda", "linux-64/r-base-4.5.2-h0_0.tar.bz2",
		"osx-arm64/libzlib-1.3.1-h8359307_2.conda",
	}
	return []formats.Route{
		{
			Name: routeShardsGet, Method: http.MethodGet, Template: "/{subdir}/" + FileShardIndex, Action: read, Kind: formats.Computed,
			Examples: []string{"noarch/" + FileShardIndex, "linux-64/" + FileShardIndex},
			Match:    matchKind(kindShardIndex), Handler: f.handleShardIndex,
		},
		{
			Name: routeShardGet, Method: http.MethodGet, Template: "/{subdir}/{hex}" + shardExt, Action: read, Kind: formats.Computed,
			Examples: []string{"noarch/03aa041015bec7d786a3de8a228d3be1d051fdf3be960766fe03274e95583978" + shardExt},
			Match:    matchKind(kindShard), Handler: f.handleShard,
		},
		{
			Name: routeRepodataGet, Method: http.MethodGet, Template: "/{subdir}/{repodata}", Action: read, Kind: formats.Computed,
			Examples: []string{"noarch/" + FileRepodata, "linux-64/" + FileRepodataZst},
			Match:    matchKind(kindRepodata, kindRepodataZst), Handler: f.handleRepodata,
		},
		{
			Name: routeFileGet, Method: http.MethodGet, Template: "/{subdir}/{file}", Action: read,
			Kind: formats.Download, Examples: files, Match: matchKind(kindFile), PackageParam: paramName, Handler: f.handleFile,
		},
		{
			// A remote passes its upstream's terms through, so that conda's terms plugin sees them (R-CONDA-013, Q-CONDA-13).
			Name: routeTermsGet, Method: http.MethodGet, Template: "/" + FileTerms, Action: read, Kind: formats.Metadata,
			Classes: []formats.Class{formats.Remote}, Examples: []string{FileTerms}, Match: matchTerms, Handler: f.handleRemoteTerms,
		},
		{
			Name: routeFilePut, Method: http.MethodPut, Template: "/{subdir}/{file}", Action: deploy,
			Kind: formats.Upload, Classes: []formats.Class{formats.Local}, Examples: files, Match: matchKind(kindFile),
			PackageParam: paramName, Handler: f.handlePut,
		},
	}
}

// Match resolves a method and the escaped repository-relative path to one route (R-CONDA-002): a path outside the layout is 404, a
// method a route does not take 405 with Allow.
func (f *Format) Match(method, escapedPath string) (*formats.Route, formats.Params, error) {
	return formats.MatchRoutes(f.routes, method, escapedPath)
}

// Classify says how a path behaves (R-CONDA-002): a package file is content of its package version, which never changes (Q-CONDA-6); the
// indexes and the shards of a local are rendered from its rows (R-CONDA-010). A folder and any other path name nothing.
func (f *Format) Classify(p formats.Path) formats.PathInfo {
	if p.Folder {
		return formats.PathInfo{Kind: formats.PathMetadata}
	}
	cp, ok := parsePath(p.Path)
	switch {
	case !ok:
		return formats.PathInfo{Kind: formats.PathMetadata}
	case cp.kind == kindFile:
		return formats.PathInfo{Kind: formats.Content, Package: cp.file.Name, Version: cp.file.Version}
	}
	// An index or a shard lists the packages of many names, served to each caller as far as it reads them (R-CONDA-010, Q-CONDA-75).
	return formats.PathInfo{Kind: formats.PathComputed, NameFiltered: true}
}

// PackageDocumentPath reports ok false for every name: a channel has no document per package at a path of the name; a subdir's indexes
// list every package of it, and a name's shard is named by its hash (R-CONDA-006).
func (f *Format) PackageDocumentPath(string) (formats.Path, bool) { return formats.Path{}, false }

// notFound is the 404 of a path the repository holds nothing at, after the read check.
func notFound(what string) error { return errs.NotFoundBecause("the channel holds no " + what) }

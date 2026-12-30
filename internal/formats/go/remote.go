package gomod

import (
	"context"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/go/modpath"
	"github.com/guided-traffic/quader/internal/formats/go/version"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/upstreamurl"
)

// The remote class (formats/go.md R-GO-010, R-GO-011): a remote speaks the module proxy protocol to its upstream, a module proxy such as
// proxy.golang.org (Q-GO-9). The upstream path of a request is the request's own canonical path, so the URL map holds no row. The remote
// engine owns the freshness, the collapsing of fetches, the negative cache and the circuit; this file is what Go adds to it.
//
//	GET <emodule>/@v/list        ─▶ a document of the metadata period (600 s)  ─▶ the upstream's list ∪ the versions held, delivered, readable
//	GET <emodule>/@latest        ─▶ a document of the metadata period          ─▶ the upstream's answer, or the newest delivered version's .info
//	GET <emodule>/@v/<v>.info    ─▶ a document of the metadata period (Q-GO-27); a version that is not canonical a Volatile query
//	GET <emodule>/@v/<v>.mod|.zip ─▶ an item, fetched once (InspectFill: the zip's rules, a go.mod's module line) ─▶ the version's rows

// The defaults of a remote's periods (Q-GO-10): a list and @latest are fresh for 600 s, and an absence is remembered 600 s, so that the go
// command's probes of a path's prefixes stay cheap.
const (
	remoteMetadataTTL = 600
	remoteNotFoundTTL = 600
)

// MaxDocumentBytes bounds an upstream document held in memory (R-GO-001): a module's @v/list, @latest and a version's .info. The list of
// a module of many releases is a few KiB.
const MaxDocumentBytes = 1 << 20

// probePath is the path the connection test of a remote asks (R-GO-013): the list of the module x/mod, which every public module proxy
// holds.
const probePath = "golang.org/x/mod/@v/list"

// remoteFacts are the descriptor rows of the class remote (R-GO-001, R-GO-013).
func remoteFacts(d *formats.Descriptor) {
	metadataTTL, notFoundTTL := remoteMetadataTTL, remoteNotFoundTTL
	d.Classes = append(d.Classes, formats.Remote)
	// A module version's zip and .mod are answered from the remote engine's answer and never read back from the store, so the remote can
	// pass them through (R-REPO-044, Q-REPO-595).
	d.PassThrough = true
	// The preset golang (Q-GO-11, presets.go) and its repository in the project upstream (R-GO-013, repositories-and-proxy.md R-REPO-066).
	d.UpstreamPresets = upstreamPresets()
	d.ProbePath = probePath
	d.DefaultMetadataTTLSeconds, d.DefaultNotFoundTTLSeconds = &metadataTTL, &notFoundTTL
	d.MaxDocumentBytes = MaxDocumentBytes
	// A HEAD of a module zip names one version; a list is no probe (R-GO-013).
	d.Probes = []formats.ProbeRoute{{Route: routeZip, Method: http.MethodHead, What: "a HEAD of a module zip"}}
	// The upstream catalogue: the lookup by exact module path; no module proxy offers a search, and a module path has no levels
	// (R-GO-013, catalogue.go).
	d.Catalogue = formats.CatalogueDeclaration{Lookup: true, NoSearch: noSearch, NoLevels: noLevels}
	d.VersionCanon = versionCanon{} // the canonical version of R-GO-004: delivery rules and the catalogue
	// A version's .mod and .zip one caller fetches are one download (R-OPS-049).
	d.DownloadUnit = formats.DownloadUnitVersion
}

// Remote returns the format's remote adapter.
func (f *Format) Remote() formats.RemoteAdapter { return remoteAdapter{f: f} }

// remoteAdapter is the format's [formats.RemoteAdapter].
type remoteAdapter struct {
	formats.RemoteBase
	f *Format
}

var _ formats.RemoteAdapter = remoteAdapter{}

// latestPath is the canonical path of a module's @latest.
func latestPath(module string) (string, bool) {
	e, err := modpath.Escape(module)
	if err != nil {
		return "", false
	}
	return e + "/" + fileLatest, true
}

// infoPath is the canonical path of a version's .info; the version is escaped as the protocol escapes it.
func infoPath(module, v string) (string, bool) { return filePath(module, v, suffixInfo) }

// UpstreamRequest maps a stored path to its upstream request (R-GO-010): the path below the upstream's URL, as the module proxy protocol
// names it. Only the paths of the protocol are asked.
func (remoteAdapter) UpstreamRequest(ctx context.Context, rc formats.RemoteContext, p formats.Path, _ string) (*http.Request, error) {
	c, ok := parse(p.Path)
	if !ok || p.Folder || c.kind == kindNone || c.kind == kindOther {
		return nil, errs.E(errs.NotFound, errs.CodeNotFound, "The upstream of a Go remote is asked for the paths of the module proxy protocol only.")
	}
	return upstreamGet(ctx, rc, p.Path)
}

// UpstreamQuery maps the Volatile query of a version that is not canonical (`<emodule>/@v/master.info`) to its upstream request
// (R-GO-011): the path below the upstream's URL, without parameters; a path of the checksum database to the database's URL (R-GO-014).
func (remoteAdapter) UpstreamQuery(ctx context.Context, rc formats.RemoteContext, q formats.Query) (*http.Request, error) {
	if _, ok := classifySumDB(q.Path.Path); ok {
		return sumdbRequest(ctx, rc, q)
	}
	c, ok := parse(q.Path.Path)
	if !ok || c.kind != kindInfo || c.canonical() || len(q.Params) > 0 {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "go: a remote passes through the .info of a version that is not canonical only")
	}
	return upstreamGet(ctx, rc, q.Path.Path)
}

func upstreamGet(ctx context.Context, rc formats.RemoteContext, p string) (*http.Request, error) {
	if rc.Upstream == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "go: the remote has no upstream URL")
	}
	u, err := upstreamurl.Path(rc.Upstream, p)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "", errs.WithCause(err))
	}
	return req, nil
}

// AcceptResponse takes every answer the engine accepts: a document is read by PrepareFill, a file by InspectFill.
func (remoteAdapter) AcceptResponse(formats.Path, *http.Response) error { return nil }

// PrepareFill reads a fetched document before it is stored (R-GO-011): a list is lines of text, which the handlers read as the go
// command does (a line's first field, a canonical version of the module, the rest passed over); @latest and a version's .info are a JSON
// object naming a version of the module, the .info of a canonical version that version itself. Anything else is 502 upstream_error, and
// the stored document stays.
func (remoteAdapter) PrepareFill(_ context.Context, _ formats.RemoteContext, p formats.Path, _ string, body io.ReaderAt, size int64) (formats.Prepared, error) {
	c, ok := parse(p.Path)
	if !ok {
		return formats.Prepared{}, errs.E(errs.Internal, errs.CodeInternal, "go: a remote fills the documents of the module proxy protocol only")
	}
	if c.kind == kindList {
		return formats.Prepared{Data: readList(body, size, c.module)}, nil
	}
	if c.kind != kindLatest && c.kind != kindInfo {
		return formats.Prepared{}, errs.E(errs.Internal, errs.CodeInternal, "go: a remote fills the documents of the module proxy protocol only")
	}
	doc := make([]byte, size)
	if _, err := body.ReadAt(doc, 0); err != nil && err != io.EOF {
		return formats.Prepared{}, err
	}
	v, err := readInfo(doc, c.module)
	if err != nil {
		return formats.Prepared{}, err
	}
	if c.kind == kindInfo && v != c.version {
		return formats.Prepared{}, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream answered the .info of "+c.module+" "+c.version+
			" with the version "+v+".")
	}
	return formats.Prepared{}, nil
}

// readInfo reads an upstream's .info or @latest, `{"Version": …, "Time": …}`, and returns its version, a canonical version of the module
// (R-GO-004); anything else is 502 upstream_error.
func readInfo(doc []byte, module string) (string, error) {
	var in struct {
		Version string    `json:"Version"`
		Time    time.Time `json:"Time"`
	}
	if err := untrusted.UnmarshalJSON(doc, untrusted.Limits{DocumentBytes: MaxDocumentBytes}, &in); err != nil {
		return "", errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream's answer for "+module+" is no version's .info: "+err.Error()+".", errs.WithCause(err))
	}
	if err := version.Check(module, in.Version); err != nil {
		return "", errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream's answer for "+module+" names no version of it: "+err.Error()+".")
	}
	return in.Version, nil
}

// OnFill keeps the engine's order of fetches: a document is read at each request, so no row of the format describes it.
func (remoteAdapter) OnFill(context.Context, formats.Tx, formats.FillEvent) (formats.FillDecision, error) {
	return formats.FillByFetchTime, nil
}

// Rewrite passes a document as it is stored: the module proxy protocol's documents name versions, never an address.
func (remoteAdapter) Rewrite(_ context.Context, _ formats.RemoteContext, _ formats.Path, doc []byte, _ formats.LinkBuilder) ([]byte, error) {
	return doc, nil
}

// ExpectsType declares the protocol's types: the list's text, the JSON of @latest and .info, a zip and a .mod's text, and the checksum
// database's text and tiles.
func (remoteAdapter) ExpectsType(p formats.Path, mediaType string) bool {
	t := strings.ToLower(strings.TrimSpace(strings.Split(mediaType, ";")[0]))
	if _, ok := classifySumDB(p.Path); ok {
		return t == "text/plain" || t == "application/octet-stream"
	}
	c, ok := parse(p.Path)
	if !ok {
		return false
	}
	switch c.kind {
	case kindList, kindMod:
		return t == "text/plain" || t == "application/octet-stream"
	case kindLatest, kindInfo:
		return t == "application/json" || t == "text/plain"
	case kindZip:
		return t == "application/zip" || t == "application/octet-stream"
	}
	return false
}

// ProbeContent implements [formats.RemoteAdapter]: the probe names the version's .mod and .zip, which are all of it (R-REPO-065).
func (remoteAdapter) ProbeContent(_ context.Context, _ discover.Upstream, p formats.Probe) ([]discover.Item, error) {
	return formats.ProbeFiles(p), nil
}

// versionFiles are the files of a version a probe and a download ahead store: the .mod, which the module graph reads, and the zip.
func versionFiles(module, v string) []formats.Path {
	mod, ok1 := ModPath(module, v)
	zip, ok2 := ZipPath(module, v)
	if !ok1 || !ok2 {
		return nil
	}
	return []formats.Path{{Path: mod}, {Path: zip}}
}

// versionCanon is the format's version canon (remote-curation.md R-CUR-006): a version of R-GO-004 is canonical as written, so a rule
// names it as the go command does; anything else is no version.
type versionCanon struct{}

// Canonical implements [catalog.VersionCanon].
func (versionCanon) Canonical(v string) (string, bool) {
	v = strings.TrimSpace(v)
	return v, version.Canonical(v)
}

// metadataTTL is the remote's metadata period, the time a Volatile query's answer is kept (R-GO-011).
func metadataTTL(rq *formats.Request) time.Duration {
	if st, ok := rq.Repo.Remote(); ok && st.Cache.MetadataTTLSeconds > 0 {
		return time.Duration(st.Cache.MetadataTTLSeconds) * time.Second
	}
	return remoteMetadataTTL * time.Second
}

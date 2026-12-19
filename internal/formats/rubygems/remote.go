package rubygems

import (
	"bytes"
	"context"
	"encoding/hex"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemver"
	"github.com/guided-traffic/quader/internal/formats/rubygems/index"
	"github.com/guided-traffic/quader/internal/formats/rubygems/names"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/upstreamurl"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The remote class (formats/rubygems.md R-GEMS-015 to R-GEMS-017): a remote reads a gem source, rubygems.org by default, its compact
// index from index.rubygems.org where the source is rubygems.org (Q-GEMS-17). The remote engine owns the freshness, the collapsing of
// fetches, the negative cache, the tail refresh of versions (GEMS-2) and the circuit; this file is what RubyGems adds to it.
//
//	GET versions               ─▶ <index>versions, a document refreshed by its tail (AppendsOnly), served as stored with Range
//	GET info/<name>            ─▶ <index>info/<name>, a document of 60 s; the handler appends the held lines (held.go)
//	GET names                  ─▶ <index>names, a document of 60 s
//	GET specs.4.8.gz (and two) ─▶ <upstream><file>, documents of 60 s
//	GET quick/…/<full>.gemspec.rz ─▶ <upstream>quick/…, an immutable file
//	GET gems/<full>.gem        ─▶ BeforeArtifact: the info line's checksum ─▶ <upstream>gems/<full>.gem, checked, stored once
//	                              InspectFill: the gem read; OnCommit: the version and the file's row with its line (hooks_remote.go)

// The defaults of a remote's periods (Q-GEMS-19): a document is fresh for 60 s, rubygems.org's own max-age [V-live], since a refresh of
// versions costs its tail and an info's a 304; an absence is remembered 600 s.
const (
	remoteMetadataTTL = 60
	remoteNotFoundTTL = 600
)

// MaxDocumentBytes bounds an upstream document: rubygems.org's versions is 25 MB [V-live] and grows by its tail between its monthly
// rewrites (R-GEMS-001).
const MaxDocumentBytes = 64 << 20

// rubygemsHost is the host of the source whose compact index is on indexHost (Q-GEMS-17), as Bundler and RubyGems map it [V-doc].
const (
	rubygemsHost = "rubygems.org"
	indexHost    = "index.rubygems.org"
)

// headBytes is how much of versions or names PrepareFill reads to find the separator line: rubygems.org's versions has it after one line
// of created_at [V-live].
const headBytes = 4096

// remoteFacts are the descriptor rows of the class remote (R-GEMS-001, R-GEMS-015 to R-GEMS-018).
func remoteFacts(d *formats.Descriptor) {
	metadataTTL, notFoundTTL := remoteMetadataTTL, remoteNotFoundTTL
	d.Classes = append(d.Classes, formats.Remote)
	d.UpstreamPresets = upstreamPresets()
	// The connection test asks the compact index's versions (R-GEMS-018).
	d.ProbePath = pathVersions
	d.DefaultMetadataTTLSeconds, d.DefaultNotFoundTTLSeconds = &metadataTTL, &notFoundTTL
	d.MaxDocumentBytes = MaxDocumentBytes
	// Bundler checks every .gem against its info line, RubyGems none, so the remote checks it whatever the policy (Q-GEMS-20).
	d.ChecksumAlwaysVerified, d.VerifyAnnouncedDigests = true, true
	// A HEAD of a .gem names one platform's file of a version (R-GEMS-018).
	d.Probes = []formats.ProbeRoute{{Route: routeGem, Method: http.MethodHead, What: "a HEAD of a .gem", File: true}}
	// The upstream catalogue: the lookup by exact name over the gem's info, the search through the source's search API (catalogue.go).
	d.Catalogue = formats.CatalogueDeclaration{Lookup: true, Search: true, NoLevels: noLevels}
	d.VersionCanon = versionCanon{} // the version as RubyGems reads it (R-GEMS-003): delivery rules and the catalogue
	// One platform's .gem of a version, the one a client installs (R-OPS-049).
	d.DownloadUnit = formats.DownloadUnitVersion
}

// Remote returns the format's remote adapter.
func (f *Format) Remote() formats.RemoteAdapter { return remoteAdapter{f: f} }

// remoteAdapter is the format's [formats.RemoteAdapter].
type remoteAdapter struct {
	formats.RemoteBase
	f *Format
}

var (
	_ formats.RemoteAdapter       = remoteAdapter{}
	_ formats.AppendOnlyDocuments = remoteAdapter{}
	_ formats.RefusalReader       = remoteAdapter{}
	_ formats.FillInspector       = remoteAdapter{}
	_ formats.FillStreamer        = remoteAdapter{}
	_ formats.VersionLister       = remoteAdapter{}
)

// remotePath is what a remote path is to the upstream: a document of the compact index, a specs file, a .rz or a .gem.
type remotePath uint8

const (
	pathNone remotePath = iota
	// pathIndex is versions, names or info/<name>: on index.rubygems.org for rubygems.org.
	pathIndex
	// pathSpecs is one of the three specs files: a document of the source.
	pathSpecs
	// pathRZ is a version's .rz, pathGem its .gem: immutable files of the source.
	pathRZ
	pathGem
)

// classifyRemote reads a stored path of a remote.
func classifyRemote(p formats.Path) remotePath {
	if p.Folder {
		return pathNone
	}
	switch p.Path {
	case pathVersions, pathNames:
		return pathIndex
	case fileSpecs, fileLatestSpecs, filePrereleaseSpecs:
		return pathSpecs
	}
	if _, ok := names.ParseInfoPath(p.Path); ok {
		return pathIndex
	}
	if len(names.ParseSpecPath(p.Path)) > 0 {
		return pathRZ
	}
	if len(names.ParseGemPath(p.Path)) > 0 {
		return pathGem
	}
	return pathNone
}

// isDocument reports whether a remote path is a document the remote refreshes after its period: the compact index and the specs files.
func isDocument(p formats.Path) bool {
	k := classifyRemote(p)
	return k == pathIndex || k == pathSpecs
}

// indexBase is the base of the compact index of an upstream (Q-GEMS-17): index.rubygems.org, with the upstream's port and path, for a
// source on the host rubygems.org; the source itself for any other.
func indexBase(u *url.URL) *url.URL {
	if !strings.EqualFold(u.Hostname(), rubygemsHost) {
		return u
	}
	c := *u
	c.Host = indexHost
	if port := u.Port(); port != "" {
		c.Host += ":" + port
	}
	return &c
}

// UpstreamRequest maps a stored path to its upstream request (R-GEMS-015): versions, names and info/<name> below the compact index's base
// (indexBase), the specs files, a .rz and a .gem below the upstream's URL. Any other path has no upstream address.
func (remoteAdapter) UpstreamRequest(ctx context.Context, rc formats.RemoteContext, p formats.Path, _ string) (*http.Request, error) {
	if rc.Upstream == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "rubygems: the remote has no upstream URL")
	}
	base := rc.Upstream
	switch classifyRemote(p) {
	case pathIndex:
		base = indexBase(rc.Upstream)
	case pathSpecs, pathRZ, pathGem:
	default:
		return nil, notUpstreamPath()
	}
	u, err := upstreamurl.Path(base, p.Path)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "", errs.WithCause(err))
	}
	return req, nil
}

// notUpstreamPath refuses a path the protocol has no upstream address for.
func notUpstreamPath() error {
	return errs.E(errs.NotFound, errs.CodeNotFound,
		"The upstream of a RubyGems remote is asked for its compact index, its specs files, a version's .rz and a .gem only.")
}

// documentTooLarge is the 502 of an upstream document above the bound: nothing is stored, the stored document stays.
func documentTooLarge() error {
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamItemTooLarge,
		"The upstream's document is larger than "+strconv.Itoa(MaxDocumentBytes>>20)+" MiB, the most a RubyGems remote reads; the document "+
			"it stored before, if any, is served.")
}

// notIndex is the 502 of an upstream document that is no compact index file: nothing is stored, the stored document stays.
func notIndex(path, why string) error {
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream's "+path+" "+why+"; it is no file of a compact index, and "+
		"the remote keeps what it stored before, if anything.")
}

// AcceptResponse refuses a whole document that announces more than MaxDocumentBytes before a byte is read; one of unknown length is held
// to the bound as it arrives, by the engine's bound of the document.
func (remoteAdapter) AcceptResponse(p formats.Path, resp *http.Response) error {
	if isDocument(p) && resp.StatusCode == http.StatusOK && resp.ContentLength > MaxDocumentBytes {
		return documentTooLarge()
	}
	return nil
}

// ExpectsType declares the protocol's types: the compact index's text, the specs files' and the .rz's compressed bytes, a .gem's tar,
// each also as the bytes a static host or an object store names them.
func (remoteAdapter) ExpectsType(p formats.Path, mediaType string) bool {
	t := strings.ToLower(strings.TrimSpace(strings.Split(mediaType, ";")[0]))
	if t == "application/octet-stream" || t == "binary/octet-stream" {
		return classifyRemote(p) != pathNone
	}
	switch classifyRemote(p) {
	case pathIndex:
		return t == "text/plain"
	case pathSpecs:
		return t == "application/gzip" || t == "application/x-gzip"
	case pathRZ:
		return t == "application/x-deflate"
	case pathGem:
		return t == "application/x-tar"
	}
	return false
}

// AppendsOnly implements [formats.AppendOnlyDocuments]: versions grows by its tail between the upstream's rewrites (R-GEMS-016, Q-GEMS-18).
func (remoteAdapter) AppendsOnly(p formats.Path, _ string) bool {
	return !p.Folder && p.Path == pathVersions
}

// infoFill is an info file's fill Data: the gem and the versions its readable lines list, each once, in the file's order.
type infoFill struct {
	name     string
	versions []string
}

// PrepareFill reads a fetched document before it is stored (R-GEMS-015): versions and names must have the separator line `---` near
// their start, an info file must begin with it, a specs file must be gzip; anything else is 502 upstream_error, and the stored document
// stays. An info file's lines are read as Bundler reads them; a line Quader cannot read is kept as it came and lists no version.
func (remoteAdapter) PrepareFill(ctx context.Context, _ formats.RemoteContext, p formats.Path, _ string, body io.ReaderAt, size int64) (formats.Prepared, error) {
	if size > MaxDocumentBytes {
		return formats.Prepared{}, documentTooLarge()
	}
	switch classifyRemote(p) {
	case pathSpecs:
		head := make([]byte, min(size, 2))
		if _, err := body.ReadAt(head, 0); err != nil && err != io.EOF {
			return formats.Prepared{}, err
		}
		if !bytes.Equal(head, []byte{0x1f, 0x8b}) {
			return formats.Prepared{}, notIndex(p.Path, "is not gzip")
		}
		return formats.Prepared{}, nil
	case pathIndex:
	default:
		return formats.Prepared{}, errs.E(errs.Internal, errs.CodeInternal, "rubygems: a remote fills the compact index and the specs files only")
	}
	name, isInfo := names.ParseInfoPath(p.Path)
	if !isInfo {
		head := make([]byte, min(size, headBytes))
		if _, err := body.ReadAt(head, 0); err != nil && err != io.EOF {
			return formats.Prepared{}, err
		}
		if !bytes.HasPrefix(head, []byte(index.Separator+"\n")) && !bytes.Contains(head, []byte("\n"+index.Separator+"\n")) {
			return formats.Prepared{}, notIndex(p.Path, "has no "+index.Separator+" line")
		}
		return formats.Prepared{}, nil
	}
	release, err := workmem.Charge(ctx, 2*size)
	if err != nil {
		return formats.Prepared{}, err
	}
	defer release()
	doc := make([]byte, size)
	if _, err := body.ReadAt(doc, 0); err != nil && err != io.EOF {
		return formats.Prepared{}, err
	}
	lines, ok := infoLines(doc)
	if !ok {
		return formats.Prepared{}, notIndex(p.Path, "does not begin with a "+index.Separator+" line")
	}
	fill := &infoFill{name: name}
	seen := map[string]bool{}
	for _, l := range lines {
		if !seen[l.Version] {
			seen[l.Version] = true
			fill.versions = append(fill.versions, l.Version)
		}
	}
	return formats.Prepared{Data: fill}, nil
}

// infoLines reads the lines of an upstream's info file that Quader reads, in the file's order; a line it cannot read is left out. ok is
// false for a file that does not begin with the separator line, which every compact index writes [V-live]; an empty file has no line.
func infoLines(doc []byte) (lines []index.InfoLine, ok bool) {
	if len(doc) == 0 {
		return nil, true
	}
	rest, ok := bytes.CutPrefix(doc, []byte(index.Separator+"\n"))
	if !ok {
		return nil, false
	}
	for _, raw := range strings.Split(string(rest), "\n") {
		if raw == "" {
			continue
		}
		if l, err := index.ParseInfoLine(raw); err == nil {
			lines = append(lines, l)
		}
	}
	return lines, true
}

// OnFill keeps the engine's order: a fetch older than the stored document stores nothing (R-REPO-026). A remote's document records no
// rows of its own; what a client is served of it is read at each request.
func (remoteAdapter) OnFill(context.Context, formats.Tx, formats.FillEvent) (formats.FillDecision, error) {
	return formats.FillByFetchTime, nil
}

// Rewrite returns a stored document as it is: every path in the compact index is relative to the source, so nothing names the upstream.
// The held lines of an info file and the filter of a caller are the handlers' (held.go, handlers_remote.go).
func (remoteAdapter) Rewrite(_ context.Context, _ formats.RemoteContext, _ formats.Path, doc []byte, _ formats.LinkBuilder) ([]byte, error) {
	return doc, nil
}

// lineOf finds the line of a file in an info file's lines: its version as written and its platform, none for a pure gem.
func lineOf(lines []index.InfoLine, f names.Full) (index.InfoLine, bool) {
	platform := ""
	if !f.IsRuby() {
		platform = f.Platform
	}
	for _, l := range lines {
		if l.Version == f.Version.String() && l.Platform == platform {
			return l, true
		}
	}
	return index.InfoLine{}, false
}

// checksumOf is a line's checksum as a SHA-256, nil where it names none Quader reads.
func checksumOf(l index.InfoLine) []byte {
	if len(l.Checksum) != 64 {
		return nil
	}
	sum, err := hex.DecodeString(l.Checksum)
	if err != nil {
		return nil
	}
	return sum
}

// BeforeArtifact announces a .gem's checksum (R-GEMS-017, Q-GEMS-20): a stored .gem its stored SHA-256; any other the checksum of its
// line in the gem's info file, read through the engine (fresh, revalidated or fetched under its period), which the engine holds the
// download to whatever the policy (ChecksumAlwaysVerified). A .gem the info file does not list is 404 before any request for it. A
// .gem whose gem has no info file at the upstream, or whose line names no checksum, is filled unchecked (Q-GEMS-42). Where the path reads
// more than one way, the reading whose gem's info lists the file is taken. A .rz is announced nothing: no document names its digest. The
// cache view never contacts the upstream.
func (remoteAdapter) BeforeArtifact(ctx context.Context, h formats.Host, rq *formats.Request, p formats.Path) (formats.Digests, error) {
	readings := names.ParseGemPath(p.Path)
	if len(readings) == 0 || rq.CacheView {
		return formats.Digests{}, nil
	}
	if it, found, err := h.Remote().Cached(ctx, rq, p); err != nil {
		return formats.Digests{}, err
	} else if found {
		return formats.Digests{SHA256: it.Digests.SHA256}, nil
	}
	unlisted := false
	for _, f := range readings {
		doc, err := h.Remote().Metadata(ctx, rq, formats.Path{Path: names.InfoPath(f.Name)}, "")
		if err != nil {
			return formats.Digests{}, err
		}
		if doc.Status.Negative {
			continue
		}
		b, err := doc.Bytes(ctx)
		if err != nil {
			return formats.Digests{}, err
		}
		lines, _ := infoLines(b)
		if l, ok := lineOf(lines, f); ok {
			return formats.Digests{SHA256: checksumOf(l)}, nil
		}
		unlisted = true
	}
	if unlisted {
		return formats.Digests{}, notFound("file " + gemFile(p.Path))
	}
	return formats.Digests{}, nil
}

// ProbeContent implements [formats.RemoteAdapter]: a probe's download is its .gem (R-REPO-065). The .rz gem install reads beside it is
// fetched at its first read (Q-GEMS-51): a plan names files of the class content, and a .rz is a document Quader renders on a local
// repository, which the format's one classification of a path, for every class, names computed.
func (remoteAdapter) ProbeContent(_ context.Context, _ discover.Upstream, p formats.Probe) ([]discover.Item, error) {
	return formats.ProbeFiles(p), nil
}

// ListedVersions implements [formats.VersionLister] (repositories-and-proxy.md R-REPO-079): a gem's info file names every version of the
// gem the upstream offers, each of its readable lines one; versions, names and the specs files name none Quader reads per gem.
func (remoteAdapter) ListedVersions(_ formats.Path, _ string, data any) (formats.VersionListing, bool) {
	fill, ok := data.(*infoFill)
	if !ok {
		return formats.VersionListing{}, false
	}
	return formats.VersionListing{Packages: []formats.ListedPackage{{Name: fill.name, Versions: fill.versions}}}, true
}

// DeletedVersions implements [formats.VersionLister]: the upstream's 404 of a gem's info file is the gem's deletion, as rubygems.org
// answers for a gem none of whose versions it lists [V-live].
func (remoteAdapter) DeletedVersions(p formats.Path, _ string) (string, string, bool) {
	if p.Folder {
		return "", "", false
	}
	name, ok := names.ParseInfoPath(p.Path)
	return name, "", ok
}

// versionCanon is the format's version canon (remote-curation.md R-CUR-006): a version as RubyGems reads it (R-GEMS-003), the identity of
// a version within its gem; anything else is no version.
type versionCanon struct{}

// Canonical implements [catalog.VersionCanon].
func (versionCanon) Canonical(v string) (string, bool) {
	ver, err := gemver.Parse(strings.TrimSpace(v))
	if err != nil {
		return "", false
	}
	return ver.String(), true
}

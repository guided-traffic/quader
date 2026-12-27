package nuget

import (
	"bytes"
	"context"
	"encoding/hex"
	"net/http"
	"slices"
	"strings"
	"unicode"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/nuget/rows"
	"github.com/guided-traffic/quader/internal/formats/nuget/symbols"
	"github.com/guided-traffic/quader/internal/qname"
)

// The symbol server (R-NUGET-021) and the symbol proxy (R-NUGET-022): GET <feed>/symbols/<key>, the Simple Symbol Query
// Protocol a debugger speaks. A local repository serves the PDBs the job nuget-symbol-index extracted from its symbol packages,
// a remote one caches what its symbol server sends, a virtual one asks its members in tier order.

// NuGetOrgSymbolServer is nuget.org's symbol server, the value nuget.org's preset gives nuget.symbolServerUrl (R-NUGET-022,
// Q-NUGET-178).
const NuGetOrgSymbolServer = "https://symbols.nuget.org/download/symbols"

// resolvedFromHeader names the member of a virtual repository that served a symbol file (R-REPO-019).
const resolvedFromHeader = "Quader-Resolved-From"

// memberRef names a member as a virtual repository's member list and the core's walk write it in Quader-Resolved-From
// (repository.MemberRef, which a format does not import): the bare key in the virtual repository's project, else the qualified name.
func memberRef(project string, member qname.Repo) string {
	if member.Project == project {
		return member.Key
	}
	return member.String()
}

// symbolChecksumHeader is the request header a debugger lists the PDB checksums of the module's PE/COFF checksum entry in
// (R-NUGET-021).
const symbolChecksumHeader = "SymbolChecksum"

// SymbolReader is the part of the data port the symbol server reads (internal/formatdata/nuget/symbols.go): a separate
// interface beside [Store], as [EmbeddedReader] is; the bound value and the twin of nugettest implement both.
type SymbolReader interface {
	// SymbolFiles reads the files of a lower-cased key in one repository: the PDB of every version whose symbol package is
	// indexed without an error and whose version and file are not in the trash, the symbol package pushed first in front. checksums
	// are the SHA-256 checksums a request names, of which a Portable PDB must have one; nil is a request that names no checksum.
	SymbolFiles(ctx context.Context, repoID int64, key string, checksums [][]byte) ([]rows.SymbolFile, error)
}

func symbolPortOf(ports formats.DataPorts) (SymbolReader, error) {
	if ports != nil {
		if p, ok := ports.FormatData(ID).(SymbolReader); ok {
			return p, nil
		}
	}
	return nil, errs.E(errs.Internal, errs.CodeInternal, "nuget: the data port reads no symbol files")
}

// errNoSymbolFile is the 404 of a key no file answers: the debugger's "not found", which it neither retries nor counts as a
// failure of the symbol server (R-NUGET-021), and the one not found of a missing or hidden resource (R-AUTHZ-016).
func errNoSymbolFile() error {
	return errs.NotFoundBecause("no symbol file has the key")
}

// maxSymbolKeyBytes bounds a key: three file names and a 40-character index.
const maxSymbolKeyBytes = 1024

// symbolKeyOf validates the key of a request, "<file>/<index>/<file>" (SSQP key conventions), and lower-cases it, as keys are
// compared case-insensitively (R-NUGET-021). Any other shape, and a segment that cannot be a path segment, names no file.
func symbolKeyOf(raw string) (string, bool) {
	if len(raw) > maxSymbolKeyBytes {
		return "", false
	}
	segs := strings.Split(raw, "/")
	if len(segs) != 3 {
		return "", false
	}
	for _, s := range segs {
		if s == "" || s == "." || s == ".." || strings.ContainsFunc(s, func(r rune) bool { return r == '\\' || unicode.IsControl(r) }) {
			return "", false
		}
	}
	return strings.ToLower(raw), true
}

// symbolChecksum is one entry of a SymbolChecksum header: the algorithm's name, lower-cased, and the checksum.
type symbolChecksum struct {
	alg string
	sum []byte
}

// symbolChecksums are the checksums a request lists, sorted and without duplicates; empty for a request without the header or
// whose header holds no entry that reads.
type symbolChecksums []symbolChecksum

const (
	maxChecksumHeaderBytes = 2048
	maxChecksums           = 8
	maxChecksumBytes       = 64
)

// parseSymbolChecksums reads a SymbolChecksum header, "<algorithm>:<hex>" entries separated by ";" (R-NUGET-021). An entry
// that does not read is left out, so a header that holds none is no header.
func parseSymbolChecksums(h string) symbolChecksums {
	if h == "" || len(h) > maxChecksumHeaderBytes {
		return nil
	}
	var out symbolChecksums
	for part := range strings.SplitSeq(h, ";") {
		alg, hx, ok := strings.Cut(strings.TrimSpace(part), ":")
		alg = strings.ToLower(alg)
		if !ok || !checksumAlgorithm(alg) {
			continue
		}
		sum, err := hex.DecodeString(hx)
		if err != nil || len(sum) == 0 || len(sum) > maxChecksumBytes {
			continue
		}
		out = append(out, symbolChecksum{alg: alg, sum: sum})
	}
	slices.SortFunc(out, func(a, b symbolChecksum) int {
		if c := strings.Compare(a.alg, b.alg); c != 0 {
			return c
		}
		return bytes.Compare(a.sum, b.sum)
	})
	out = slices.CompactFunc(out, func(a, b symbolChecksum) bool { return a.alg == b.alg && bytes.Equal(a.sum, b.sum) })
	if len(out) > maxChecksums {
		return nil
	}
	return out
}

// checksumAlgorithm reports whether a lower-cased name can be an algorithm of a PDB checksum entry: letters and digits.
func checksumAlgorithm(alg string) bool {
	if alg == "" || len(alg) > 16 {
		return false
	}
	return !strings.ContainsFunc(alg, func(r rune) bool { return (r < 'a' || r > 'z') && (r < '0' || r > '9') })
}

// admits reports whether a file of the kind and checksum may be served to the request (R-NUGET-021): a request without
// checksums takes any file, a Windows PDB is not checked, and a Portable PDB is served only when one listed SHA-256 is its
// checksum.
func (c symbolChecksums) admits(kind string, sha256 []byte) bool {
	if len(c) == 0 || kind != string(symbols.Portable) {
		return true
	}
	return slices.ContainsFunc(c, func(x symbolChecksum) bool { return x.alg == "sha256" && bytes.Equal(x.sum, sha256) })
}

// sha256 are the SHA-256 checksums among them, the only ones the index holds: nil for a request without checksums, not nil and empty for
// one that names none of SHA-256.
func (c symbolChecksums) sha256() [][]byte {
	if len(c) == 0 {
		return nil
	}
	out := [][]byte{}
	for _, x := range c {
		if x.alg == "sha256" {
			out = append(out, x.sum)
		}
	}
	return out
}

// header writes the checksums as a debugger sends them, "SHA256:<HEX>" entries joined by ";": the form a symbol server is
// forwarded (R-NUGET-022).
func (c symbolChecksums) header() string {
	parts := make([]string, len(c))
	for i, x := range c {
		parts[i] = strings.ToUpper(x.alg) + ":" + strings.ToUpper(hex.EncodeToString(x.sum))
	}
	return strings.Join(parts, ";")
}

// segment writes the checksums as one path segment, "<algorithm>-<hex>" entries joined by "+", lower-case: the variant of a
// remote's cached symbol file (Q-NUGET-176).
func (c symbolChecksums) segment() string {
	parts := make([]string, len(c))
	for i, x := range c {
		parts[i] = x.alg + "-" + hex.EncodeToString(x.sum)
	}
	return strings.Join(parts, "+")
}

// checksumsOfSegment reads a segment [symbolChecksums.segment] wrote; ok is false for one that is no such segment.
func checksumsOfSegment(seg string) (symbolChecksums, bool) {
	if seg == "" {
		return nil, false
	}
	var out symbolChecksums
	for part := range strings.SplitSeq(seg, "+") {
		alg, hx, ok := strings.Cut(part, "-")
		sum, err := hex.DecodeString(hx)
		if !ok || !checksumAlgorithm(alg) || err != nil || len(sum) == 0 || len(sum) > maxChecksumBytes || hex.EncodeToString(sum) != hx {
			return nil, false
		}
		out = append(out, symbolChecksum{alg: alg, sum: sum})
	}
	if len(out) > maxChecksums || out.segment() != seg {
		return nil, false
	}
	return out, true
}

// SymbolCachePath is the canonical path a remote repository caches the symbol file of a key under (R-NUGET-015, R-NUGET-022,
// Q-NUGET-176): ".symbols/<key>" for a request without checksums, and for one with checksums
// ".symbols/<file>/<index>/<checksums>/<file>", so that the file fetched for one set of checksums, and the upstream's miss for
// it, are kept apart from every other set's.
func SymbolCachePath(key string, sums symbolChecksums) string {
	if len(sums) == 0 {
		return canonSymbols + "/" + key
	}
	file, rest, _ := strings.Cut(key, "/")
	index, _, _ := strings.Cut(rest, "/")
	return canonSymbols + "/" + file + "/" + index + "/" + sums.segment() + "/" + file
}

// symbolCacheTarget reads a canonical path below ".symbols/" of a remote repository: the key and the checksums its fetch
// sends. ok is false for a path no symbol file is cached under.
func symbolCacheTarget(segs []string) (key string, sums symbolChecksums, ok bool) {
	switch {
	case len(segs) == 4 && segs[0] == canonSymbols:
		key, ok = symbolKeyOf(strings.Join(segs[1:], "/"))
		return key, nil, ok && key == strings.Join(segs[1:], "/")
	case len(segs) == 5 && segs[0] == canonSymbols && segs[1] == segs[4]:
		if sums, ok = checksumsOfSegment(segs[3]); !ok {
			return "", nil, false
		}
		key, ok = symbolKeyOf(segs[1] + "/" + segs[2] + "/" + segs[4])
		return key, sums, ok && key == segs[1]+"/"+segs[2]+"/"+segs[4]
	}
	return "", nil, false
}

// handleSymbols is GET v3/symbols/{key...} (R-NUGET-021, R-NUGET-022). Every answer names SymbolChecksum in Vary, because the
// request's checksums decide which file it gets or whether it gets one: a cache in front of the repository, a Bastion's
// included (bastion.md R-BAS-021), keeps the answers apart per checksum.
func (f *Format) handleSymbols(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	w.Header().Add("Vary", symbolChecksumHeader)
	key, ok := symbolKeyOf(rq.Params.Get("key"))
	if !ok {
		return errNoSymbolFile()
	}
	sums := parseSymbolChecksums(rq.Header.Get(symbolChecksumHeader))
	switch rq.Repo.Class {
	case formats.Remote:
		return f.remoteSymbols(ctx, rq, w, key, sums)
	case formats.Virtual:
		return f.virtualSymbols(ctx, rq, w, key, sums)
	}
	it, found, err := f.localSymbol(ctx, rq, key, sums)
	switch {
	case err != nil:
		return err
	case !found:
		return errNoSymbolFile()
	}
	return serveSymbol(ctx, rq, w, it)
}

// serveSymbol serves a symbol file as the octet stream a debugger reads, with the core's conditionals and ranges.
func serveSymbol(ctx context.Context, rq *formats.Request, w http.ResponseWriter, it formats.Item) error {
	return rq.Host.Items().Serve(ctx, rq, mediaTypeWriter{ResponseWriter: w, mediaType: nupkgMediaType}, it, formats.ServeMayRevalidate)
}

// localSymbol finds the file of the key in the repository rq addresses (a local member of a virtual repository through
// [formats.Request.Member]) that the request's checksums admit and the caller may read, whose version the endpoint exposes
// (R-NUGET-034, Q-NUGET-177): of several the one whose symbol package was pushed first, so that a later push replaces none
// (Q-NUGET-267). The read is decided on the file's version as for a package download (R-NUGET-013).
// found is false when no file answers; the refusal of the first file the caller may not read is returned when no other
// does, so that an anonymous caller is challenged as on a download (R-NUGET-012). In a member of a virtual repository a file
// the caller may not read is passed over silently (R-AUTHZ-009 rule 2): no refusal is returned, audited or counted.
func (f *Format) localSymbol(ctx context.Context, rq *formats.Request, key string, sums symbolChecksums) (it formats.Item, found bool, err error) {
	port, err := symbolPortOf(rq.Host)
	if err != nil {
		return formats.Item{}, false, err
	}
	repo := rq.RepoRef()
	files, err := port.SymbolFiles(ctx, repo.ID, key, sums.sha256())
	if err != nil {
		return formats.Item{}, false, err
	}
	var refused error
	silent := rq.Addressed() != rq.Repo.Name && !rq.Subject.Anonymous
	for _, sf := range files {
		if !sums.admits(sf.Kind, sf.Checksum) {
			continue
		}
		if silent {
			allowed, err := rq.Host.PathsAllowed(ctx, rq, formats.ActionRead, []string{sf.Path})
			if err != nil {
				return formats.Item{}, false, err
			}
			if len(allowed) != 1 || !allowed[0] {
				continue
			}
		}
		if err := rq.Host.Authorize(ctx, rq, formats.Target{Package: sf.LowerID, Version: sf.LowerVersion, Path: sf.Path, Actions: []formats.Action{formats.ActionRead}}); err != nil {
			if !errs.IsMemberMiss(err) && errs.KindOf(err) != errs.Unauthenticated {
				return formats.Item{}, false, err
			}
			if refused == nil {
				refused = err
			}
			continue
		}
		if hiddenVersion(rq, sf.LowerID, sf.LowerVersion) {
			continue
		}
		it, found, err := rq.Host.Items().Stat(ctx, repo, formats.Path{Path: sf.Path})
		if err != nil {
			return formats.Item{}, false, err
		}
		if found && !it.Folder {
			return it, true, nil
		}
	}
	return formats.Item{}, false, refused
}

// remoteSymbols serves a key through a remote repository addressed directly (R-NUGET-022): from its cache, or fetched from
// nuget.symbolServerUrl through the remote request path, which decides nothing itself. The read is decided at the file's canonical path as
// one of no package (R-NUGET-013), and the refusal of a globally claimed name sees the key's routing name (R-NUGET-015, Q-NUGET-266), so a
// protected assembly name is never asked for upstream. On an endpoint with exposure rules a remote's symbol file belongs to no version
// the rules could expose, and answers 404 (Q-NUGET-177).
func (f *Format) remoteSymbols(ctx context.Context, rq *formats.Request, w http.ResponseWriter, key string, sums symbolChecksums) error {
	if viewOf(rq) != nil || !rq.Repo.Admits(routingName(key), false) {
		return errNoSymbolFile()
	}
	p := formats.Path{Path: SymbolCachePath(key, sums)}
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Path: p.Path, Actions: []formats.Action{formats.ActionRead}}); err != nil {
		return err
	}
	err := rq.Host.Remote().Artifact(ctx, rq, p, formats.Digests{}, mediaTypeWriter{ResponseWriter: w, mediaType: nupkgMediaType})
	return symbolMiss(err, sums)
}

// virtualSymbols serves a key through a virtual repository (R-NUGET-022): the local members in resolution order from their
// indexed symbol packages, then the remote members' caches and upstreams through the walk of R-REPO-019 step 6, which the
// plan of the key's routing name leads, so that a claim or a pin rule keeps a protected assembly name from every remote
// member. The key names no package, so the plan decides a member's read anywhere in it: a local member's file is decided on its
// version (localSymbol), which a caller whose grants name packages may read. A remote's file belongs to no package, and the walk
// decides the read and the fill at its path (R-NUGET-013). A member that refuses counts as not found (R-REPO-019 step 4): but for
// a challenge, every miss is the one 404 of the plan at the key's path, so that it names no placeholder the caller could not read.
func (f *Format) virtualSymbols(ctx context.Context, rq *formats.Request, w http.ResponseWriter, key string, sums symbolChecksums) error {
	p := formats.Path{Path: SymbolCachePath(key, sums)}
	info := f.Classify(p)
	anywhere := info
	anywhere.NameFiltered = true
	plan, err := rq.Host.Resolver().Plan(ctx, rq, p, anywhere)
	if err != nil {
		return err
	}
	if !plan.Admitted {
		return errNoSymbolFile()
	}
	var refused error
	remotes := false
	for _, m := range plan.Members {
		if m.Tier != formats.TierLocal {
			remotes = true
			continue
		}
		mrq, err := memberRequest(rq, m.Member.Name)
		if err != nil {
			return err
		}
		it, found, err := f.localSymbol(ctx, mrq, key, sums)
		switch {
		case found:
			// The member that answers is named as the walk of R-REPO-019 names it, except on an endpoint with exposure rules (R-EP-018).
			if !rq.Endpoint.Rules {
				w.Header().Set(resolvedFromHeader, memberRef(rq.Repo.Name.Project, m.Member.Name))
			}
			return serveSymbol(ctx, mrq, w, it)
		case err != nil && !errs.IsMemberMiss(err) && errs.KindOf(err) != errs.Unauthenticated:
			return err
		case errs.KindOf(err) == errs.Unauthenticated && refused == nil:
			refused = err
		}
	}
	if remotes && viewOf(rq) == nil {
		err := rq.Host.Resolver().Artifact(ctx, rq, p, info, mediaTypeWriter{ResponseWriter: w, mediaType: nupkgMediaType})
		if err = symbolMiss(err, sums); err == nil || !errs.IsMemberMiss(err) {
			return err
		}
	}
	if refused != nil {
		return refused
	}
	if plan, err = rq.Host.Resolver().Plan(ctx, rq, p, info); err != nil {
		return err
	}
	return plan.Unknown(errNoSymbolFile())
}

// symbolMiss turns a symbol server's refusal of a request without checksums into the miss it means: nuget.org's answers such
// a request 403 whatever the key (measured on 2026-12-07; it serves a Portable PDB only to a request that names its checksum),
// which the remote request path reports as a refused credential (502 upstream_auth_failed). For the debugger it is "not
// found", which it neither retries nor counts against the symbol location (Q-NUGET-176). Every other answer stays as it is.
func symbolMiss(err error, sums symbolChecksums) error {
	if e, ok := errs.As(err); ok && len(sums) == 0 && e.Code == errs.CodeUpstreamAuthFailed {
		return errs.E(errs.NotFound, errs.CodeNotFound, "The symbol server serves this key only to a request that names its checksum (SymbolChecksum).",
			errs.WithCause(err))
	}
	return err
}

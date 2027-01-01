package hex

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/hex/registry"
	"github.com/guided-traffic/quader/internal/formats/hex/rows"
)

// docCacheControl is the caching of every registry resource and of public_key (R-HEX-004, Q-HEX-16): each is rendered for its caller,
// so no shared cache keeps it, and a client asks again with If-None-Match.
const docCacheControl = "private, no-cache"

// maxRendered is the largest decoded resource Quader renders (R-HEX-004): what leaves its signed file within hex_core's 16 MiB, which a
// client and a remote apply.
var maxRendered = registry.MaxPayload(registry.DefaultLimits())

// handleNames is GET and HEAD of names (R-HEX-012): the packages the caller may read, each with the newest change of its releases.
func (f *Format) handleNames(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	listed, err := f.listed(ctx, rq)
	if err != nil {
		return err
	}
	msg := registry.Names{Repository: repoName}
	var newest time.Time
	for _, l := range listed {
		n := len(msg.Packages)
		if n == 0 || msg.Packages[n-1].Name != l.Name {
			msg.Packages = append(msg.Packages, registry.NamesPackage{Name: l.Name, UpdatedAt: timestamp(l.ChangedAt)})
			newest = l.ChangedAt
			continue
		}
		if l.ChangedAt.After(newest) {
			newest = l.ChangedAt
			msg.Packages[n-1].UpdatedAt = timestamp(l.ChangedAt)
		}
	}
	return f.writeSigned(ctx, rq, w, pathNames, msg.Marshal())
}

// handleVersions is GET and HEAD of versions (R-HEX-012): the packages the caller may read with their releases in Elixir's order,
// the indexes of the retired ones and those of the releases an advisory affects (R-HEX-024).
func (f *Format) handleVersions(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	listed, err := f.listed(ctx, rq)
	if err != nil {
		return err
	}
	msg := registry.Versions{Repository: repoName}
	for _, l := range listed {
		n := len(msg.Packages)
		if n == 0 || msg.Packages[n-1].Name != l.Name {
			msg.Packages = append(msg.Packages, registry.VersionsPackage{Name: l.Name})
			n++
		}
		p := &msg.Packages[n-1]
		if l.Retired {
			p.Retired = append(p.Retired, int32(len(p.Versions))) //nolint:gosec // G115: a package's releases are rows of one name, far below 2^31
		}
		p.Versions = append(p.Versions, l.Version)
	}
	if err := f.withAdvisories(ctx, rq, &msg); err != nil {
		return err
	}
	return f.writeSigned(ctx, rq, w, pathVersions, msg.Marshal())
}

// listed are the releases of names and versions the caller may read and the request may see, by name and in Elixir's order.
func (f *Format) listed(ctx context.Context, rq *formats.Request) ([]rows.Listed, error) {
	if rq.RepoRef().Class == formats.Virtual {
		return f.virtualListed(ctx, rq)
	}
	all, err := readAccess(ctx, rq)
	if err != nil {
		return nil, err
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return nil, err
	}
	ls, err := st.Listed(ctx, rq.RepoRef().ID)
	if err != nil {
		return nil, err
	}
	rs := make([]release, len(ls))
	for i, l := range ls {
		rs[i] = release{name: l.Name, version: l.Version}
	}
	ok, err := readable(ctx, rq, rs, all)
	if err != nil {
		return nil, err
	}
	out := ls[:0]
	for i, l := range ls {
		if ok[i] {
			out = append(out, l)
		}
	}
	return out, nil
}

// handlePackage is GET and HEAD of packages/<name> (R-HEX-004, R-HEX-012): the releases of the name the caller may read, oldest first,
// with both checksums, the dependencies without a repository (Q-HEX-7), the retirement, the time of the publish and the advisories
// (R-HEX-024). A name without a release the caller may read is 404 (the anonymous caller of a private repository was challenged before).
func (f *Format) handlePackage(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	name := parsePath(rq.Path.Path).name
	target := formats.Target{Package: name, Path: rq.Path.Path, Actions: []formats.Action{formats.ActionRead}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return err
	}
	served, err := st.PackageReleases(ctx, rq.RepoRef().ID, name)
	if err != nil {
		return err
	}
	msg, err := f.visiblePackage(ctx, rq, name, served)
	if err != nil {
		return err
	}
	return f.writeSigned(ctx, rq, w, PackagePath(name), msg.Marshal())
}

// visiblePackage is the Package of the releases the caller may read, with the advisories that affect them (R-HEX-024), of every class; 404
// for none.
func (f *Format) visiblePackage(ctx context.Context, rq *formats.Request, name string, served []rows.Served) (registry.Package, error) {
	msg := registry.Package{Name: name, Repository: repoName}
	served, err := visible(ctx, rq, name, served, func(s rows.Served) string { return s.Version })
	if err != nil {
		return msg, err
	}
	for _, s := range served {
		msg.Releases = append(msg.Releases, releaseOf(s))
	}
	return msg, f.advise(ctx, rq, &msg)
}

// releaseOf is a release as Package writes it (R-HEX-004). An upstream's release may name no time and carry fields Quader does not know,
// which are written as they came (R-HEX-016).
func releaseOf(s rows.Served) registry.Release {
	r := registry.Release{
		Version: s.Version, InnerChecksum: s.InnerChecksum[:], OuterChecksum: s.OuterChecksum[:], Unknown: s.Unknown,
	}
	if s.PublishedAt.Unix() != 0 {
		r.PublishedAt = timestamp(s.PublishedAt)
	}
	for _, d := range s.Requirements {
		r.Dependencies = append(r.Dependencies, registry.Dependency{
			Package: d.Name, Requirement: d.Requirement, Optional: d.Optional, App: appOf(d), Unknown: d.Unknown,
		})
	}
	if s.Retired != nil {
		r.Retired = &registry.RetirementStatus{Reason: registry.RetirementReason(s.Retired.Reason), Message: clientMessage(s.Retired.Message)}
	}
	return r
}

// appOf is a dependency's app as Package writes it: only when it differs from the package's name.
func appOf(d rows.Requirement) string {
	if d.App == d.Name {
		return ""
	}
	return d.App
}

// timestamp is a time as the registry writes it.
func timestamp(t time.Time) *registry.Timestamp {
	return &registry.Timestamp{Seconds: t.Unix(), Nanos: int32(t.Nanosecond())} //nolint:gosec // G115: Nanosecond is below 10^9
}

// renderVersion is the version of how a registry file is built from its payload: the Signed message and its gzip. It is raised when
// that changes, so that an ETag never names the bytes of an older build (Q-HEX-117).
const renderVersion = 1

// writeSigned answers the payload signed with the repository's primary key as a registry file (R-HEX-004, R-HEX-012, Q-HEX-117). The
// file's bytes are a function of its input alone (the payload, the primary key's public part, renderVersion and the toolchain's gzip):
// the RSA signature is deterministic and the gzip carries no time and no name. So the ETag is the digest of that input, and a matching
// If-None-Match is 304 before anything is signed; the signed file is the replica's rendition under the same digest, signed once per
// input while the cache keeps it. A change of any row a caller sees, of an advisory or of the key is another input, and a caller's own
// view is in its payload, so no entry is ever another view's or out of date.
func (f *Format) writeSigned(ctx context.Context, rq *formats.Request, w http.ResponseWriter, what string, payload []byte) error {
	if int64(len(payload)) > maxRendered {
		return errs.E(errs.Internal, errs.CodeInternal, "The registry resource "+short(what)+" is larger than a client reads.",
			errs.WithBound(errs.BoundHexRegistryBytes, maxRendered, int64(len(payload))))
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return err
	}
	repo := rq.RepoRef()
	pem, err := st.PublicKey(ctx, repo.ID)
	if err != nil {
		return err
	}
	if len(pem) == 0 {
		return errNoSigningKey()
	}
	in := hex.EncodeToString(signedInput(payload, pem))
	etag := `"` + in + `"`
	if notModified(w, rq, etag) {
		return nil
	}
	// The input's digest beside the path is the whole key: it holds the payload, the key and renderVersion.
	key := formats.RenditionKey{Repo: repo, Variant: what + "@" + in, Encoding: "gzip", RenderVersion: renderVersion}
	file, err := rq.Host.Renditions().Load(ctx, key, func(ctx context.Context) ([]byte, error) {
		return signFile(ctx, st, repo.ID, pem, payload)
	})
	if err != nil {
		return err
	}
	return writeBody(w, rq, MediaTarball, file)
}

// signedInput is the digest of everything a registry file's bytes depend on (Q-HEX-117): renderVersion, the toolchain, whose compress/flate
// promises no output across releases, the primary key's PEM and the payload. Two replicas of one build give one input the same bytes.
func signedInput(payload, pem []byte) []byte {
	key := sha256.Sum256(pem)
	h := sha256.New()
	_, _ = io.WriteString(h, "hex-registry\x00"+strconv.Itoa(renderVersion)+"\x00"+runtime.Version()+"\x00")
	_, _ = h.Write(key[:])
	_, _ = h.Write(payload)
	return h.Sum(nil)
}

// signFile asks the data port to sign the payload with the repository's primary key, opened there for this one call (R-HEX-006,
// Q-ARCH-1503): the format never holds the key, and the cache holds the signed file. A key that is no longer the one the ETag named (a
// promotion between the two reads) signs nothing: the file would carry another key's signature under this input's ETag.
func signFile(ctx context.Context, st Store, repoID int64, pem, payload []byte) ([]byte, error) {
	sig, err := st.SignRegistry(ctx, repoID, pem, payload)
	switch {
	case errors.Is(err, rows.ErrNoSigningKey):
		return nil, errNoSigningKey()
	case errors.Is(err, rows.ErrSigningKeyChanged):
		return nil, errs.E(errs.Unavailable, errs.CodeUnavailable, "The repository's signing key changed while a registry resource was "+
			"signed; try again.", errs.WithRetryAfter(time.Second))
	case err != nil:
		return nil, err
	}
	return registry.File(payload, sig), nil
}

// errNoSigningKey is the answer of a repository without a primary key, which a restore can leave (R-REPO-080): 503 and no 404, which a client
// reads as a package the repository does not have.
func errNoSigningKey() error {
	return errs.E(errs.Unavailable, errs.CodeUnavailable, "The repository has no signing key in use, so it cannot sign its registry. Whoever "+
		"manages the repository reinstates its key or adds and promotes a new one in the repository's settings.")
}

// handlePublicKey is GET and HEAD of public_key (R-HEX-006, Q-HEX-10): the primary key's PEM to a caller who may read the repository.
func (f *Format) handlePublicKey(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	if _, err := readAccess(ctx, rq); err != nil {
		return err
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return err
	}
	pem, err := st.PublicKey(ctx, rq.RepoRef().ID)
	if err != nil {
		return err
	}
	if len(pem) == 0 {
		return errNoSigningKey()
	}
	return writeDoc(w, rq, mediaText, pem)
}

// writeDoc answers a document with its strong ETag, the SHA-256 of its bytes, and 304 to a matching If-None-Match.
func writeDoc(w http.ResponseWriter, rq *formats.Request, contentType string, body []byte) error {
	sum := sha256.Sum256(body)
	if notModified(w, rq, `"`+hex.EncodeToString(sum[:])+`"`) {
		return nil
	}
	return writeBody(w, rq, contentType, body)
}

// notModified sets the ETag and the caching of a document and answers 304 when If-None-Match names the ETag.
func notModified(w http.ResponseWriter, rq *formats.Request, etag string) bool {
	h := w.Header()
	h.Set("ETag", etag)
	h.Set("Cache-Control", docCacheControl)
	if !ifNoneMatch(rq.Header.Get("If-None-Match"), etag) {
		return false
	}
	w.WriteHeader(http.StatusNotModified)
	return true
}

// writeBody answers 200 with the body, without it to a HEAD.
func writeBody(w http.ResponseWriter, rq *formats.Request, contentType string, body []byte) error {
	h := w.Header()
	h.Set("Content-Type", contentType)
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	if rq.Method == http.MethodHead {
		return nil
	}
	_, err := w.Write(body)
	return err
}

// ifNoneMatch reports whether an If-None-Match header names the ETag, by the weak comparison of RFC 9110 section 13.1.2, or is "*".
func ifNoneMatch(header, etag string) bool {
	for _, c := range strings.Split(header, ",") {
		c = strings.TrimSpace(c)
		if c == "*" || strings.TrimPrefix(c, "W/") == etag {
			return true
		}
	}
	return false
}

package composer

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/composer/minify"
	"github.com/guided-traffic/quader/internal/formats/composer/rows"
	"github.com/guided-traffic/quader/internal/formats/composer/semver"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The documents of a repository (R-COMPOSER-002, R-COMPOSER-005): packages.json and the two documents of each package, rendered from the
// rows at the request. A package's document is rendered once per revision of its package, caller's view and address, and kept in the
// replica's rendition cache with its gzip form (Q-COMPOSER-3); its date is the stamp book's (Q-COMPOSER-4).

// mediaJSON is the media type of every document (R-COMPOSER-002).
const mediaJSON = "application/json"

// docCacheControl is the Cache-Control of every document: rendered from the rows at each request, so a client revalidates every time,
// which the date and the ETag make a 304.
const docCacheControl = "no-cache"

// renderVersion is the version of the rendering: a change of the bytes a document renders from the same rows raises it, so that no
// rendition of the previous rendering is served.
const renderVersion = 1

// maxDocumentBytes bounds a rendered document, which the rendition cache keeps whole: a package of 20,000 versions with entries as large
// as Packagist's largest fits many times (laravel/framework, 1,032,331 bytes minified, R-COMPOSER-005).
const maxDocumentBytes = 64 << 20

// MaxVersions is the most versions a package's document lists (R-COMPOSER-005): an upload of one more is refused.
const MaxVersions = 20_000

// The rendition cache's encodings of a document.
const (
	encodingIdentity = "identity"
	encodingGzip     = "gzip"
)

// minified marks a document whose list composer/metadata-minifier expands (Q-COMPOSER-3).
const minified = "composer/2.0"

// handleMetadata is GET and HEAD of `p2/<name>.json` and `p2/<name>~dev.json`, a package's documents (R-COMPOSER-005): the versions the
// caller may read of the stability asked, the newest first, minified. A name the repository holds answers both, an empty list where it
// holds no version of that stability; a name it does not hold, or of which the caller reads no version, answers 404 without a body
// (WriteError). A remote's are handleRemoteMetadata's, a virtual's handleVirtualMetadata's.
func (f *Format) handleMetadata(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	switch rq.Repo.Class {
	case formats.Remote:
		return f.handleRemoteMetadata(ctx, rq, w)
	case formats.Virtual:
		return f.handleVirtualMetadata(ctx, rq, w)
	}
	name, dev := rq.Params.Get(paramName), rq.Params.Get(paramDev) == "1"
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Package: name, Path: rq.Path.Path, Actions: []formats.Action{formats.ActionRead}}); err != nil {
		return err
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return err
	}
	repo := rq.RepoRef()
	vs, rev, err := rq.Host.Packages().Versions(ctx, repo, name)
	if err != nil {
		return err
	}
	kept, err := readable(ctx, rq, name, vs)
	if err != nil {
		return err
	}
	if len(kept) == 0 {
		return notFound("package " + name)
	}
	want := ofStability(kept, dev)
	variant := "tagged"
	if dev {
		variant = "dev"
	}
	if len(kept) < len(vs) {
		// The caller reads a part of the versions: the rendition of that part is its own.
		variant += "@" + digestOf(want)
	}
	base := rq.Host.Links(rq).Repository()
	key := formats.RenditionKey{
		Repo: repo, Package: name, RevSeq: rev, Variant: variant, Encoding: encodingIdentity, BaseURL: base,
		Endpoint: rq.Endpoint.Name, Exposure: rq.Endpoint.ExposureFingerprint, Settings: strconv.FormatInt(rq.Repo.Version, 10),
		RenderVersion: renderVersion,
	}
	body, err := rq.Host.Renditions().Load(ctx, key, func(ctx context.Context) ([]byte, error) {
		return renderDocument(ctx, st, repo.ID, name, want, base, f.limits())
	})
	if err != nil {
		return err
	}
	gz := key
	gz.Encoding = encodingGzip
	return f.writeDoc(ctx, w, rq, body, stampKey(rq, base, variant), &gz)
}

// ofStability lists the versions of vs one of a package's two documents lists (R-COMPOSER-005): the dev versions (dev-<branch>,
// <n>.x-dev) for the document ~dev, every other version for the document of the tagged versions.
func ofStability(vs []formats.VersionRow, dev bool) []string {
	var out []string
	for _, v := range vs {
		if (semver.ParseStability(v.Version) == semver.Dev) == dev {
			out = append(out, v.Version)
		}
	}
	return out
}

// digestOf names a list of versions in a rendition's key.
func digestOf(vs []string) string {
	h := sha256.New()
	for _, v := range vs {
		_, _ = h.Write([]byte(v))
		_, _ = h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}

// stampKey names a document in the stamp book (Q-COMPOSER-4): its repository and path, the endpoint and the view it is rendered for,
// the address it names, and the caller's part of the versions.
func stampKey(rq *formats.Request, base, variant string) string {
	return strings.Join([]string{
		strconv.FormatInt(rq.RepoRef().ID, 10), rq.Path.Path, rq.Endpoint.Name, rq.Endpoint.ExposureFingerprint, base, variant,
	}, "\x00")
}

// renderDocument renders a package's document of the versions want (R-COMPOSER-005): {"minified": "composer/2.0", "packages":
// {"<name>": [ … ]}}, the entries in the store's order, the newest first, each minified against the one before, and each with the
// package's abandoned mark while it stands (R-COMPOSER-012). The rows are read one at a time; the document is bounded by
// maxDocumentBytes.
func renderDocument(ctx context.Context, st Store, repoID int64, name string, want []string, repo string, lim untrusted.Limits) ([]byte, error) {
	quoted, err := json.Marshal(name)
	if err != nil {
		return nil, err
	}
	abandoned, err := abandonedMember(ctx, st, repoID, name)
	if err != nil {
		return nil, err
	}
	buf := append([]byte(`{"minified":"`+minified+`","packages":{`), quoted...)
	buf = append(buf, ":["...)
	if len(want) > 0 {
		wanted := make(map[string]bool, len(want))
		for _, v := range want {
			wanted[v] = true
		}
		var m minify.Minifier
		n := 0
		err := st.Entries(ctx, repoID, name, func(v *rows.Version) error {
			if !wanted[v.Version] {
				return nil
			}
			e, err := entryOf(v, repo, abandoned, lim)
			if err != nil {
				return err
			}
			if n > 0 {
				buf = append(buf, ',')
			}
			n++
			buf = m.Next(e).AppendJSON(buf)
			if len(buf) > maxDocumentBytes {
				return errs.E(errs.Internal, errs.CodeInternal, "The document of "+name+" is larger than the bound of a rendered document.")
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return append(buf, "]}}"...), nil
}

// abandonedMember is the value of the member abandoned of every entry of a package (R-COMPOSER-012): true, or the package to use instead
// as a string; nil for a package that is not abandoned.
func abandonedMember(ctx context.Context, st Store, repoID int64, name string) (json.RawMessage, error) {
	a, found, err := st.Abandoned(ctx, nil, repoID, name)
	switch {
	case err != nil || !found:
		return nil, err
	case a.Replacement == "":
		return json.RawMessage("true"), nil
	}
	return json.Marshal(a.Replacement)
}

// entryOf is a version's entry (R-COMPOSER-005, Q-COMPOSER-15): name, version and version_normalized, the members of composer.json the
// row keeps in their order, time where composer.json names none (the second the upload was stored), published-time, abandoned where the
// package is (R-COMPOSER-012) and the dist of R-COMPOSER-006.
func entryOf(v *rows.Version, repo string, abandoned json.RawMessage, lim untrusted.Limits) (minify.Entry, error) {
	members, err := minify.ParseEntry(v.Entry, lim)
	if err != nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "The stored entry of "+v.Name+" "+v.Version+" does not read.", errs.WithCause(err))
	}
	text := func(s string) json.RawMessage {
		b, _ := json.Marshal(s) // a string always marshals
		return b
	}
	published := text(timeText(v.PublishedAt))
	e := make(minify.Entry, 0, len(members)+6)
	e = append(e, minify.Member{Key: "name", Value: text(v.Name)}, minify.Member{Key: "version", Value: text(v.Version)},
		minify.Member{Key: "version_normalized", Value: text(v.Normalized)})
	e = append(e, members...)
	if _, ok := members.Get("time"); !ok {
		e = append(e, minify.Member{Key: "time", Value: published})
	}
	e = append(e, minify.Member{Key: "published-time", Value: published})
	if abandoned != nil {
		e = append(e, minify.Member{Key: "abandoned", Value: abandoned})
	}
	return append(e, minify.Member{Key: "dist", Value: localDist(repo, v.Name, v.Version, v.SHA1).json()}), nil
}

// timeText writes a time as Packagist writes time and published-time: RFC 3339 to the second, in UTC with the offset +00:00.
func timeText(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05+00:00") }

// writeDoc answers a GET or HEAD of a rendered document (R-COMPOSER-005): the date of its bytes, a weak ETag of them that both encodings
// share, 304 to a conditional request they meet (notModified), and the gzip form, from the rendition cache under gz, to a request that
// takes it. gz nil serves the identity alone.
func (f *Format) writeDoc(ctx context.Context, w http.ResponseWriter, rq *formats.Request, body []byte, stamp string, gz *formats.RenditionKey) error {
	sum := sha256.Sum256(body)
	etag := `W/"` + hex.EncodeToString(sum[:]) + `"`
	modified := f.stamps.date(stamp, sum, time.Now())
	h := w.Header()
	h.Set("ETag", etag)
	h.Set("Last-Modified", modified.Format(http.TimeFormat))
	h.Set("Cache-Control", docCacheControl)
	if gz != nil {
		h.Set("Vary", "Accept-Encoding")
	}
	if notModified(rq.Request, etag, modified) {
		w.WriteHeader(http.StatusNotModified)
		return nil
	}
	out := body
	if gz != nil && acceptsGzip(rq.Header.Get("Accept-Encoding")) {
		var err error
		if out, err = rq.Host.Renditions().Load(ctx, *gz, func(context.Context) ([]byte, error) { return gzipOf(body) }); err != nil {
			return err
		}
		h.Set("Content-Encoding", "gzip")
	}
	h.Set("Content-Type", mediaJSON)
	h.Set("Content-Length", strconv.Itoa(len(out)))
	w.WriteHeader(http.StatusOK)
	if rq.Method == http.MethodHead {
		return nil
	}
	_, err := w.Write(out)
	return err
}

// gzipOf compresses a document.
func gzipOf(b []byte) ([]byte, error) {
	var out bytes.Buffer
	zw := gzip.NewWriter(&out)
	if _, err := zw.Write(b); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

package maven

import (
	"context"
	"crypto/md5"  //nolint:gosec // Maven's checksum files (see documents.go)
	"crypto/sha1" //nolint:gosec // as above
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"hash"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/maven/archetypes"
	"github.com/guided-traffic/quader/internal/formats/maven/rows"
	"github.com/guided-traffic/quader/internal/formats/maven2/layout"
	"github.com/guided-traffic/quader/internal/formats/maven2/version"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/sidecar"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The archetype-catalog.xml at a repository's root (R-MVN-4900, Q-MVN-5720): the archetypes the caller can fetch from the repository it
// asked, computed at each read. An archetype is a version whose main JAR holds an archetype's descriptor, marked when the JAR is stored.
//
//	GET archetype-catalog.xml[.sha1] ─▶ the read of the repository ─▶ its entries, each filtered for the caller, as a stream
//	                                      ─▶ pass 1: digests and length ─▶ ETag? 304 ─▶ pass 2: the same bytes to the client
//
// No request holds a catalogue: a large repository's has megabytes.

const (
	// archetypePage is how many archetypes are read and decided at once.
	archetypePage = 512
	// archetypeBuffer is the longest catalogue pass 1 keeps, so that a small one is rendered once.
	archetypeBuffer = 256 << 10
	// archetypeCost is what a kept entry costs beside its text, an estimate from its size; archetypeStep how much is charged at a time.
	archetypeCost = 128
	archetypeStep = 64 << 10
)

// archetypesPath reads the catalogue's path and those of its checksum files; alg is "" for the catalogue itself.
func archetypesPath(p string) (alg sidecar.Algorithm, ok bool) {
	if p == archetypes.Name {
		return "", true
	}
	file, alg, ok := sidecar.Split(p)
	return alg, ok && file == archetypes.Name
}

// archetypesComputed is the refusal of an upload of the catalogue or of one of its checksum files (Q-MVN-5720).
func archetypesComputed() error {
	return errs.E(errs.Invalid, errs.CodeInvalidPath, "A repository's archetype-catalog.xml is computed from the archetypes it holds and "+
		"cannot be uploaded. Deploy the archetype; the catalogue then lists it.")
}

// archetypeSource hands the entries of a catalogue to emit, in the catalogue's order. It is read twice and gives the same entries while
// nothing it reads changes.
type archetypeSource func(ctx context.Context, emit func(archetypes.Entry) error) error

// handleArchetypes is GET and HEAD of archetype-catalog.xml and its checksum files (R-MVN-4900).
func (f *Format) handleArchetypes(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	alg, ok := archetypesPath(rq.Params.Get(paramPath))
	if !ok || rq.RepoRef().Class != formats.Local {
		return notFound()
	}
	if _, err := archetypeReader(ctx, rq); err != nil {
		return err
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return err
	}
	src := func(ctx context.Context, emit func(archetypes.Entry) error) error {
		return heldArchetypes(ctx, rq, st, emit)
	}
	r, err := renderArchetypes(ctx, src, alg)
	if err != nil {
		return err
	}
	if r.entries == 0 {
		return notFound()
	}
	return r.serve(ctx, rq, w, src)
}

// archetypeReader decides the read of the catalogue of a local or a remote repository (R-MVN-4900): all is true for a caller who reads every
// package. A caller whose read depends on the package passes too, since its grants name packages and no catalogue: its read is decided on
// the repository, where any grant of it holds (R-AUTHZ-005), and each entry on its own files. A caller who reads nothing gets the refusal
// of the catalogue's path. The catalogue draws on every package and so belongs to none (R-BAS-081).
func archetypeReader(ctx context.Context, rq *formats.Request) (all bool, err error) {
	scope, err := rq.Host.Resolver().ReadScope(ctx, rq, []qname.Repo{rq.Repo.Name})
	if err != nil {
		return false, err
	}
	target := formats.Target{Actions: []formats.Action{formats.ActionRead}}
	shape := scope.Shape(rq.Repo.Name)
	if shape != formats.ReadRows {
		target.Path = archetypes.Name
	}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return false, err
	}
	if shape == formats.ReadNone {
		return false, notFound()
	}
	return shape == formats.ReadAll, nil
}

// archetype is an entry with the files a client fetches of it.
type archetype struct {
	archetypes.Entry
	jar, pom string
}

func (a archetype) pkg() string { return a.GroupID + ":" + a.ArtifactID }

// readableArchetypes keeps the archetypes the request's view lets through (formats.DocumentView: an endpoint's exposure, the
// repository's delivery rules) and whose JAR and POM the caller may both read.
func readableArchetypes(ctx context.Context, rq *formats.Request, as []archetype) ([]archetype, error) {
	if view := formats.DocumentView(rq); view != nil {
		as = slices.DeleteFunc(as, func(a archetype) bool { return !view.Package(a.pkg()) || !view.Version(a.pkg(), a.Version) })
	}
	if len(as) == 0 {
		return nil, nil
	}
	paths := make([]string, 0, 2*len(as))
	for _, a := range as {
		paths = append(paths, a.jar, a.pom)
	}
	allowed, err := rq.Host.PathsAllowed(ctx, rq, formats.ActionRead, paths)
	if err != nil {
		return nil, err
	}
	out := as[:0]
	for i, a := range as {
		if allowed[2*i] && allowed[2*i+1] {
			out = append(out, a)
		}
	}
	return out, nil
}

// heldArchetypes hands the archetypes a repository holds that the caller may read to emit: by group and artifact, an artifact's versions
// newest first in the order of R-MVN-004, a snapshot version once whatever its builds.
func heldArchetypes(ctx context.Context, rq *formats.Request, st Store, emit func(archetypes.Entry) error) error {
	m := workmem.NewMeter(ctx, archetypeStep)
	defer m.Release()
	var artifact []archetypes.Entry
	var kept int64 // bytes charged for artifact and, up to a step, for those before it
	flush := func() error {
		slices.SortStableFunc(artifact, func(a, b archetypes.Entry) int { return version.Compare(b.Version, a.Version) })
		for _, e := range artifact {
			if err := emit(e); err != nil {
				return err
			}
		}
		artifact = artifact[:0]
		if kept > archetypeStep {
			m.Release()
			artifact, kept = nil, 0
		}
		return nil
	}
	var after rows.ArchetypeKey
	for {
		page, err := st.Archetypes(ctx, rq.RepoRef().ID, after, archetypePage)
		if err != nil {
			return err
		}
		as := make([]archetype, len(page))
		for i, r := range page {
			f := layout.File{
				Coordinates: layout.Coordinates{GroupID: r.GroupID, ArtifactID: r.ArtifactID, Version: r.Version},
				Build:       layout.Build{Time: r.BuildTime, Number: r.BuildNumber},
			}
			as[i] = archetype{jar: r.Path, pom: leadPOM(f), Entry: archetypes.Entry{
				GroupID: r.GroupID, ArtifactID: r.ArtifactID, Version: r.Version, Description: archetypeDescription(r.Description),
			}}
		}
		if as, err = readableArchetypes(ctx, rq, as); err != nil {
			return err
		}
		for _, a := range as {
			if n := len(artifact); n > 0 && (artifact[0].GroupID != a.GroupID || artifact[0].ArtifactID != a.ArtifactID) {
				if err := flush(); err != nil {
					return err
				}
			} else if n > 0 && artifact[n-1].Version == a.Version {
				continue // another build of the snapshot version: the page's order keeps a version's files together
			}
			cost := archetypeCost + int64(len(a.Description))
			if err := m.Add(cost); err != nil {
				return err
			}
			kept += cost
			artifact = append(artifact, a.Entry)
		}
		if len(page) < archetypePage {
			return flush()
		}
		after = page[len(page)-1].ArchetypeKey
	}
}

// archetypeDescription is a POM's or an upstream's description as an entry has it: on one line, "" for one a document does not take
// (documentText).
func archetypeDescription(s string) string {
	if s = strings.Join(strings.Fields(s), " "); documentText(s) {
		return s
	}
	return ""
}

// archetypeRendering is what pass 1 learned of a catalogue: its length and digest, the digest asked for, and its bytes while they are few.
type archetypeRendering struct {
	entries int
	alg     sidecar.Algorithm
	size    int64
	sum     []byte
	digest  []byte
	body    []byte
	small   bool
}

// renderArchetypes is pass 1: the catalogue of src into its digests. alg is the checksum file asked for, "" for none.
func renderArchetypes(ctx context.Context, src archetypeSource, alg sidecar.Algorithm) (*archetypeRendering, error) {
	r := &archetypeRendering{alg: alg, small: alg == ""}
	sum := sha256.New()
	named := archetypeHash(alg)
	n, err := writeArchetypes(ctx, src, io.MultiWriter(sum, named, writerFunc(func(p []byte) {
		r.size += int64(len(p))
		if r.small = r.small && r.size <= archetypeBuffer; r.small {
			r.body = append(r.body, p...)
		} else {
			r.body = nil
		}
	})))
	r.entries, r.sum, r.digest = n, sum.Sum(nil), named.Sum(nil)
	return r, err
}

func writeArchetypes(ctx context.Context, src archetypeSource, w io.Writer) (int, error) {
	out := archetypes.NewWriter(w)
	if err := src(ctx, out.Write); err != nil {
		return 0, err
	}
	return out.Entries, out.Close()
}

// archetypeHash is the hash of a checksum file; the catalogue's own, SHA-256, for none.
func archetypeHash(alg sidecar.Algorithm) hash.Hash {
	switch alg {
	case sidecar.SHA512:
		return sha512.New()
	case sidecar.SHA1:
		return sha1.New() //nolint:gosec // see the imports
	case sidecar.MD5:
		return md5.New() //nolint:gosec // see the imports
	}
	return sha256.New()
}

// serve answers the catalogue rendered, with the headers of every computed document (writeDocument), or the checksum file asked for. A
// catalogue too large to keep is rendered again as it is sent.
func (r *archetypeRendering) serve(ctx context.Context, rq *formats.Request, w http.ResponseWriter, src archetypeSource) error {
	if r.alg != "" {
		d := sidecar.Digests{}.With(r.alg, r.digest)
		writeDigest(rq, w, r.alg, formats.Digests{SHA256: d.SHA256, SHA512: d.SHA512, SHA1: d.SHA1, MD5: d.MD5})
		return nil
	}
	etag := `"` + hex.EncodeToString(r.sum) + `"`
	h := w.Header()
	h.Set("ETag", etag)
	h.Set("Cache-Control", documentCacheControl)
	if ifNoneMatch(rq.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return nil
	}
	h.Set("Content-Type", documentType)
	h.Set("Content-Length", strconv.FormatInt(r.size, 10))
	w.WriteHeader(http.StatusOK)
	switch {
	case rq.Method == http.MethodHead:
		return nil
	case r.small:
		_, err := w.Write(r.body)
		return err
	}
	s := &sameBytes{w: w, want: r, h: sha256.New()}
	if _, err := writeArchetypes(ctx, src, s); err != nil {
		return err
	}
	return s.close()
}

// sameBytes passes on pass 2 of a catalogue and keeps back its end until the whole is what pass 1 announced: an archetype stored or removed
// between the passes breaks the answer off, which a client sees and repeats, instead of ending it with bytes its ETag does not name.
type sameBytes struct {
	w    io.Writer
	want *archetypeRendering
	h    hash.Hash
	size int64
	buf  []byte
}

func (s *sameBytes) Write(p []byte) (int, error) {
	if s.size += int64(len(p)); s.size > s.want.size {
		return 0, archetypesChanged()
	}
	s.h.Write(p)
	s.buf = append(s.buf, p...)
	if s.size < s.want.size && len(s.buf) >= 64<<10 {
		if _, err := s.w.Write(s.buf); err != nil {
			return 0, err
		}
		s.buf = s.buf[:0]
	}
	return len(p), nil
}

func (s *sameBytes) close() error {
	if s.size != s.want.size || !slices.Equal(s.h.Sum(nil), s.want.sum) {
		return archetypesChanged()
	}
	_, err := s.w.Write(s.buf)
	return err
}

func archetypesChanged() error {
	return errs.E(errs.Unavailable, errs.CodeUnavailable, "The repository's archetypes changed while their catalogue was sent; try again.")
}

// writerFunc is a function that takes every byte it is given.
type writerFunc func(p []byte)

func (f writerFunc) Write(p []byte) (int, error) { f(p); return len(p), nil }

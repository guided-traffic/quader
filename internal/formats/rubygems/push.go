package rubygems

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemfile"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemver"
	"github.com/guided-traffic/quader/internal/formats/rubygems/names"
	"github.com/guided-traffic/quader/internal/formats/rubygems/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The bounds of a push's form (R-GEMS-009): the attestations as gem push --attestation sends them, and what a form may hold beside its
// parts.
const (
	maxBundles      = 16
	maxBundleBytes  = 64 << 10
	maxAttestations = maxBundles*maxBundleBytes + 64<<10
	maxPreamble     = 64 << 10
	maxOtherParts   = 1 << 20
)

// The parts of gem push's multipart form (R-GEMS-009).
const (
	partGem          = "gem"
	partAttestations = "attestations"
)

// mediaAttestations is the media type of the bundles a push keeps beside its .gem.
const mediaAttestations = "application/json"

// tombstoneKeeps is how long the tombstone of a deleted file holds its SHA-256 against other bytes (R-GEMS-010, Q-GEMS-8).
const tombstoneKeeps = 90 * 24 * time.Hour

// incoming is a .gem read, ready to be decided and committed.
type incoming struct {
	gem  gemfile.Gem
	spec gemfile.Spec
	// fold keeps one spelling per name (names.Fold); path is the .gem's, gems/<full>.gem.
	fold, path string
	// specJSON is the kept specification (R-GEMS-004).
	specJSON []byte
	sp       formats.Spooled
	// attestations are the Sigstore bundles of the push as one JSON array, nil for none (R-GEMS-009).
	attestations []byte
}

func (in *incoming) name() string    { return in.spec.Name }
func (in *incoming) version() string { return in.spec.Version.String() }

// label is the file's version and platform as rubygems.org names them in its answers: <version>[-<platform>].
func (in *incoming) label() string { return in.key().label() }

// sentence is the answer of a push, the one rubygems.org writes: "Successfully registered gem: <name> (<version>[-<platform>])".
func (in *incoming) sentence() string {
	return "Successfully registered gem: " + in.name() + " (" + in.label() + ")"
}

// handlePush is POST api/v1/gems (R-GEMS-009): the .gem as application/octet-stream, or the multipart form of gem push --attestation.
// 200 with the sentence gem push prints, for a stored file and for a repeat of the same bytes (R-GEMS-010); the file is in the index when
// the answer is sent.
func (f *Format) handlePush(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	rq, err := writeTarget(ctx, rq)
	if err != nil {
		return err
	}
	in, err := f.readPush(ctx, rq)
	if err != nil {
		return err
	}
	if _, err := f.publish(ctx, rq, in); err != nil {
		return err
	}
	body := in.sentence()
	h := w.Header()
	h.Set("Content-Type", mediaText)
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	_, err = io.WriteString(w, body)
	return err
}

// readPush spools the .gem of a push and reads it, with the attestations of a multipart form. Another content type is 415 (Q-GEMS-9).
func (f *Format) readPush(ctx context.Context, rq *formats.Request) (*incoming, error) {
	mt, params, err := mime.ParseMediaType(rq.Header.Get("Content-Type"))
	switch {
	case err == nil && mt == "application/octet-stream":
		sp, err := rq.Host.Ingest().Spool(ctx, rq, rq.Body, formats.IngestOptions{MediaType: mediaGem, Length: rq.ContentLength})
		if err != nil {
			return nil, ioError(err)
		}
		return f.read(ctx, sp)
	case err == nil && mt == "multipart/form-data":
		return f.readForm(ctx, rq, params["boundary"])
	}
	return nil, errs.E(errs.Unsupported, errs.CodeUnsupported,
		"A push sends the .gem as application/octet-stream, or a multipart/form-data form with the parts gem and attestations, as gem push does.")
}

// readForm reads the multipart form of gem push --attestation: the part gem spooled, the part attestations read and checked, any other
// part read past within a bound.
func (f *Format) readForm(ctx context.Context, rq *formats.Request, boundary string) (*incoming, error) {
	if boundary == "" {
		return nil, invalidPush("A multipart/form-data push names its boundary, as gem push sends it.")
	}
	body, err := rq.Host.Ingest().Bound(ctx, rq, rq.Body, rq.ContentLength)
	if err != nil {
		return nil, err
	}
	pre := &limited{r: body, left: maxPreamble}
	mr := multipart.NewReader(pre, boundary)
	var sp formats.Spooled
	var att []byte
	rest := int64(maxOtherParts)
	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, formError(ctx, err)
		}
		// The parts' own reads go through the parser, whose buffer has read ahead of the limit already; the limit is the preamble's.
		pre.left = -1
		switch part.FormName() {
		case partGem:
			if sp != nil {
				err = invalidPush("The push holds two parts gem; it pushes one .gem.")
				break
			}
			sp, err = rq.Host.Ingest().Spool(ctx, rq, part, formats.IngestOptions{MediaType: mediaGem, Length: -1})
		case partAttestations:
			if att != nil {
				err = invalidPush("The push holds two parts attestations; gem push sends one JSON array.")
				break
			}
			att, err = readAttestations(part)
		default:
			err = discard(part, &rest)
		}
		_ = part.Close()
		if err != nil {
			return nil, ioError(err)
		}
	}
	if sp == nil {
		return nil, invalidPush("The push holds no part gem with the .gem.")
	}
	in, err := f.read(ctx, sp)
	if err != nil {
		return nil, err
	}
	in.attestations = att
	return in, nil
}

// formError is the answer of a form the parser refuses: the end of the request passes through, anything else is the client's.
func formError(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ioError(ctx.Err())
	}
	if _, ok := errs.As(err); ok {
		return err
	}
	return invalidPush("The multipart/form-data push does not read: " + err.Error() + ".")
}

// readAttestations reads the part attestations (R-GEMS-009): a JSON array of at most 16 Sigstore bundles of at most 64 KiB each, each a
// JSON object with a Sigstore bundle's media type, its verification material and a DSSE envelope or a message signature. It returns the
// array as kept, compact, and nil for an empty one; anything else refuses the push with 422.
func readAttestations(r io.Reader) ([]byte, error) {
	raw, err := io.ReadAll(io.LimitReader(r, maxAttestations+1))
	switch {
	case err != nil:
		return nil, err
	case len(raw) > maxAttestations:
		return nil, invalidPush("The attestations of the push are larger than " + strconv.Itoa(maxAttestations>>10) + " KiB.")
	}
	var bundles []json.RawMessage
	if err := untrusted.UnmarshalJSON(raw, untrusted.Limits{}, &bundles); err != nil {
		return nil, invalidPush("The attestations of the push are no JSON array of Sigstore bundles: " + err.Error() + ".")
	}
	if len(bundles) > maxBundles {
		return nil, invalidPush("The push holds " + strconv.Itoa(len(bundles)) + " attestations; Quader keeps at most " +
			strconv.Itoa(maxBundles) + ".")
	}
	if len(bundles) == 0 {
		return nil, nil
	}
	for i, b := range bundles {
		if err := checkBundle(b); err != nil {
			return nil, invalidPush("Attestation " + strconv.Itoa(i+1) + " of the push is no Sigstore bundle: " + err.Error() + ".")
		}
	}
	return json.Marshal(bundles)
}

// sigstoreBundle is the frame of a Sigstore bundle a push's attestation must have (Sigstore's bundle specification, v0.1 to v0.3).
type sigstoreBundle struct {
	MediaType            string          `json:"mediaType"`
	VerificationMaterial json.RawMessage `json:"verificationMaterial"`
	DSSEEnvelope         json.RawMessage `json:"dsseEnvelope"`
	MessageSignature     json.RawMessage `json:"messageSignature"`
}

// bundleMediaPrefix starts the media type of every version of a Sigstore bundle.
const bundleMediaPrefix = "application/vnd.dev.sigstore.bundle"

// checkBundle holds a bundle to its frame and bound: what the signature check of package GEMS-5 reads of it.
func checkBundle(b json.RawMessage) error {
	if len(b) > maxBundleBytes {
		return errors.New("it is larger than 64 KiB")
	}
	var s sigstoreBundle
	if err := json.Unmarshal(b, &s); err != nil {
		return errors.New("it is no JSON object")
	}
	switch {
	case !strings.HasPrefix(s.MediaType, bundleMediaPrefix):
		return errors.New("its mediaType is not " + bundleMediaPrefix + "…")
	case !isObject(s.VerificationMaterial):
		return errors.New("it has no verificationMaterial")
	case !isObject(s.DSSEEnvelope) && !isObject(s.MessageSignature):
		return errors.New("it has neither a dsseEnvelope nor a messageSignature")
	}
	return nil
}

func isObject(m json.RawMessage) bool {
	m = bytes.TrimSpace(m)
	return len(m) > 1 && m[0] == '{'
}

// read reads a spooled .gem (R-GEMS-004): the file the push stores is named by its specification, whatever the client named it. A
// gem whose file name reads as another gem's is refused (names.ReadsBack).
func (f *Format) read(ctx context.Context, sp formats.Spooled) (*incoming, error) {
	r, err := sp.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()
	g, err := gemfile.Read(ctx, r, f.limits())
	if err != nil {
		return nil, ioError(err)
	}
	if err := names.ReadsBack(g.Spec.Full()); err != nil {
		return nil, err
	}
	specJSON, err := json.Marshal(g.Spec)
	if err != nil {
		return nil, err
	}
	return &incoming{gem: g, spec: g.Spec, fold: names.Fold(g.Spec.Name), path: names.GemPath(g.Spec.Full()), specJSON: specJSON, sp: sp}, nil
}

// publish checks and stores a read .gem (R-GEMS-009, R-GEMS-010), in the order of R-GEMS-009: deploy on the .gem's path (403); the name's
// spelling (409); the file once and the version's spelling (409, or a repeat of the same bytes); the claims and the shadowing check of
// the gem's first version (403); the commit, with the malware gate, of the .gem and the attestations kept beside it. What makes the
// commit safe runs again in OnCommit. created is false for a repeat.
func (f *Format) publish(ctx context.Context, rq *formats.Request, in *incoming) (created bool, err error) {
	st, err := hostPort(rq.Host)
	if err != nil {
		return false, err
	}
	target := formats.Target{Package: in.name(), Version: in.version(), Path: in.path, Actions: []formats.Action{formats.ActionDeploy}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return false, mayNotDeploy(err, rq.Repo.Name)
	}
	repo := rq.RepoRef()
	if repeat, _, err := admissible(ctx, st, nil, repo.ID, in.key(), time.Now()); err != nil || repeat {
		return false, err
	}
	live, _, err := rq.Host.Packages().Versions(ctx, repo, in.name())
	if err != nil {
		return false, err
	}
	if err := rq.Host.CheckOwnership(ctx, rq, target, formats.OwnershipWrite{Publish: true, FirstVersion: len(live) == 0}); err != nil {
		return false, err
	}
	shadow, skipped, err := shadowCheck(ctx, rq, in.name(), formats.OwnVersions(live))
	if err != nil {
		return false, err
	}
	c := formats.Commit{
		Path: formats.Path{Path: in.path}, MediaType: mediaGem,
		Payload:    &upload{in: in, shadowing: shadow, shadowSkipped: skipped, repoKey: rq.Repo.Name.String()},
		Inspection: &formats.Inspection{Package: in.name(), Version: in.version(), Properties: properties(in.spec)},
	}
	if in.attestations != nil {
		asp, err := rq.Host.Ingest().Spool(ctx, rq, bytes.NewReader(in.attestations),
			formats.IngestOptions{MediaType: mediaAttestations, Length: int64(len(in.attestations))})
		if err != nil {
			return false, ioError(err)
		}
		c.Companions = []formats.Companion{{
			Spooled: asp, Path: formats.Path{Path: in.path + attestationsSuffix}, MediaType: mediaAttestations, Payload: &kept{},
		}}
	}
	done, err := rq.Host.Ingest().Commit(ctx, rq, in.sp, c)
	if err != nil {
		// A file another push stored meanwhile is the rule of R-GEMS-010, not the 403 the item store gives a path that holds other
		// content; the same bytes are a repeat.
		repeat, _, terr := admissible(ctx, st, nil, repo.ID, in.key(), time.Now())
		switch {
		case terr != nil:
			return false, terr
		case repeat:
			return false, nil
		}
		return false, err
	}
	return !done.Identical, nil
}

// admissible applies R-GEMS-003 and R-GEMS-010 to a read .gem before a push stores it, as of now. A name the repository holds in another
// spelling is 409 rubygems_name_taken. Of the files of the same name, version and platform: a live one with the same bytes is a repeat;
// a live one with other bytes, one in the trash, and a tombstone younger than 90 days of other bytes are 409 rubygems_version_exists. A
// version the repository holds live or in the trash written otherwise but equal in RubyGems' order (1.0 beside 1.0.0) is 409 too.
// It returns the gem's files as read, for the commit.
func admissible(ctx context.Context, st Store, tx formats.Tx, repoID int64, k fileKey, now time.Time) (repeat bool, files []rows.File, err error) {
	g, found, err := st.Gem(ctx, tx, repoID, k.fold)
	switch {
	case err != nil:
		return false, nil, err
	case found && g.Name != k.name:
		return false, nil, nameTaken(k.name, g.Name)
	}
	if files, err = st.Files(ctx, tx, repoID, k.fold); err != nil {
		return false, nil, err
	}
	for _, f := range files {
		if f.Version == k.version() && f.Platform == k.platform {
			same := f.SHA256 == k.sha256
			switch {
			case f.State == rows.StateLive && same:
				return true, files, nil
			case f.State == rows.StateLive:
				return false, nil, versionExists(k.name, k.label())
			case f.State == rows.StateTrashed:
				return false, nil, versionTrashed(k.name, k.label())
			case !same && now.Sub(f.RemovedAt) < tombstoneKeeps:
				return false, nil, versionExists(k.name, k.label())
			}
			continue
		}
		if f.Version == k.version() || f.State == rows.StateDeleted {
			continue
		}
		if v, err := gemver.Parse(f.Version); err == nil && gemver.Equal(v, k.v) {
			return false, nil, versionEqual(k.name, k.version(), f.Version)
		}
	}
	return false, files, nil
}

// fileKey is what R-GEMS-010's checks know of a file: its gem's fold and spelling, its version, its platform and its SHA-256.
type fileKey struct {
	fold, name, platform string
	v                    gemver.Version
	sha256               [32]byte
}

func (k fileKey) version() string { return k.v.String() }

// label is the file's version and platform as rubygems.org names them in its answers: <version>[-<platform>].
func (k fileKey) label() string {
	return strings.TrimPrefix(names.Full{Name: k.name, Version: k.v, Platform: k.platform}.String(), k.name+"-")
}

// key is the file a push brings.
func (in *incoming) key() fileKey {
	return fileKey{fold: in.fold, name: in.name(), platform: in.spec.Platform, v: in.spec.Version, sha256: in.gem.SHA256}
}

// shadowCheck is the shadowing check of a gem's first version (R-REPO-048). It runs with no transaction open. skipped says that the
// repository held a live version, so nothing was asked: the commit must not find the push to be the first one then.
func shadowCheck(ctx context.Context, rq *formats.Request, name string, live int) (found shadowing, skipped bool, err error) {
	if live > 0 {
		return shadowing{}, true, nil
	}
	out, err := rq.Host.Resolver().ShadowCheck(ctx, rq, name)
	if err != nil {
		return shadowing{}, false, err
	}
	if !out.Proceed {
		if out.Refusal != nil {
			return shadowing{}, false, out.Refusal
		}
		return shadowing{}, false, errs.E(errs.Unavailable, errs.CodeShadowCheckUnavailable,
			"Whether the gem is served by a remote repository could not be determined; try again.", errs.WithRetryAfter(out.RetryAfter))
	}
	s := shadowing{undetermined: out.Undetermined}
	for _, x := range out.Shadowed {
		s.shadowed = append(s.shadowed, rows.ShadowPair{Virtual: x.Virtual, Remote: x.Remote})
	}
	return s, false, nil
}

// shadowing is what the shadowing check found of a first version, for the audit event of the commit.
type shadowing struct {
	undetermined bool
	shadowed     []rows.ShadowPair
}

// limited reads at most left bytes, the preamble of a form; a negative left reads without a bound.
type limited struct {
	r    io.Reader
	left int64
}

func (l *limited) Read(p []byte) (int, error) {
	if l.left >= 0 {
		if l.left == 0 {
			return 0, errors.New("the multipart preamble is too long")
		}
		if int64(len(p)) > l.left {
			p = p[:l.left]
		}
	}
	n, err := l.r.Read(p)
	if l.left >= 0 {
		l.left -= int64(n)
	}
	return n, err
}

// discard reads a part the push does not take past, within what the form may hold beside its parts.
func discard(part io.Reader, rest *int64) error {
	n, err := io.Copy(io.Discard, io.LimitReader(part, *rest+1))
	if *rest -= n; err == nil && *rest < 0 {
		err = errs.E(errs.TooLarge, errs.CodeTooLarge, "The parts of the push besides the .gem and its attestations are larger than 1 MiB.")
	}
	return err
}

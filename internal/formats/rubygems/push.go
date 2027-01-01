package rubygems

import (
	"bytes"
	"cmp"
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
	// fold keeps one spelling per name (names.Fold).
	fold string
	// full is the name the file is stored under (pushedName) and path its .gem's, gems/<full>.gem.
	full names.Full
	path string
	// specJSON is the kept specification (R-GEMS-004).
	specJSON []byte
	sp       formats.Spooled
	// attestations are the Sigstore bundles of the push as one JSON array, nil for none (R-GEMS-009).
	attestations []byte
}

func (in *incoming) name() string    { return in.spec.Name }
func (in *incoming) version() string { return in.spec.Version.String() }

// label is the file's version and the last part of its name as rubygems.org names them in its answers: <version>[-<last part>].
func (in *incoming) label() string { return in.key().label() }

// place names the file a push stores, given the files the repository holds of the gem.
func (in *incoming) place(held []rows.File) {
	in.full = pushedName(in.spec, in.gem.SHA256, held)
	in.path = names.GemPath(in.full)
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
	p, err := f.publish(ctx, rq, in, "")
	if err != nil {
		return err
	}
	// The sentence rubygems.org answers a push with, which gem push prints.
	body := "Successfully registered gem: " + in.name() + " (" + p.label + ")"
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
			return nil, formError(ctx, cmp.Or(pre.failed, err))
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
	in := &incoming{gem: g, spec: g.Spec, fold: names.Fold(g.Spec.Name), sp: sp}
	in.place(nil)
	if err := names.ReadsBack(in.full); err != nil {
		return nil, err
	}
	if in.specJSON, err = json.Marshal(g.Spec); err != nil {
		return nil, err
	}
	return in, nil
}

// publish checks and stores a read .gem (R-GEMS-009, R-GEMS-010), in the order of R-GEMS-009: deploy on the .gem's path (403); the name's
// spelling (409); the file once and the version's spelling (409, or a repeat of the same bytes); the claims and the shadowing check of
// the gem's first version (403); the commit, with the malware gate, of the .gem and the attestations kept beside it. What makes the
// commit safe runs again in OnCommit. at is the path a deploy names, "" for a push: after the authorization it must be the .gem's own
// (422, deployPath).
func (f *Format) publish(ctx context.Context, rq *formats.Request, in *incoming, at string) (published, error) {
	st, err := hostPort(rq.Host)
	if err != nil {
		return published{}, err
	}
	repo := rq.RepoRef()
	if names.Address(in.full.Platform) {
		held, err := st.Files(ctx, nil, repo.ID, in.fold)
		if err != nil {
			return published{}, err
		}
		in.place(held)
	}
	target := formats.Target{Package: in.name(), Version: in.version(), Path: in.path, Actions: []formats.Action{formats.ActionDeploy}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return published{}, mayNotDeploy(err, rq.Repo.Name)
	}
	if at != "" && at != in.path {
		return published{}, deployPath("The .gem of "+in.name()+" ("+in.label()+") belongs at "+in.path+"; deploy it there.", in.path)
	}
	switch repeat, _, err := admissible(ctx, st, nil, repo.ID, in.key(), time.Now()); {
	case err != nil:
		return published{}, err
	case repeat != nil:
		return heldAs(*repeat), nil
	}
	live, _, err := rq.Host.Packages().Versions(ctx, repo, in.name())
	if err != nil {
		return published{}, err
	}
	if err := rq.Host.CheckOwnership(ctx, rq, target, formats.OwnershipWrite{Publish: true, FirstVersion: len(live) == 0}); err != nil {
		return published{}, err
	}
	shadow, skipped, err := shadowCheck(ctx, rq, in.name(), formats.OwnVersions(live))
	if err != nil {
		return published{}, err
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
			return published{}, ioError(err)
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
			return published{}, terr
		case repeat != nil:
			return heldAs(*repeat), nil
		}
		return published{}, err
	}
	return published{label: in.label(), path: in.path, created: !done.Identical}, nil
}

// published is the file a push ended with: the one it stored, or, for a repeat, the one the repository holds with the same bytes.
type published struct {
	label, path string
	created     bool
}

// heldAs is the answer of a repeat: the held file under the name it has.
func heldAs(f rows.File) published {
	return published{label: labelOf(f.Version, f.Platform), path: gemPathOf(f)}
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
	// failed is what the reads below ended with, unless that is the end of the body: the parser drops it where it falls into a part's
	// header and calls the header malformed.
	failed error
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
	if err != nil && !errors.Is(err, io.EOF) {
		l.failed = err
	}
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

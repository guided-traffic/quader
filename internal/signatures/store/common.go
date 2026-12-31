package store

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/signatures/anchors"
)

// The actors of the events the store records on behalf of the job, the task and quader migrate (R-SIG-039).
const (
	actorSignatures    = "signatures"
	actorConfiguration = "configuration"
)

// SystemActor is the actor of the job's and the task's events (system:signatures).
func SystemActor() audit.Actor { return audit.Actor{Kind: "system", Name: actorSignatures} }

// ConfigurationActor is the actor of the anchors of the Helm values (system:configuration).
func ConfigurationActor() audit.Actor { return audit.Actor{Kind: "system", Name: actorConfiguration} }

// uuidText is the form of a principal's or a project's ID the statements take; anything else is none.
var uuidText = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// principalOf is the actor's principal as created_by and updated_by keep it: "" for an actor that is no principal (the release, the
// configuration, the job).
func principalOf(a audit.Actor) string {
	if uuidText.MatchString(a.ID) {
		return a.ID
	}
	return ""
}

// details renders an event's details.
func details(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		return json.RawMessage(`{}`)
	}
	return b
}

func hexOf(b []byte) string { return hex.EncodeToString(b) }

func idText(id int64) string { return strconv.FormatInt(id, 10) }

// changed raises the anchor epoch, announces the change area signature_anchors and wakes the trust job, all in tx (R-SIG-012,
// R-SIG-041). It answers the raised epoch.
func (s *Store) changed(ctx context.Context, qs *q.Queries, tx meta.Tx) (int64, error) {
	epoch, err := qs.SignatureRaiseEpoch(ctx)
	if err != nil {
		return 0, fmt.Errorf("raise the anchor epoch: %w", err)
	}
	if s.o.Changes != nil {
		if err := s.o.Changes.Notify(tx, cluster.AreaSignatureAnchors, 1, map[string]int64{"epoch": epoch}); err != nil {
			return 0, fmt.Errorf("announce the change of anchors: %w", err)
		}
	}
	if s.o.WakeTrust != nil {
		if err := s.o.WakeTrust(ctx, tx); err != nil {
			return 0, fmt.Errorf("wake the trust job: %w", err)
		}
	}
	return epoch, nil
}

// fieldErrors is a list of refusals of a request's members, answered as one Invalid error (validation_failed, R-SIG-015).
type fieldErrors []errs.FieldError

func (f *fieldErrors) add(e errs.FieldError) {
	*f = append(*f, e)
}

func (f fieldErrors) err() error {
	if len(f) == 0 {
		return nil
	}
	detail := "1 field is invalid."
	if len(f) > 1 {
		detail = strconv.Itoa(len(f)) + " fields are invalid."
	}
	return errs.E(errs.Invalid, errs.CodeValidation, detail, errs.WithFields(f...))
}

// chars is the length of a text as PostgreSQL's length() counts it.
func chars(s string) int { return utf8.RuneCountInString(s) }

// anchorKey is the pattern of an anchor's key (R-SIG-015).
var anchorKey = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// The bounds of an anchor's and a block's texts (R-SIG-015, R-SIG-020).
const (
	maxKey        = 64
	maxTitle      = 128
	maxNote       = 1000
	maxMaterial   = 1 << 20
	maxBlockValue = 1024
	maxIssuer     = 512
	maxReason     = 1000
	// maxProjectAnchors is the most trust anchors a project holds, switched off or on (R-SIG-019).
	maxProjectAnchors = 32
	// maxHolderNames is the most repositories the event signature.invalid lists (R-SIG-039).
	maxHolderNames = 100
	// maxFilesPerFinding is the most files a finding lists.
	maxFilesPerFinding = 20
)

// checkAnchorTexts refuses a key, a title or a note out of its bounds, and a title or a note that holds U+0000, which a text of the
// database does not take: the body of a request is refused for it before it comes here (Q-API-640), a declaration of the Helm values is not.
func checkAnchorTexts(fe *fieldErrors, key, title, note *string) {
	switch {
	case key == nil:
	case *key == "":
		fe.add(errs.Required("/key", "The key is 1 to 64 lower-case letters and digits in groups joined by single hyphens."))
	case len(*key) > maxKey:
		fe.add(errs.AtMost("/key", maxKey, errs.UnitCharacters))
	case !anchorKey.MatchString(*key):
		fe.add(errs.InvalidValue("/key", errs.ReasonKey, "The key is lower-case letters and digits in groups joined by single hyphens."))
	}
	switch {
	case title == nil:
	case strings.TrimSpace(*title) == "":
		fe.add(errs.Required("/title", "The title is 1 to 128 characters."))
	case strings.ContainsRune(*title, 0):
		fe.add(errs.InvalidValue("/title", errs.ReasonPlainText, "The title holds the character U+0000."))
	case chars(*title) > maxTitle:
		fe.add(errs.AtMost("/title", maxTitle, errs.UnitCharacters))
	}
	switch {
	case note == nil:
	case strings.ContainsRune(*note, 0):
		fe.add(errs.InvalidValue("/note", errs.ReasonPlainText, "The note holds the character U+0000."))
	case chars(*note) > maxNote:
		fe.add(errs.AtMost("/note", maxNote, errs.UnitCharacters))
	}
}

// decodeMaterial reads an anchor's material as the API and the configuration carry it: the JSON of anchors.Material, nothing else.
func decodeMaterial(raw json.RawMessage) (anchors.Material, *errs.FieldError) {
	var m anchors.Material
	if len(raw) > maxMaterial {
		f := errs.AtMost("", maxMaterial, errs.UnitBytes)
		return m, &f
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&m); err != nil {
		f := errs.InvalidValue("", errs.ReasonSyntax, "The material does not read: "+err.Error())
		return m, &f
	}
	return m, nil
}

// validateMaterial applies the checks on save (anchors.Validate) and answers the refusal at the member it names.
func (s *Store) validateMaterial(fe *fieldErrors, kind string, m anchors.Material) *anchors.Parsed {
	p, err := anchors.Validate(kind, m, s.o.Now())
	if err == nil {
		return p
	}
	if inv, ok := anchors.AsInvalid(err); ok {
		fe.add(inv.Field)
		return nil
	}
	fe.add(errs.InvalidValue("", errs.ReasonSyntax, err.Error()))
	return nil
}

// agreesWithPublicRoot applies the check on save that needs the public root in use (anchors.AgreesWithPublicRoot): the stored refresh or
// the release's own trusted root, as the scopes read it. Material without an own trust root reads nothing.
func agreesWithPublicRoot(ctx context.Context, qs *q.Queries, kind string, material json.RawMessage) error {
	m := storedMaterial(material)
	if m.Sigstore == nil || m.Sigstore.TrustRoot != anchors.TrustRootOwn {
		return nil
	}
	have, err := trustRoots(ctx, qs)
	if err != nil {
		return err
	}
	docs, _ := documentsInUse(have)
	return anchors.AgreesWithPublicRoot(kind, m, docs.TrustedRoot)
}

// asField answers a refusal of material (*anchors.Invalid) as the refusal of the request's member, any other error as it is.
func asField(err error) error {
	if inv, ok := anchors.AsInvalid(err); ok {
		return fieldErrors{inv.Field}.err()
	}
	return err
}

// encodeMaterial is the stored form of material: the JSON of anchors.Material, so that a comparison of two is a comparison of bytes.
func encodeMaterial(m anchors.Material) (json.RawMessage, error) {
	b, err := json.Marshal(m)
	if err != nil {
		return nil, fmt.Errorf("encode the material: %w", err)
	}
	return b, nil
}

// savedMaterial is the stored form of material that passed the checks on save, or its refusal at the kind's member when a change of the
// anchor could not be journaled ([entryFits]).
func savedMaterial(fe *fieldErrors, key, kind string, m anchors.Material) (json.RawMessage, error) {
	raw, err := encodeMaterial(m)
	if err != nil {
		return nil, err
	}
	if f := entryFits(key, kind, raw); f != nil {
		fe.add(*f)
		return nil, nil
	}
	return raw, nil
}

// storedMaterial reads stored material; what does not read is empty material, which parses as nothing.
func storedMaterial(raw json.RawMessage) anchors.Material {
	var m anchors.Material
	_ = json.Unmarshal(raw, &m) //nolint:errcheck // stored by this store; a row written around it is empty material
	return m
}

// fingerprintsOf is what an anchor shows of its material (R-SIG-015): empty for material that does not parse any more.
func fingerprintsOf(kind string, m anchors.Material) []anchors.Fingerprint {
	p, err := anchors.Parse(kind, m)
	if err != nil || p == nil {
		return []anchors.Fingerprint{}
	}
	if p.Describes == nil {
		return []anchors.Fingerprint{}
	}
	return p.Describes
}

// fingerprintValues are the values of fingerprints with their kinds.
func fingerprintValues(fps []anchors.Fingerprint) []string {
	out := make([]string, 0, len(fps))
	for _, f := range fps {
		out = append(out, f.Kind+":"+f.Value)
	}
	return out
}

// int64Array renders an anchor set as the text of a bigint array, as SignatureTrustUpsert takes it.
func int64Array(ids []int64) string {
	var b strings.Builder
	b.WriteByte('{')
	for i, id := range ids {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(strconv.FormatInt(id, 10))
	}
	b.WriteByte('}')
	return b.String()
}

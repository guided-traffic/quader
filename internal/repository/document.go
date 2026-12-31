package repository

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/qname"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/signatures/gateset"
	"github.com/guided-traffic/quader/internal/vuln"
)

// Hide-existence values of the document (R-AUTHZ-017).
const (
	HideInherit = "inherit"
	HideTrue    = "true"
	HideFalse   = "false"
)

// Limits of the free-text members (R-REPO-004), in characters.
const (
	MaxDescription = 2000
	MaxAdminNotes  = 8000
)

// Settings are the members of the configuration document that the database keeps
// in repositories.config: everything but the identity (key, class, format) and the
// derived layout. A member that does not apply to the class or format is absent
// (R-REPO-010).
type Settings struct {
	Description     string   `json:"description"`
	AdminNotes      string   `json:"adminNotes"`
	IncludePatterns []string `json:"includePatterns"`
	ExcludePatterns []string `json:"excludePatterns"`
	Disabled        bool     `json:"disabled"`
	// PriorityMember applies to local and remote repositories of a format with
	// priority members (R-REPO-022); absent otherwise.
	PriorityMember bool `json:"priorityMember,omitempty"`
	// HideExistence is "inherit", "true" or "false".
	HideExistence string `json:"hideExistence"`
	// Unlisted keeps the files of a repository of an unlistable format (catalog.Facts.Unlistable, the generic format) from whoever
	// reads it only by its visibility level: such a reader fetches a file by its exact path and lists nothing (formats/generic.md
	// R-GENERIC-018). It applies to the levels internal and public; on a private repository nobody reads by a level, so it changes
	// nothing until the level opens again. Absent is false; true on any other format answers 422 not_applicable.
	Unlisted bool           `json:"unlisted,omitempty"`
	Local    *LocalSettings `json:"local,omitempty"`
	// Remote and Virtual are the class sections of R-REPO-024 and R-REPO-017. The
	// remote section is validated and rewritten in its canonical form by
	// validateRemote (remote.go). The members, deploy target and pin rules of the
	// virtual section are rows, not part of repositories.config (Q-REPO-104,
	// virtual.go).
	Remote  json.RawMessage  `json:"remote,omitempty"`
	Virtual *VirtualSettings `json:"virtual,omitempty"`
	// Storage is the member owned by storage.md: a closed object of maxUploadSize (R-STOR-004) and downloadLinks, the
	// repository's opt-out of the signed links of the object store (R-STOR-014, storage.go). The model keeps it as JSON.
	Storage json.RawMessage `json:"storage,omitempty"`
	// NPM is the settings member of the npm format, named after the format
	// (R-REPO-004). It is validated against the format's settings schema
	// (catalog.Entry.ValidateSettings) and stored in its canonical form; the format
	// reads it from the stored document. A format with settings adds its member here
	// and to [formatMembers]; formats.Validate refuses a format that declares a schema
	// and has no member.
	NPM json.RawMessage `json:"npm,omitempty"`
	// NuGet is the settings member of the NuGet format (R-NUGET-007, R-NUGET-014), under
	// the same rules as NPM.
	NuGet json.RawMessage `json:"nuget,omitempty"`
	// OCI is the settings member of the OCI format (R-OCI-026), under the same rules as NPM.
	OCI json.RawMessage `json:"oci,omitempty"`
	// Deb is the settings member of the Debian (APT) format (R-DEB-008, R-DEB-024), under the same rules as NPM.
	Deb json.RawMessage `json:"deb,omitempty"`
	// Ansible is the settings member of the Ansible Galaxy format (R-ANS-019), under the same rules as NPM.
	Ansible json.RawMessage `json:"ansible,omitempty"`
	// HuggingFace is the settings member of the Hugging Face format (R-HF-012), under the same rules as NPM.
	HuggingFace json.RawMessage `json:"huggingface,omitempty"`
	// Maven is the settings member of the Maven format (R-MVN-005), under the same rules as NPM.
	Maven json.RawMessage `json:"maven,omitempty"`
	// Go is the settings member of the Go format (R-GO-012), under the same rules as NPM.
	Go json.RawMessage `json:"go,omitempty"`
	// Generic is the settings member of the generic format (formats/generic.md R-GENERIC-012), under the same rules as NPM.
	Generic json.RawMessage `json:"generic,omitempty"`
	// RPM is the settings member of the RPM format (formats/rpm.md R-RPM-002, R-RPM-017, R-RPM-019), under the same rules as NPM.
	RPM json.RawMessage `json:"rpm,omitempty"`
	// APK is the settings member of the apk format (formats/alpine.md R-APK-016, R-APK-017), under the same rules as NPM.
	APK json.RawMessage `json:"apk,omitempty"`
	// Composer is the settings member of the Composer format (formats/composer.md R-COMPOSER-021), under the same rules as NPM.
	Composer json.RawMessage `json:"composer,omitempty"`
	// VSX is the settings member of the VS Code extensions format (formats/vsx.md R-VSX-022), under the same rules as NPM.
	VSX json.RawMessage `json:"vsx,omitempty"`
	// Hex is the settings member of the Hex format (formats/hex.md R-HEX-016), under the same rules as NPM.
	Hex json.RawMessage `json:"hex,omitempty"`
	// Vulnerabilities is the member owned by vulnerability-scanning.md (R-VULN-002): local and remote repositories of a
	// format with the vulnerability adapter. It is absent until set, and an absent member means the defaults of
	// [vuln.DefaultSettings]; a member set with a few fields takes the defaults of the others (Q-VULN-26). Virtual
	// repositories and formats without the adapter answer not_applicable for it.
	Vulnerabilities *vuln.Settings `json:"vulnerabilities,omitempty"`
	// Malware is the member owned by malware-scanning.md (R-MAL-020): on every class of every format, it only adds strictness to
	// the installation's switch. It is absent until set, and an absent member is the default (onlyChecked false).
	Malware *MalwareSettings `json:"malware,omitempty"`
	// Signatures is the member owned by signatures.md (R-SIG-026, R-SIG-040): on a remote repository, fetch switches the background fetch
	// of the upstream's signatures; an absent member, or one without fetch, is the default (on). The job signature-fetch reads it from the
	// stored document.
	Signatures *SignatureSettings `json:"signatures,omitempty"`

	// replaced are the stored credentials an update replaced or removed, with the time of the write (remoteUpdated); recordUpdate
	// journals them (tightened.go).
	replaced map[string]time.Time

	// pending are the secret fields of the validated document that still have to
	// be written to repository_secrets. They carry the plaintext of a request, so
	// they stay out of the JSON form (validateRemote, Service.writeSecrets).
	pending []pendingSecret
	// probeOnly marks the document of an unsaved upstream test (UpstreamTestUnsaved): a format's rule that only a saved repository
	// needs (apk's required upstream keys, a key of an RPM or Debian remote that has not expired) leaves it to the test's stages to say what is missing.
	probeOnly bool
	// keysStand marks an update that leaves deb.upstreamKeys and rpm.upstreamKeys, and acceptExpiredKeys beside them, as they are stored (sameArchiveKeys): they were checked
	// when they were saved and are not checked again (Q-RPM-1870).
	keysStand bool
	// creating marks the document of a create, whose remote.delivery may name the sections its rules allow (remoteResolver.allowSections);
	// sections are those it stores as rules.
	creating bool
	sections []string
	// keptVersions are, on an update, the versions of the stored secret values by field: a value the document keeps ({"set": true})
	// keeps its version (R-REPO-033).
	keptVersions map[string]int64
}

// MalwareSettings is the member `malware` of a document (R-MAL-020): onlyChecked serves only checked artifacts from the
// repository, and through every virtual repository that lists it, also while the installation's switch is off.
type MalwareSettings struct {
	OnlyChecked bool `json:"onlyChecked"`
}

// SignatureSettings is the member `signatures` of a document (R-SIG-040, R-SIG-061): fetch, on a remote repository, lets the background
// fetch ask the upstream for the signatures of what the remote stored (R-SIG-026); false is for an upstream whose rate limits are tight.
// onlyVerified switches the repository's gate on (stage 3): only artifacts with a verified signature are served from it, and anchors,
// empty for any anchor of the repository's scope, names the anchors it accepts as "<scope>/<key>". Debian takes neither (Q-SIG-80).
type SignatureSettings struct {
	Fetch        *bool    `json:"fetch,omitempty"`
	OnlyVerified *bool    `json:"onlyVerified,omitempty"`
	Anchors      []string `json:"anchors,omitempty"`
}

// signatureGateOf is the effective gate of the member: an absent member, or one without onlyVerified, is off.
func signatureGateOf(m *SignatureSettings) gateset.Setting {
	if m == nil {
		return gateset.Setting{}
	}
	return gateset.Setting{OnlyVerified: m.OnlyVerified != nil && *m.OnlyVerified, Anchors: slices.Clone(m.Anchors)}
}

// malwareOnlyChecked is the effective value of the member: an absent member is false.
func malwareOnlyChecked(m *MalwareSettings) bool { return m != nil && m.OnlyChecked }

// LocalSettings is the `local` section of a document. Which members apply
// depends on the format (R-REPO-004, R-GENERIC-008): none of them applies to a
// format without package names.
type LocalSettings struct {
	PackageOwnership *string `json:"packageOwnership,omitempty"`
	OwnershipDomain  *string `json:"ownershipDomain,omitempty"`
	AutoClaim        *bool   `json:"autoClaim,omitempty"`
}

// Document is the configuration document of a repository (R-REPO-004): the body
// of a create, the response of a read and the object of configuration as code.
type Document struct {
	// Project is the key of the repository's project: read-only, set by the
	// address of the create and changed only by a move (R-REPO-001, R-REPO-009,
	// R-REPO-060). A request that names another project is refused as immutable.
	Project string `json:"project,omitempty"`
	Key     string `json:"key"`
	Class   Class  `json:"class"`
	Format  string `json:"format"`
	// Layout is read-only and equals the format's layout (R-REPO-006).
	Layout string `json:"layout,omitempty"`
	// Visibility holds the visibility levels of the repository's artifacts and wiki (R-AUTHZ-033, R-AUTHZ-034). They are
	// columns of the repository row, not part of repositories.config: the database holds their order and their bound by the
	// project's level.
	Visibility Visibility `json:"visibility"`
	// Bastions are the Bastions that distribute the repository (bastion.md R-BAS-134, Q-REPO-491): rows of repository_bastion, not
	// part of repositories.config (bastions.go).
	Bastions []BastionRef `json:"bastions"`
	Settings
}

// MarshalJSON renders the document. A remote repository's reads back without includePatterns and excludePatterns: a remote has none
// (remote-curation.md R-CUR-002); the shallower members shadow those of the embedded settings and are omitted.
func (d Document) MarshalJSON() ([]byte, error) {
	type plain Document
	d.Bastions = orNone(d.Bastions)
	if d.Class != Remote {
		return json.Marshal(plain(d))
	}
	return json.Marshal(struct {
		plain
		IncludePatterns *[]string `json:"includePatterns,omitempty"`
		ExcludePatterns *[]string `json:"excludePatterns,omitempty"`
	}{plain: plain(d)})
}

// Visibility is the `visibility` member of the repository document (R-REPO-004): the level of the artifacts and the level of
// the wiki, each one of private, internal and public. The wiki is never more open than the artifacts, and the artifacts never
// more open than the project (R-AUTHZ-033 rule 2).
type Visibility struct {
	Artifacts string `json:"artifacts"`
	Wiki      string `json:"wiki"`
}

// The levels as the document and the database spell them.
const (
	LevelPrivate  = "private"
	LevelInternal = "internal"
	LevelPublic   = "public"
)

// Warning is a finding that does not block a save (R-REPO-008). Its Code is one of WarningCodes; the screen says a warning per
// code in its own language and never shows Detail, the English sentence for a reader of the API (R-UI-214).
type Warning struct {
	Code    string `json:"code"`
	Pointer string `json:"pointer,omitempty"`
	Detail  string `json:"detail"`
}

// WarningCodes lists the codes a Warning carries, the closed list of the API's RepositoryWarning.code.
func WarningCodes() []string {
	return []string{
		WarningMemberInactive, warningNoMembers, warningUnprotected, warningUnscopedOnly, codeClaimOverlaps,
		warningDebUpstreamUnverified, warningRPMExpiredKeysAccepted, warningDebExpiredKeysAccepted, WarnPlainHTTPUpstream, WarnSourceNetworkSingle, WarnUnusedRetention, WarnMirrorUnbounded,
		WarningPublicPopulatesRemote, WarningPublicNotAllowedLowered,
	}
}

// ConsumerView is what a caller who may read a repository but not its
// configuration sees (R-REPO-010): no notes, patterns, upstream settings or
// members.
type ConsumerView struct {
	Key         string `json:"key"`
	Project     string `json:"project"`
	Class       Class  `json:"class"`
	Format      string `json:"format"`
	Description string `json:"description"`
	Layout      string `json:"layout"`
	// Visibility is shown in the reduced view as well, so that every reader sees how open a repository is (R-API-057).
	Visibility Visibility `json:"visibility"`
	// Bastions are shown in the reduced view as well: every reader sees whether and through which Bastions the repository is
	// distributed beside its level (bastion.md R-BAS-134).
	Bastions  []BastionRef `json:"bastions"`
	Addresses []string     `json:"addresses"`
	// Disabled is shown in the reduced view as well: a disabled repository answers no client, so no reader's screen offers a
	// client setup, an address or a download of it (R-REPO-010).
	Disabled bool `json:"disabled"`
	// SignatureGate is shown in the reduced view as well: every reader's client setup says that the repository serves only artifacts
	// with a verified signature, without the anchors it accepts (signatures.md R-SIG-074, Q-SIG-228).
	SignatureGate bool `json:"signatureGate"`
	// Unlisted is shown in the reduced view as well: a reader whose listing is refused learns why the repository lists nothing to
	// it, and that a file opens by its address (formats/generic.md R-GENERIC-018). It names no file.
	Unlisted bool `json:"unlisted"`
	// PackageOwnership is local.packageOwnership of a local repository of a format with package names, "enforce" or "off", and empty
	// (absent) for every other repository: it decides whether a reservation of the repository's names applies, so that a holder of
	// manage who reads only this view is offered a reservation only where it does (R-AUTHZ-018, Q-API-572).
	PackageOwnership string `json:"packageOwnership,omitempty"`
}

// WithoutAdminNotes returns the document as a caller without
// repositories:read-config sees the shared members (R-REPO-004: the notes are for
// holders of that capability).
func (d Document) WithoutAdminNotes() Document {
	d.AdminNotes = ""
	return d
}

// ConsumerView renders the consumer view. protocolBase is the format's
// ProtocolBasePath template ("/files/{project}/{key}/") and name the repository's; the raw file address is always
// listed (R-REPO-002).
func (d Document) ConsumerView(protocolBase string, name qname.Repo) ConsumerView {
	v := ConsumerView{
		Project: name.Project, Key: d.Key, Class: d.Class, Format: d.Format, Description: d.Description, Layout: d.Layout, Visibility: d.Visibility,
		Bastions: orNone(d.Bastions), SignatureGate: signatureGateOf(d.Signatures).OnlyVerified, Unlisted: d.Unlisted,
		PackageOwnership: documentOwnership(&d),
	}
	seen := map[string]bool{}
	for _, tmpl := range []string{protocolBase, "/files/{project}/{key}/"} {
		if tmpl == "" {
			continue
		}
		a := qname.ProtocolBase(tmpl, name)
		if !seen[a] {
			seen[a] = true
			v.Addresses = append(v.Addresses, a)
		}
	}
	return v
}

// normalize fills the defaults of omitted members, so that what is stored and
// what is read back is one canonical form.
func (s *Settings) normalize() {
	if s.IncludePatterns == nil {
		s.IncludePatterns = []string{}
	}
	if s.ExcludePatterns == nil {
		s.ExcludePatterns = []string{}
	}
	if s.HideExistence == "" {
		s.HideExistence = HideInherit
	}
	if s.Local != nil && s.Local.PackageOwnership == nil && s.Local.OwnershipDomain == nil &&
		s.Local.AutoClaim == nil {
		s.Local = nil
	}
	s.Remote = emptyToNil(s.Remote)
	// >>> M2 virtual
	if s.Virtual != nil {
		s.Virtual.normalize()
	}
	// <<< M2 virtual
	s.Storage = emptyToNil(s.Storage)
	s.NPM = canonicalObject(emptyToNil(s.NPM))
	s.NuGet = canonicalObject(emptyToNil(s.NuGet))
	s.OCI = canonicalObject(emptyToNil(s.OCI))
	s.Deb = canonicalObject(emptyToNil(s.Deb))
	s.Ansible = canonicalObject(emptyToNil(s.Ansible))
	s.HuggingFace = canonicalObject(emptyToNil(s.HuggingFace))
	s.Maven = canonicalObject(emptyToNil(s.Maven))
	s.Go = canonicalObject(emptyToNil(s.Go))
	s.Generic = canonicalObject(emptyToNil(s.Generic))
	s.RPM = canonicalObject(emptyToNil(s.RPM))
	s.APK = canonicalObject(emptyToNil(s.APK))
	s.Composer = canonicalObject(emptyToNil(s.Composer))
	s.VSX = canonicalObject(emptyToNil(s.VSX))
	s.Hex = canonicalObject(emptyToNil(s.Hex))
}

// formatMembers are the members of a document that hold the settings of one format,
// named after the format.
func formatMembers() []formatMember {
	return []formatMember{
		{"npm", func(s *Settings) json.RawMessage { return s.NPM }, func(s *Settings, v json.RawMessage) { s.NPM = v }},
		{"nuget", func(s *Settings) json.RawMessage { return s.NuGet }, func(s *Settings, v json.RawMessage) { s.NuGet = v }},
		{"oci", func(s *Settings) json.RawMessage { return s.OCI }, func(s *Settings, v json.RawMessage) { s.OCI = v }},
		{"deb", func(s *Settings) json.RawMessage { return s.Deb }, func(s *Settings, v json.RawMessage) { s.Deb = v }},
		{"ansible", func(s *Settings) json.RawMessage { return s.Ansible }, func(s *Settings, v json.RawMessage) { s.Ansible = v }},
		{"huggingface", func(s *Settings) json.RawMessage { return s.HuggingFace }, func(s *Settings, v json.RawMessage) { s.HuggingFace = v }},
		{"maven", func(s *Settings) json.RawMessage { return s.Maven }, func(s *Settings, v json.RawMessage) { s.Maven = v }},
		{"go", func(s *Settings) json.RawMessage { return s.Go }, func(s *Settings, v json.RawMessage) { s.Go = v }},
		{"generic", func(s *Settings) json.RawMessage { return s.Generic }, func(s *Settings, v json.RawMessage) { s.Generic = v }},
		{"rpm", func(s *Settings) json.RawMessage { return s.RPM }, func(s *Settings, v json.RawMessage) { s.RPM = v }},
		{"apk", func(s *Settings) json.RawMessage { return s.APK }, func(s *Settings, v json.RawMessage) { s.APK = v }},
		{"composer", func(s *Settings) json.RawMessage { return s.Composer }, func(s *Settings, v json.RawMessage) { s.Composer = v }},
		{"vsx", func(s *Settings) json.RawMessage { return s.VSX }, func(s *Settings, v json.RawMessage) { s.VSX = v }},
		{"hex", func(s *Settings) json.RawMessage { return s.Hex }, func(s *Settings, v json.RawMessage) { s.Hex = v }},
	}
}

type formatMember struct {
	format string
	read   func(*Settings) json.RawMessage
	write  func(*Settings, json.RawMessage)
}

// formatMemberOf returns the settings member of a format, ok false for a format without one.
func formatMemberOf(format string) (formatMember, bool) {
	i := slices.IndexFunc(formatMembers(), func(m formatMember) bool { return m.format == format })
	if i < 0 {
		return formatMember{}, false
	}
	return formatMembers()[i], true
}

// HasFormatMember reports whether the repository document has a settings member for
// the format.
func HasFormatMember(format string) bool {
	return slices.ContainsFunc(formatMembers(), func(m formatMember) bool { return m.format == format })
}

// IsReservedMember reports whether name is a member of the repository document that is
// no format's settings member (R-REPO-004). A format is named like its settings member,
// so a format may not be named like any other member: its ID would be ambiguous in a
// document.
func IsReservedMember(name string) bool {
	if HasFormatMember(name) {
		return false
	}
	for _, t := range []reflect.Type{reflect.TypeFor[Document](), reflect.TypeFor[Settings]()} {
		for f := range t.Fields() {
			if tag, _, _ := strings.Cut(f.Tag.Get("json"), ","); tag == name {
				return true
			}
		}
	}
	return false
}

// canonicalObject writes a JSON object with its members in key order and no spacing, so
// that the document that is stored and the one that is read back (PostgreSQL keeps jsonb,
// which has its own order) are the same bytes. A whole number is written as a plain integer
// (plainNumbers). A value that is no object is returned as it is: validation refuses it.
func canonicalObject(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var m map[string]any
	if err := dec.Decode(&m); err != nil || m == nil {
		return raw
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return raw
	}
	out, err := json.Marshal(plainNumbers(m))
	if err != nil {
		return raw
	}
	return out
}

// plainNumbers replaces every number below v by its plainInteger, in place.
func plainNumbers(v any) any {
	switch v := v.(type) {
	case json.Number:
		return plainInteger(v)
	case map[string]any:
		for k := range v {
			v[k] = plainNumbers(v[k])
		}
	case []any:
		for i := range v {
			v[i] = plainNumbers(v[i])
		}
	}
	return v
}

// maxPlainInteger is 2^53, up to which every reader of JSON holds an integer exactly.
const maxPlainInteger = 1 << 53

// plainInteger is a number whose value is whole and at most 2^53 written as an integer: JSON Schema takes 7.0 and 7e0 for the integer
// 7, a cast to int in SQL and an int in Go refuse them (R-REPO-008, Q-REPO-735). Any other number stays as it was sent, and the
// format's schema judges it. The digits are moved, never evaluated, so the cost is the literal's length whatever its exponent.
func plainInteger(n json.Number) json.Number {
	mantissa, exponent, _ := strings.Cut(strings.ToLower(n.String()), "e")
	mantissa, negative := strings.CutPrefix(mantissa, "-")
	whole, fraction, _ := strings.Cut(mantissa, ".")
	digits := strings.TrimLeft(whole+fraction, "0")
	if digits == "" {
		return "0"
	}
	exp := int64(0)
	if exponent != "" {
		var err error
		if exp, err = strconv.ParseInt(exponent, 10, 32); err != nil {
			return n // larger than any body has digits to balance it
		}
	}
	significant := strings.TrimRight(digits, "0")
	// The value is significant followed by this many zeros.
	zeros := exp - int64(len(fraction)) + int64(len(digits)-len(significant))
	if zeros < 0 || int64(len(significant))+zeros > int64(len("9007199254740992")) {
		return n
	}
	value, err := strconv.ParseInt(significant+strings.Repeat("0", int(zeros)), 10, 64)
	if err != nil || value > maxPlainInteger {
		return n
	}
	if negative {
		value = -value
	}
	return json.Number(strconv.FormatInt(value, 10))
}

// emptyToNil treats a JSON null like an absent member.
func emptyToNil(m json.RawMessage) json.RawMessage {
	if len(m) == 0 || bytes.Equal(bytes.TrimSpace(m), []byte("null")) {
		return nil
	}
	return m
}

// marshalConfig is the content of repositories.config. The virtual section keeps
// only the period of the merged-metadata cache: the members, the deploy target
// and the pin rules are rows.
func (s Settings) marshalConfig() ([]byte, error) {
	s.normalize()
	// >>> M2 virtual
	stored := struct {
		Settings
		Virtual *storedVirtual `json:"virtual,omitempty"`
	}{Settings: s}
	if s.Virtual != nil {
		stored.Virtual = &storedVirtual{MergedMetadataTTLSeconds: mergedTTLOf(s)}
	}
	// <<< M2 virtual
	return json.Marshal(stored)
}

// marshalFull is the complete document as JSON, relational members included: the
// form in which two documents are compared to find what an update changed.
func (s Settings) marshalFull() ([]byte, error) {
	s.normalize()
	return json.Marshal(s)
}

// invalidDocument is the 400 of a document that cannot be read: malformed_request
// with invalid_value and the reason syntax in errors[] (R-API-003, R-API-009,
// Q-REPO-84). The management API reads the body before the domain does and
// names the member by its pointer; this is the answer for a caller that hands the
// domain a raw document.
func invalidDocument(format string, a ...any) *errs.Error {
	detail := fmt.Sprintf(format, a...)
	return errs.E(errs.Invalid, errs.CodeInvalid, detail, errs.WithBadRequest(),
		errs.WithFields(errs.InvalidValue("", errs.ReasonSyntax, detail)))
}

// DecodeDocument reads a configuration document strictly: it must be one JSON
// object, without an unknown or a duplicate member and without trailing data
// (R-REPO-008: a configuration API that silently drops a misspelt setting leaves
// the operator believing it is in effect). The error is 400 malformed_request.
func DecodeDocument(raw []byte) (Document, error) {
	var d Document
	if err := decodeStrict(raw, &d); err != nil {
		return Document{}, err
	}
	d.normalize()
	if err := checkRemoteShape(d.Remote); err != nil {
		return Document{}, err
	}
	return d, nil
}

// decodeStrict decodes raw into v, refusing unknown and duplicate members.
func decodeStrict(raw []byte, v any) error {
	if err := checkDuplicates(raw); err != nil {
		return invalidDocument("%s", err.Error())
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return invalidDocument("%s", describeJSONError(err))
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return invalidDocument("the body holds more than one JSON value")
	}
	return nil
}

func describeJSONError(err error) string {
	var ute *json.UnmarshalTypeError
	var se *json.SyntaxError
	switch {
	case errors.As(err, &ute):
		return fmt.Sprintf("member %q has the wrong type (%s expected)", ute.Field, ute.Type)
	case errors.As(err, &se):
		return "the body is not valid JSON"
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return "the body is empty or incomplete"
	}
	return strings.TrimPrefix(err.Error(), "json: ")
}

// checkDuplicates walks the token stream and reports an object that names a
// member twice.
func checkDuplicates(raw []byte) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	type frame struct {
		keys   map[string]bool
		object bool
		wantK  bool
	}
	var st []frame
	for {
		tok, err := dec.Token()
		if err != nil {
			// The end, or a syntax error, which the decoder reports with a better
			// message: this check is only about duplicate members.
			return nil //nolint:nilerr // see above
		}
		if t, ok := tok.(json.Delim); ok {
			switch t {
			case '{':
				st = append(st, frame{keys: map[string]bool{}, object: true, wantK: true})
			case '[':
				st = append(st, frame{})
			default:
				st = st[:len(st)-1]
				if n := len(st) - 1; n >= 0 && st[n].object {
					st[n].wantK = true
				}
			}
			continue
		}
		top := len(st) - 1
		if top < 0 || !st[top].object {
			continue
		}
		if st[top].wantK {
			key, _ := tok.(string)
			if st[top].keys[key] {
				return fmt.Errorf("member %q appears twice", key)
			}
			st[top].keys[key] = true
			st[top].wantK = false
			continue
		}
		st[top].wantK = true // a scalar value ends the member
	}
}

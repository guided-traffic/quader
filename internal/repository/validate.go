package repository

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/signatures/gateset"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
)

// validation collects the violations of one document, so that a request reports
// every one of them at once (R-REPO-008).
type validation struct {
	fields   []errs.FieldError
	warnings []Warning
}

// add adds an entry of invalid_value: the value breaks the rule reason names, detail says how in English.
func (v *validation) add(pointer string, reason errs.Reason, detail string) {
	v.fields = append(v.fields, errs.InvalidValue(pointer, reason, detail))
}

// restricted reports whether an Owner's write was refused the field already (outbound_path_restricted): the checks of what the field
// names then look nothing up, so the answer does not tell which names exist (R-AUTHZ-026).
func (v *validation) restricted(pointer string) bool {
	return slices.ContainsFunc(v.fields, func(f errs.FieldError) bool {
		return f.Pointer == pointer && f.Answers() == errs.CodeOutboundPathRestricted
	})
}

// named adds an entry of invalid_value whose refusal the contract names by its own problem code, which the answer then carries at the
// top (R-API-004, R-AUTHZ-026, R-REPO-018, R-REPO-034).
func (v *validation) named(problem, pointer string, reason errs.Reason, detail string) {
	v.fields = append(v.fields, errs.InvalidValue(pointer, reason, detail).Answering(problem))
}

// put adds an entry a constructor of errs made (errs.NotOneOf, errs.AtMost, errs.InvalidValue …), which carries the parameters a
// screen words it with (R-API-009).
func (v *validation) put(f errs.FieldError) { v.fields = append(v.fields, f) }

// validate checks a normalized document against the rules of R-REPO-008 in one
// pass. create adds the key rules, which do not apply to an update because the
// key cannot change. It returns the format entry (zero when the format is
// unknown) and sets d.Layout to the format's layout.
func validate(cat *catalog.Registry, d *Document, create bool) (catalog.Entry, *validation) {
	v := &validation{}
	d.creating = create
	if create {
		if fe := checkKey(d.Key); fe != nil {
			v.fields = append(v.fields, *fe)
		}
	}
	info, known := cat.Lookup(d.Format)
	if !known {
		v.add("/format", errs.ReasonUnknown, fmt.Sprintf("format %q is not in the format catalog", d.Format))
	}
	if fe := checkFormatKey(info.Facts, d.Key); fe != nil && create && known {
		v.fields = append(v.fields, *fe) // a key the format's clients read as part of its protocol (R-REPO-002)
	}
	classOK := d.Class.Valid()
	if !classOK {
		v.put(errs.NotOneOf("/class", Local, Remote, Virtual))
	}
	if known && classOK && !info.Supports(d.Class) {
		v.add("/class", errs.ReasonUnsupportedClass,
			fmt.Sprintf("the %s format does not support %s repositories", info.ID, d.Class))
		classOK = false
	}
	if known {
		switch d.Layout {
		case "", info.Layout:
			d.Layout = info.Layout
		default:
			v.put(errs.NotOneOf("/layout", info.Layout)) // a format has one layout
			d.Layout = info.Layout
		}
	}
	validateText(v, d)
	if known {
		validatePatterns(v, info.PatternSubject, "/includePatterns", d.IncludePatterns)
		validatePatterns(v, info.PatternSubject, "/excludePatterns", d.ExcludePatterns)
		// >>> M2 virtual
		warnUnscopedOnly(v, info, d)
		// <<< M2 virtual
	}
	if known && classOK {
		validateSections(v, info, d)
		// >>> M2 virtual
		if d.Class == Virtual {
			validateVirtual(v, cat, d)
		}
		// <<< M2 virtual
	}
	return info, v
}

func validateText(v *validation, d *Document) {
	if utf8.RuneCountInString(d.Description) > MaxDescription {
		v.put(errs.AtMost("/description", MaxDescription, errs.UnitCharacters))
	}
	if utf8.RuneCountInString(d.AdminNotes) > MaxAdminNotes {
		v.put(errs.AtMost("/adminNotes", MaxAdminNotes, errs.UnitCharacters))
	}
	switch d.HideExistence {
	case HideInherit, HideTrue, HideFalse:
	default:
		v.put(errs.NotOneOf("/hideExistence", HideInherit, HideTrue, HideFalse))
	}
}

func validatePatterns(v *validation, subject PatternSubject, pointer string, list []string) {
	if len(list) > MaxPatterns {
		v.put(errs.AtMost(pointer, MaxPatterns, errs.UnitEntries))
		return
	}
	for i, p := range list {
		if _, err := CompilePattern(subject, p); err != nil {
			v.add(pointer+"/"+strconv.Itoa(i), errs.ReasonPattern, err.Error())
		}
	}
}

// validateSections checks the members that depend on the class and the format:
// a class section that does not match the class, and the members that the
// format does not support, answer not_applicable (R-REPO-004, R-GENERIC-008).
func validateSections(v *validation, info catalog.Entry, d *Document) {
	na := func(pointer, why string) { v.add(pointer, errs.ReasonNotForKind, why) }
	if d.Class != Remote && len(d.Remote) > 0 {
		na("/remote", "the remote section applies to remote repositories")
	}
	if d.Class != Virtual && d.Virtual != nil {
		na("/virtual", "the virtual section applies to virtual repositories")
	}
	if d.PriorityMember {
		switch {
		case d.Class == Virtual:
			na("/priorityMember", "priority members are local and remote repositories")
		case !info.PriorityMembers:
			na("/priorityMember", fmt.Sprintf("the %s format has no priority members", info.ID))
		}
	}
	if d.Unlisted && !info.Unlistable {
		// The format's clients read the repository's listings (a packument, a tag list, a Packages index): hiding them would break
		// the clients, so only a format that declares none may be unlisted (R-GENERIC-018).
		na("/unlisted", fmt.Sprintf("the clients of the %s format read the repository's listings, so its files cannot be unlisted", info.ID))
	}
	if d.Class == Remote {
		// A remote has no include and exclude patterns: what they said is said by its delivery rules (remote-curation.md R-CUR-002,
		// Q-CUR-4), which are no second mechanism beside them.
		const why = "a remote repository has no include or exclude patterns: its delivery mode and rules say what it delivers (POST …/delivery-rules)"
		if len(d.IncludePatterns) > 0 {
			na("/includePatterns", why)
		}
		if len(d.ExcludePatterns) > 0 {
			na("/excludePatterns", why)
		}
		validateRemote(v, info, d)
		applyPresetSettings(info, d)
	}
	if d.Local != nil {
		validateLocal(v, info, d, na)
	}
	applyOwnershipDefault(info, d)
	stripArchiveKeyList(info, d)
	stripAPKReadOnly(info, d)
	validateFormatSettings(v, info, d)
	validateDeb(v, info, d)
	validateRPM(v, info, d)
	validateAPK(v, info, d)
	validateHex(v, info, d)
	validateVSX(v, info, d)
	validateAnsible(v, info, d)
	validateVulnerabilities(v, info, d, na)
	validateSignatures(v, info, d, na)
	validateStorage(v, info, d)
}

// validateFormatSettings checks the settings member of the repository's format against
// the format's schema (R-ARCH-008): a violation is reported at the member's pointer, a
// member of another format is not applicable (R-REPO-004).
func validateFormatSettings(v *validation, info catalog.Entry, d *Document) {
	for _, m := range formatMembers() {
		raw := m.read(&d.Settings)
		switch {
		case len(raw) == 0:
		case m.format != string(info.ID):
			v.add("/"+m.format, errs.ReasonNotForKind, fmt.Sprintf("the %s member holds the settings of %s repositories", m.format, m.format))
		default:
			for _, sv := range info.ValidateSettings(d.Class, raw) {
				v.put(settingField("/"+m.format+sv.Pointer, sv))
			}
		}
	}
}

// settingField is the field error of a finding of a format's settings at pointer (R-API-009): the kind its rule names, with the
// parameters a screen words it with; the schema's English sentence stays the detail.
func settingField(pointer string, sv catalog.SettingViolation) errs.FieldError {
	if sv.Code != catalog.SettingInvalid {
		return errs.InvalidValue(pointer, errs.ReasonNotForKind, sv.Detail) // catalog.SettingNotApplicable, the one other kind
	}
	r := sv.Rule
	var f errs.FieldError
	switch r.Kind {
	case catalog.RuleRequired:
		f = errs.Required(pointer, sv.Detail)
	case catalog.RuleOneOf:
		f = errs.NotOneOf(pointer, r.Allowed...)
	case catalog.RuleRange:
		unit := errs.UnitNumber
		switch r.Unit {
		case catalog.UnitCharacters:
			unit = errs.UnitCharacters
		case catalog.UnitEntries:
			unit = errs.UnitEntries
		}
		switch {
		case r.Min != nil && r.Max != nil:
			f = errs.Between(pointer, *r.Min, *r.Max, unit)
		case r.Max != nil:
			f = errs.AtMost(pointer, *r.Max, unit)
		case r.Min != nil:
			f = errs.AtLeast(pointer, *r.Min, unit)
		default:
			f = errs.InvalidValue(pointer, errs.ReasonSyntax, sv.Detail)
		}
	case catalog.RuleDuplicate:
		f = errs.Duplicate(pointer, sv.Detail)
	case catalog.RuleUnknownMember:
		return errs.InvalidValue(pointer, errs.ReasonUnknownMember, sv.Detail)
	case catalog.RuleNumber:
		f = errs.InvalidValue(pointer, errs.ReasonNumber, sv.Detail)
	case catalog.RuleURL:
		f = errs.InvalidValue(pointer, errs.ReasonURL, sv.Detail)
	default:
		f = errs.InvalidValue(pointer, errs.ReasonSyntax, sv.Detail)
	}
	f.Detail = sv.Detail
	return f
}

// validByteLimit reports whether a JSON value is a non-negative integer that
// fits an int64, written without fraction or exponent: the form the upload
// admission decodes (R-STOR-004). Anything else would decode to "no limit" there.
func validByteLimit(raw json.RawMessage) bool {
	_, err := strconv.ParseUint(string(bytes.TrimSpace(raw)), 10, 63)
	return err == nil
}

func validateLocal(v *validation, info catalog.Entry, d *Document, na func(pointer, why string)) {
	if d.Class != Local {
		na("/local", "the local section applies to local repositories")
		return
	}
	l := d.Local
	own := fmt.Sprintf("the %s format has no package names, so ownership and claims have nothing to act on", info.ID)
	if l.PackageOwnership != nil {
		switch {
		case !info.PackageNames:
			na("/local/packageOwnership", own)
		case *l.PackageOwnership != "enforce" && *l.PackageOwnership != "off":
			v.put(errs.NotOneOf("/local/packageOwnership", "enforce", "off"))
		}
	}
	switch {
	case l.OwnershipDomain != nil && !info.PackageNames:
		na("/local/ownershipDomain", own)
	case l.OwnershipDomain != nil:
		// Refused rather than ignored (R-REPO-008): a shared domain the check did not
		// apply would leave the operator believing a name is protected in both
		// repositories (Q-AUTHZ-155).
		na("/local/ownershipDomain", "shared ownership domains arrive with R-AUTHZ-020 (P1); until then every repository is its own ownership domain")
	}
	if l.AutoClaim != nil && (!info.PackageNames || !info.PinsAndClaims) {
		na("/local/autoClaim", own)
	}
}

// applyOwnershipDefault gives a local repository of a format with an ownership
// default that default while its document sets no packageOwnership (R-AUTHZ-018,
// Q-AUTHZ-2): on a create that omits it, and on a replace or a merge patch that
// removes it, which reverts it to the default as every omitted setting does
// (R-REPO-011). off is therefore always an explicit choice, and the stored
// document always says which value is in force (Q-AUTHZ-155).
func applyOwnershipDefault(info catalog.Entry, d *Document) {
	if d.Class != Local || info.OwnershipDefault == "" {
		return
	}
	if d.Local == nil {
		d.Local = &LocalSettings{}
	}
	if d.Local.PackageOwnership == nil {
		v := info.OwnershipDefault
		d.Local.PackageOwnership = &v
	}
}

// err turns the violations into the error of a 422 response (R-API-009, Q-REPO-84):
// the top-level code is validation_failed whatever the number of violations, and
// every violation is in errors[] (R-REPO-008). The exceptions are the entries made
// [errs.FieldError.Answering] a code: reserved_name, because R-API-004 defines it as
// the code of that refusal, the project rules, whose code the contract names
// (secret_value_required, outbound_path_restricted), virtual_cycle and
// virtual_too_deep, which R-REPO-018 names (Q-API-554), and certificate_host_refused,
// which R-REPO-034 names (Q-REPO-593).
func (v *validation) err() error {
	if len(v.fields) == 0 {
		return nil
	}
	code, detail := errs.CodeValidation, strconv.Itoa(len(v.fields))+" fields are invalid."
	if len(v.fields) == 1 {
		detail = "1 field is invalid."
	}
	// A rule the contract names by its code answers with it at the top as well
	// as in errors[] (R-AUTHZ-026).
	for _, f := range v.fields {
		if f.Answers() != "" {
			code, detail = f.Answers(), f.Detail
			break
		}
	}
	return errs.E(errs.Invalid, code, detail, errs.WithFields(v.fields...))
}

// validateSignatures checks the member `signatures` (R-SIG-040, R-SIG-061): fetch switches the background fetch of a remote's signatures
// (R-SIG-026), so on a local or a virtual repository, which fetch nothing, it answers not_applicable at its pointer; the gate
// (onlyVerified, anchors) applies to every class of every format but Debian, whose packages carry no signature of their publisher
// (Q-SIG-80), and a reference names a scope and an anchor's key, at most 32 of them, none twice. Whether a reference names an anchor of
// the repository's scope is checked against the anchors in the write's transaction (checkSignatureAnchors).
func validateSignatures(v *validation, info catalog.Entry, d *Document, na func(pointer, why string)) {
	m := d.Signatures
	if m == nil {
		return
	}
	if m.Fetch != nil && d.Class != Remote {
		na("/signatures/fetch", "the background fetch of signatures applies to remote repositories")
	}
	if string(info.ID) == debFormat {
		if m.OnlyVerified != nil && *m.OnlyVerified {
			na("/signatures/onlyVerified", "apt checks the signature of a Debian repository's index, not of a package: the gate is not offered")
		}
		if len(m.Anchors) > 0 {
			na("/signatures/anchors", "apt checks the signature of a Debian repository's index, not of a package: the gate is not offered")
		}
		return
	}
	if len(m.Anchors) > gateset.MaxAnchors {
		v.put(errs.AtMost("/signatures/anchors", gateset.MaxAnchors, errs.UnitEntries))
		return
	}
	seen := map[string]bool{}
	for i, ref := range m.Anchors {
		at := fmt.Sprintf("/signatures/anchors/%d", i)
		if _, _, ok := gateset.ParseRef(ref); !ok {
			v.put(errs.InvalidValue(at, errs.ReasonSyntax, "a trust anchor is named as <scope>/<key>, the scope one of shipped, configuration, installation and project"))
			continue
		}
		if seen[ref] {
			v.put(errs.Duplicate(at, "the trust anchor "+ref+" is named twice"))
		}
		seen[ref] = true
	}
}

// checkSignatureAnchors refuses a reference of the member signatures.anchors that names no anchor of the repository's scope, or a
// timestamping authority, which knows no signer (R-SIG-061): 422 invalid_value (reason unknown, not_for_kind) at its index. Only the
// references a write adds are checked: a reference to an anchor removed since it was stored, or one that became an authority, stays and
// matches nothing (fail closed).
func checkSignatureAnchors(ctx context.Context, qs *q.Queries, v *validation, project string, cur, nd *Document) error {
	if nd.Signatures == nil || len(nd.Signatures.Anchors) == 0 {
		return nil
	}
	kept := map[string]bool{}
	if cur != nil && cur.Signatures != nil {
		for _, r := range cur.Signatures.Anchors {
			kept[r] = true
		}
	}
	added := map[int]string{}
	for i, ref := range nd.Signatures.Anchors {
		if _, _, ok := gateset.ParseRef(ref); ok && !kept[ref] { // another form is refused by validateSignatures
			added[i] = ref
		}
	}
	if len(added) == 0 {
		return nil
	}
	anchors, err := qs.SignatureGateAnchorRefs(ctx, project)
	if err != nil {
		return err
	}
	refuseSignatureAnchors(v, added, anchors)
	return nil
}

// refuseSignatureAnchors holds the references a write adds, by their index, to the anchors of the repository's scope.
func refuseSignatureAnchors(v *validation, added map[int]string, anchors []q.SignatureGateAnchorRefsRow) {
	authority := make(map[string]bool, len(anchors))
	for _, a := range anchors {
		authority[a.Ref] = a.Authority
	}
	for _, i := range slices.Sorted(maps.Keys(added)) {
		ref, at := added[i], fmt.Sprintf("/signatures/anchors/%d", i)
		switch timestamps, known := authority[ref]; {
		case !known:
			v.put(errs.InvalidValue(at, errs.ReasonUnknown, "no trust anchor "+ref+" exists in the repository's scope"))
		case timestamps:
			v.put(errs.InvalidValue(at, errs.ReasonNotForKind, "the trust anchor "+ref+" is a timestamping authority: it proves a time and knows no signer"))
		}
	}
}

// validateVulnerabilities checks the member `vulnerabilities` (R-VULN-002, Q-VULN-26): it applies to local and remote
// repositories of a format with the vulnerability adapter, and the catalog entry's ecosystem says which formats have one. A
// virtual repository stores nothing and is not scanned, and a format without the adapter has nothing to match, so both answer
// not_applicable at the member's pointer; the values of an applicable member are checked as the other enumerated settings.
func validateVulnerabilities(v *validation, info catalog.Entry, d *Document, na func(pointer, why string)) {
	if d.Vulnerabilities == nil {
		return
	}
	switch {
	case d.Class == Virtual:
		na("/vulnerabilities", "virtual repositories store nothing and are not scanned; their views aggregate the findings of their members")
	case info.Ecosystem == "" && info.ImageEcosystem == "":
		na("/vulnerabilities", fmt.Sprintf("the %s format has no vulnerability adapter, so its stored versions are not scanned", info.ID))
	default:
		for _, f := range d.Vulnerabilities.Validate() {
			v.put(f.WithPointer("/vulnerabilities" + f.Pointer))
		}
	}
}

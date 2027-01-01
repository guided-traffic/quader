package errs

import (
	"fmt"
	"strconv"
	"strings"
)

// FieldCode is the kind of a field error (api-and-ui.md R-API-009, Q-ARCH-1499): one of five, each of which a screen words in its
// reader's language from the entry's own members, so a screen never shows the English detail as a field's sentence. It is a type of
// this file whose values are the variables below, so no other package can write a code of its own: a refusal is made by the
// constructors below, and a field code the web cannot word does not compile.
type FieldCode struct{ key string }

// String is the code as the API answers it: "required".
func (c FieldCode) String() string { return c.key }

// MarshalJSON writes the code as its string.
func (c FieldCode) MarshalJSON() ([]byte, error) { return []byte(strconv.Quote(c.key)), nil }

// UnmarshalJSON reads one of the five codes; another string is refused.
func (c *FieldCode) UnmarshalJSON(b []byte) error {
	s, err := strconv.Unquote(string(b))
	if err != nil {
		return fmt.Errorf("a field code is a JSON string: %w", err)
	}
	for _, k := range FieldCodes() {
		if k.key == s {
			*c = k
			return nil
		}
	}
	return fmt.Errorf("%q is not a field code", s)
}

// The field codes.
var (
	// FieldRequired: a member is missing or empty. It has no parameter: the screen says it with the field's name.
	FieldRequired = FieldCode{"required"}
	// FieldNotOneOf: a value outside a closed list; the member allowed lists the values the member takes.
	FieldNotOneOf = FieldCode{"not_one_of"}
	// FieldOutOfRange: a number, a length or a count outside its bounds; the members min and max (either may be absent) and unit.
	FieldOutOfRange = FieldCode{"out_of_range"}
	// FieldDuplicate: a value a list holds twice.
	FieldDuplicate = FieldCode{"duplicate"}
	// FieldInvalid: a value refused for a reason of the closed list [Reason]; the member reason names it.
	FieldInvalid = FieldCode{"invalid_value"}
)

// FieldCodes lists the field codes, in the order of the enum `FieldCode` of api/openapi.yaml.
func FieldCodes() []FieldCode {
	return []FieldCode{FieldRequired, FieldNotOneOf, FieldOutOfRange, FieldDuplicate, FieldInvalid}
}

// Unit is what the bounds of an out_of_range entry count, from a closed list that a screen words ("characters", "entries"); it is
// made in this file only.
type Unit struct{ name, words string }

// String is the unit as the API answers it: "characters".
func (u Unit) String() string { return u.name }

// MarshalJSON writes the unit as its name.
func (u Unit) MarshalJSON() ([]byte, error) { return []byte(strconv.Quote(u.name)), nil }

// UnmarshalJSON reads a unit of the list; another string is refused.
func (u *Unit) UnmarshalJSON(b []byte) error {
	s, err := strconv.Unquote(string(b))
	if err != nil {
		return fmt.Errorf("a unit is a JSON string: %w", err)
	}
	got, ok := UnitOf(s)
	if !ok {
		return fmt.Errorf("%q is not a unit", s)
	}
	*u = got
	return nil
}

// The units of an out_of_range entry.
var (
	UnitNumber       = Unit{"number", ""}
	UnitCharacters   = Unit{"characters", "characters"}
	UnitBytes        = Unit{"bytes", "bytes"}
	UnitEntries      = Unit{"entries", "entries"}
	UnitMilliseconds = Unit{"milliseconds", "milliseconds"}
	UnitSeconds      = Unit{"seconds", "seconds"}
	UnitHours        = Unit{"hours", "hours"}
	UnitDays         = Unit{"days", "days"}
	UnitPercent      = Unit{"percent", "percent"}
)

// Units lists every unit, in the order of the enum `FieldUnit` of api/openapi.yaml.
func Units() []Unit {
	return []Unit{UnitNumber, UnitCharacters, UnitBytes, UnitEntries, UnitMilliseconds, UnitSeconds, UnitHours, UnitDays, UnitPercent}
}

// Reason is why an invalid_value entry refuses a value, from a closed list a screen words in its reader's language: a syntax (a URL,
// a duration, a key of PEM) or a rule of one setting. A reason is made in this file only, so every [InvalidValue] names one of [Reasons];
// a new rule adds its key here, to the enum `FieldReason` of api/openapi.yaml and to the screen's words (field-words.ts), whose table
// is typed over the enum, so that the build fails until the web words it.
type Reason struct{ key string }

// String is the reason as the API answers it: "url".
func (r Reason) String() string { return r.key }

// MarshalJSON writes the reason as its key.
func (r Reason) MarshalJSON() ([]byte, error) { return []byte(strconv.Quote(r.key)), nil }

// UnmarshalJSON reads a reason of the list; another string is refused.
func (r *Reason) UnmarshalJSON(b []byte) error {
	s, err := strconv.Unquote(string(b))
	if err != nil {
		return fmt.Errorf("a reason is a JSON string: %w", err)
	}
	got, ok := ReasonOf(s)
	if !ok {
		return fmt.Errorf("%q is not a reason", s)
	}
	*r = got
	return nil
}

// The reasons of an invalid_value entry, one per rule a screen words.
var (
	// Syntaxes.
	ReasonURL           = Reason{"url"}             // an absolute http or https URL with a host
	ReasonURLNoUserinfo = Reason{"url_no_userinfo"} // a URL without user information, query or fragment
	ReasonProxyURL      = Reason{"proxy_url"}       // a proxy's scheme, host and port only
	ReasonHTTPS         = Reason{"https_required"}  // https, or plain http to a loopback address only
	ReasonDuration      = Reason{"duration"}        // a Go duration such as 15m or 1h30m
	ReasonTime          = Reason{"time"}            // an RFC 3339 time
	ReasonUUID          = Reason{"uuid"}            // a UUID
	ReasonName          = Reason{"name"}            // a name of letters, digits, dots, hyphens and underscores, starting with one of the first two
	ReasonKey           = Reason{"key"}             // a key of lower-case letters and digits in groups joined by hyphens
	ReasonPlainText     = Reason{"plain_text"}      // a text without control or bidirectional control characters
	ReasonHeaderValue   = Reason{"header_value"}    // a user name or value that travels in an HTTP header: no colon, line break or NUL
	ReasonHeaderName    = Reason{"header_name"}     // a header's name: an RFC 9110 token
	ReasonRegexp        = Reason{"regexp"}          // a regular expression that compiles
	ReasonPublicKey     = Reason{"public_key"}      // a public key or a key ring in PEM that reads
	ReasonCertificate   = Reason{"certificate"}     // an X.509 certificate or key material in PEM that reads
	ReasonJSONObject    = Reason{"json_object"}     // a JSON object
	ReasonCron          = Reason{"cron"}            // a schedule of five cron fields
	ReasonHost          = Reason{"host"}            // a host name, or a pattern of host names
	ReasonPattern       = Reason{"pattern"}         // a pattern of the member's syntax
	ReasonPrincipal     = Reason{"principal"}       // user:<name> or group:<name>
	ReasonMediaType     = Reason{"media_type"}      // a lower-case media type such as text/html, without parameters
	ReasonNumber        = Reason{"number"}          // a number where the member takes one
	ReasonPath          = Reason{"path"}            // a path of segments without an empty, . or .. segment and without a leading or trailing slash
	ReasonSyntax        = Reason{"syntax"}          // the member's own syntax, which the detail names
	// Rules of one setting.
	ReasonUnknown           = Reason{"unknown"}             // names something that does not exist where the member looks
	ReasonNotForKind        = Reason{"not_for_kind"}        // the member does not apply to the kind or mode the request chose
	ReasonNeedsOther        = Reason{"needs_other"}         // the value needs another member set, which the detail names
	ReasonOneOfTwo          = Reason{"one_of_two"}          // at least one of two members must be set or true
	ReasonWeakKey           = Reason{"weak_key"}            // a key that reads and whose type or length is too weak to trust
	ReasonOwnProject        = Reason{"own_project"}         // a project's provisioning choice names its own project only
	ReasonFixedValue        = Reason{"fixed_value"}         // the member takes one value only, which the detail names
	ReasonWellKnown         = Reason{"well_known"}          // the address of a well-known registry, which has its own choice already
	ReasonCredentialHost    = Reason{"credential_host"}     // a credential would be sent to a host the remote does not trust with it
	ReasonCredentialPattern = Reason{"credential_pattern"}  // a pattern of hosts that receive a credential reaches beyond one domain
	ReasonUnreadable        = Reason{"unreadable"}          // a section the request may not read or write
	ReasonNoVersionInRange  = Reason{"no_version_in_range"} // a version range that holds no version
	ReasonCountry           = Reason{"country"}             // a country as two capital letters (ISO 3166)
	ReasonURI               = Reason{"uri"}                 // an absolute URI with a host and without user information
	ReasonEmail             = Reason{"email"}               // an e-mail address
	ReasonHTTPSOrigin       = Reason{"https_origin"}        // an https origin, https://host[:port], and nothing more
	ReasonQuaderHost        = Reason{"quader_host"}         // a host of Quader or one below it, where a client's credential would go
	ReasonTrustedRoot       = Reason{"trusted_root"}        // a Sigstore trusted_root.json that reads and names its authorities
	ReasonExpired           = Reason{"expired"}             // a certificate or key that has expired
	ReasonNoWorker          = Reason{"no_worker"}           // no worker runs the queue, so there is nothing to choose
	ReasonUnknownMember     = Reason{"unknown_member"}      // a member the document does not declare
	ReasonSHA256            = Reason{"sha256"}              // a SHA-256 digest: 64 lower-case hexadecimal digits
	ReasonReserved          = Reason{"reserved"}            // a name the product, a route or the format reserves
	ReasonTaken             = Reason{"taken"}               // a name or an identity another one holds already
	ReasonVersion           = Reason{"version"}             // a version the format reads and orders, not a range or a tag
	ReasonPackageName       = Reason{"package_name"}        // a package name of the format
	ReasonEncryptedKey      = Reason{"encrypted_key"}       // a private key protected by a password
	ReasonSecretMaterial    = Reason{"secret_material"}     // material that holds a private key where only public material is asked
	ReasonAtLeastOne        = Reason{"at_least_one"}        // at least one of several members must be set, which the detail names
	ReasonValueNeeded       = Reason{"value_needed"}        // a credential that must be given as a value: a reference or the stored one does not serve
	ReasonNoStoredValue     = Reason{"no_stored_value"}     // {"set": true} where nothing is stored to keep
	ReasonBastionNotAllowed = Reason{"bastion_not_allowed"} // a Bastion that does not allow the repository's project
	ReasonManaged           = Reason{"managed"}             // a member the product manages on this object
	ReasonRestrictedLevel   = Reason{"restricted_level"}    // a visibility level the installation restricts to administrators
	ReasonRestrictedDefault = Reason{"restricted_default"}  // a restricted level that is the default level
	ReasonNotAMember        = Reason{"not_a_member"}        // a principal that cannot be a member here, which the detail says why
	ReasonProjectAccount    = Reason{"project_account"}     // the service account of a project, which joins no group
	ReasonAutoJoin          = Reason{"auto_join"}           // an auto-join group, which every user is in, where it would reach every user
	ReasonNoAnonymous       = Reason{"no_anonymous"}        // the default endpoint admits no request without a credential
	ReasonVirtual           = Reason{"virtual"}             // a virtual repository, whose own content is read only
	ReasonAdminOnly         = Reason{"admin_only"}          // a setting only an administrator of Quader chooses, which the detail names
	ReasonSystemOnly        = Reason{"system_only"}         // a format whose one repository the product declares
	ReasonUnsupportedClass  = Reason{"unsupported_class"}   // a class the format has no repositories of
	ReasonDeployTarget      = Reason{"deploy_target"}       // a deploy target that is not a local member of the virtual repository
	ReasonNesting           = Reason{"nesting"}             // virtual repositories that would contain themselves or nest too deep
	ReasonCertificateHost   = Reason{"certificate_host"}    // a client certificate that may not be presented to the upstream's host
	ReasonNetwork           = Reason{"network"}             // an IP address, or a network in CIDR notation
	ReasonEveryAddress      = Reason{"every_address"}       // a network of every address (/0), where the addresses are what is decided
	ReasonHostBits          = Reason{"host_bits"}           // a network with bits set beyond its prefix, which the detail names
	ReasonMirrorBound       = Reason{"mirror_bound"}        // a mirror of a public registry, which needs a scope or a size to bound it
	ReasonInUse             = Reason{"in_use"}              // a value another object needs while it uses this one, which the detail names
	ReasonSecret            = Reason{"secret"}              // a credential as {"value": …}, {"secretRef": …} or {"set": true}, one of them
	ReasonOtherFormat       = Reason{"other_format"}        // a repository of another format or class than the member takes
	ReasonAboveProject      = Reason{"above_project"}       // a repository's visibility level more open than its project's
	ReasonAboveArtifacts    = Reason{"above_artifacts"}     // a wiki's visibility level more open than its repository's artifacts
	ReasonOutsideProject    = Reason{"outside_project"}     // a principal, a repository or a policy of another project than the one the write is in
	ReasonOutsideRepository = Reason{"outside_repository"}  // an account of another repository than the one the write is in
	ReasonRoleNotAllowed    = Reason{"role_not_allowed"}    // a principal that cannot take the role, which the detail says why
	ReasonActionNotAllowed  = Reason{"action_not_allowed"}  // an action the entry cannot hold here, which the detail says why
	ReasonVersionRange      = Reason{"version_range"}       // a range of versions in the format's syntax
	ReasonRuleKey           = Reason{"rule_key"}            // a key of 3 to 64 letters, digits, underscores and hyphens
	ReasonTooFrequent       = Reason{"too_frequent"}        // a schedule whose runs lie closer together than the installation allows
	ReasonOrder             = Reason{"order"}               // a time or a bound that must lie after another, which the detail names
	ReasonFuture            = Reason{"future"}              // a time that must lie in the future
	ReasonTooFar            = Reason{"too_far"}             // a time further ahead than the member allows, which the detail names
	ReasonBastionName       = Reason{"bastion_name"}        // a Bastion's name: a lower-case letter, then up to 19 lower-case letters, digits and hyphens
	ReasonMustInclude       = Reason{"must_include"}        // a list that must hold an entry, which the detail names
	ReasonType              = Reason{"type"}                // a value of another JSON type than the member takes, which the detail names
	ReasonExactlyOne        = Reason{"exactly_one"}         // exactly one of several members must be set, which the detail names
	ReasonAnimatedImage     = Reason{"animated_image"}      // an animated image where a still one is taken
	ReasonImageDimensions   = Reason{"image_dimensions"}    // an image smaller or larger than the member takes, which the detail names
	ReasonImageComplex      = Reason{"image_complex"}       // an image whose scans ask for more work than an image needs
	ReasonImageDamaged      = Reason{"image_damaged"}       // an image that is damaged or truncated
	ReasonTooBroad          = Reason{"too_broad"}           // a search or a filter that matches more than one request decides
	ReasonItself            = Reason{"itself"}              // the thing the request changes, where another one is asked
	ReasonRefused           = Reason{"refused"}             // a member refused as a whole for the problem the entry's problem names ([Refused])
	// The checks of a signing identity's material (signatures.md R-SIG-045), one each.
	ReasonSigningMalformed       = Reason{"signing_malformed"}
	ReasonSigningChainBounds     = Reason{"signing_chain_bounds"}
	ReasonSigningKeyType         = Reason{"signing_key_type"}
	ReasonSigningKeyMismatch     = Reason{"signing_key_mismatch"}
	ReasonSigningLeafIsCA        = Reason{"signing_leaf_is_ca"}
	ReasonSigningKeyUsage        = Reason{"signing_key_usage"}
	ReasonSigningCodeSigning     = Reason{"signing_code_signing"}
	ReasonSigningAlternativeName = Reason{"signing_alternative_name"}
	ReasonSigningValidity        = Reason{"signing_validity"}
	ReasonSigningRemaining       = Reason{"signing_remaining_validity"}
	ReasonSigningChainRoot       = Reason{"signing_chain_root"}
	ReasonSigningChainBuild      = Reason{"signing_chain_build"}
)

// Reasons lists every reason, in the order of the enum `FieldReason` of api/openapi.yaml.
func Reasons() []Reason {
	return []Reason{
		ReasonURL, ReasonURLNoUserinfo, ReasonProxyURL, ReasonHTTPS, ReasonDuration, ReasonTime, ReasonUUID, ReasonName, ReasonKey, ReasonPlainText,
		ReasonHeaderValue, ReasonHeaderName, ReasonRegexp, ReasonPublicKey, ReasonCertificate, ReasonJSONObject, ReasonCron, ReasonHost, ReasonPattern,
		ReasonPrincipal, ReasonMediaType, ReasonNumber, ReasonPath, ReasonSyntax,
		ReasonUnknown, ReasonNotForKind, ReasonNeedsOther, ReasonOneOfTwo, ReasonWeakKey, ReasonOwnProject, ReasonFixedValue,
		ReasonWellKnown, ReasonCredentialHost, ReasonCredentialPattern, ReasonUnreadable, ReasonNoVersionInRange, ReasonCountry, ReasonURI, ReasonEmail,
		ReasonHTTPSOrigin, ReasonQuaderHost, ReasonTrustedRoot, ReasonExpired, ReasonNoWorker, ReasonUnknownMember, ReasonSHA256,
		ReasonReserved, ReasonTaken, ReasonVersion, ReasonPackageName, ReasonEncryptedKey, ReasonSecretMaterial, ReasonAtLeastOne,
		ReasonValueNeeded, ReasonNoStoredValue, ReasonBastionNotAllowed, ReasonManaged, ReasonRestrictedLevel, ReasonRestrictedDefault,
		ReasonNotAMember, ReasonProjectAccount, ReasonAutoJoin, ReasonNoAnonymous, ReasonVirtual, ReasonAdminOnly,
		ReasonSystemOnly, ReasonUnsupportedClass, ReasonDeployTarget, ReasonNesting, ReasonCertificateHost, ReasonNetwork, ReasonEveryAddress, ReasonHostBits, ReasonMirrorBound, ReasonInUse, ReasonSecret, ReasonOtherFormat, ReasonAboveProject, ReasonAboveArtifacts,
		ReasonOutsideProject, ReasonOutsideRepository, ReasonRoleNotAllowed, ReasonActionNotAllowed, ReasonVersionRange,
		ReasonRuleKey, ReasonTooFrequent, ReasonOrder, ReasonFuture, ReasonTooFar, ReasonBastionName, ReasonMustInclude, ReasonType, ReasonExactlyOne,
		ReasonAnimatedImage, ReasonImageDimensions, ReasonImageComplex, ReasonImageDamaged, ReasonTooBroad, ReasonItself, ReasonRefused,
		ReasonSigningMalformed, ReasonSigningChainBounds, ReasonSigningKeyType, ReasonSigningKeyMismatch, ReasonSigningLeafIsCA,
		ReasonSigningKeyUsage, ReasonSigningCodeSigning, ReasonSigningAlternativeName, ReasonSigningValidity, ReasonSigningRemaining,
		ReasonSigningChainRoot, ReasonSigningChainBuild,
	}
}

// Required is the entry of a missing or empty member. detail is the English sentence for a client and a script; a screen says it in
// its own words.
func Required(pointer, detail string) FieldError {
	if detail == "" {
		detail = "is required"
	}
	return FieldError{Pointer: pointer, Code: FieldRequired, Detail: detail}
}

// NotOneOf is the entry of a value outside the closed list allowed, which it names; its detail lists them.
func NotOneOf[S ~string](pointer string, allowed ...S) FieldError {
	values := make([]string, len(allowed))
	quoted := make([]string, len(allowed))
	for i, a := range allowed {
		values[i] = string(a)
		quoted[i] = strconv.Quote(string(a))
	}
	return FieldError{Pointer: pointer, Code: FieldNotOneOf, Detail: "must be one of " + strings.Join(quoted, ", "), Allowed: values}
}

// Between is the entry of a figure outside lo to hi of its unit.
func Between(pointer string, lo, hi int64, unit Unit) FieldError {
	return outOfRange(pointer, &lo, &hi, unit)
}

// AtMost is the entry of a figure above hi of its unit.
func AtMost(pointer string, hi int64, unit Unit) FieldError {
	return outOfRange(pointer, nil, &hi, unit)
}

// AtLeast is the entry of a figure below lo of its unit.
func AtLeast(pointer string, lo int64, unit Unit) FieldError {
	return outOfRange(pointer, &lo, nil, unit)
}

func outOfRange(pointer string, lo, hi *int64, unit Unit) FieldError {
	tail := ""
	if unit.words != "" {
		tail = " " + unit.words
	}
	var detail string
	switch {
	case lo != nil && hi != nil:
		detail = "must be " + strconv.FormatInt(*lo, 10) + " to " + strconv.FormatInt(*hi, 10) + tail
	case hi != nil:
		detail = "must be at most " + strconv.FormatInt(*hi, 10) + tail
	default:
		detail = "must be at least " + strconv.FormatInt(*lo, 10) + tail
	}
	return FieldError{Pointer: pointer, Code: FieldOutOfRange, Detail: detail, Min: lo, Max: hi, Unit: unit}
}

// Duplicate is the entry of a value a list holds twice, or that another entry of its kind holds; detail says which.
func Duplicate(pointer, detail string) FieldError {
	return FieldError{Pointer: pointer, Code: FieldDuplicate, Detail: detail}
}

// InvalidValue is the entry of a value refused for reason; detail is the English sentence for a client and a script, which a screen shows
// under its technical details only.
func InvalidValue(pointer string, reason Reason, detail string) FieldError {
	return FieldError{Pointer: pointer, Code: FieldInvalid, Detail: detail, Reason: reason}
}

// Refused is the entry of a member that a part of the request refused as a whole with its own problem code, such as an entry of a
// batch answered already_exists: the entry names that code in its problem, which a screen words as it words the problem itself.
func Refused(pointer, problem, detail string) FieldError {
	return FieldError{Pointer: pointer, Code: FieldInvalid, Detail: detail, Reason: ReasonRefused, Problem: problem}
}

// UnitOf is the unit the API names; ok is false for a name not in the list.
func UnitOf(name string) (Unit, bool) {
	for _, u := range Units() {
		if u.name == name {
			return u, true
		}
	}
	return Unit{}, false
}

// ReasonOf is the reason the API names; ok is false for a key not in the list.
func ReasonOf(key string) (Reason, bool) {
	for _, r := range Reasons() {
		if r.key == key {
			return r, true
		}
	}
	return Reason{}, false
}

// Saying is the entry with another English detail: a sentence that names the bound in the caller's words ("A file has at most 32
// coordinates."). The parameters a screen words it with stay.
func (f FieldError) Saying(detail string) FieldError {
	f.Detail = detail
	return f
}

// OfRepository is the entry with the repository whose packages have no path, on a refused path pattern (authorization.md Q-AUTHZ-343).
func (f FieldError) OfRepository(repo string) FieldError {
	f.Repository = repo
	return f
}

// Naming is the entry with the names of the keys it refuses, by which a person recognises them (formats/rpm.md Q-RPM-1870).
func (f FieldError) Naming(names []string) FieldError {
	f.Names = names
	return f
}

// Answering is the entry of a refusal whose own problem code the contract names (reserved_name, secret_value_required …): a validator
// that collects entries answers with that code at the top instead of validation_failed ([FieldError.Answers]). The code is not part of
// the entry's JSON.
func (f FieldError) Answering(problem string) FieldError {
	f.answers = problem
	return f
}

// Answers is the problem code the entry was made [FieldError.Answering] with, "" for an entry that leaves the code to its validator.
func (f FieldError) Answers() string { return f.answers }

// Rule is the one word that names what the entry refuses: the problem code of a member refused as a whole ([Refused]), the reason of
// any other entry of invalid_value, the code of the rest.
func (f FieldError) Rule() string {
	if f.Code == FieldInvalid && f.Reason == ReasonRefused {
		return f.Problem
	}
	if f.Code == FieldInvalid {
		return f.Reason.key
	}
	return f.Code.key
}

// WithPointer is the entry at another pointer: a validator that checks a member below its place prefixes the place.
func (f FieldError) WithPointer(pointer string) FieldError {
	f.Pointer = pointer
	return f
}

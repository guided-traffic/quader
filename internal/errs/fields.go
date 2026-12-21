package errs

import (
	"strconv"
	"strings"
)

// The field codes a screen words in its reader's language from the entry's own members (api-and-ui.md R-API-009, Q-ARCH-1499): the
// code is the kind of the refusal and its members are its parameters, so a screen never shows the English detail as a field's
// sentence. They are made by the constructors below only; the census of fields_test.go refuses any other site that writes one.
const (
	// FieldRequired: a member is missing or empty. It has no parameter: the screen says it with the field's name.
	FieldRequired = "required"
	// FieldNotOneOf: a value outside a closed list; the member allowed lists the values the member takes.
	FieldNotOneOf = "not_one_of"
	// FieldOutOfRange: a number, a length or a count outside its bounds; the members min and max (either may be absent) and unit.
	FieldOutOfRange = "out_of_range"
	// FieldDuplicate: a value a list holds twice, or that another entry of its kind holds already.
	FieldDuplicate = "duplicate"
	// FieldInvalid: a value refused for a reason of the closed list [Reason]; the member reason names it.
	FieldInvalid = "invalid_value"
)

// FieldCodes lists the field codes a screen words from the entry's members, in the order of the enum `FieldCode` of api/openapi.yaml.
func FieldCodes() []string {
	return []string{FieldRequired, FieldNotOneOf, FieldOutOfRange, FieldDuplicate, FieldInvalid}
}

// Unit is what the bounds of an out_of_range entry count, from a closed list that a screen words ("characters", "entries"); it is
// made in this file only.
type Unit struct{ name, words string }

// String is the unit as the API answers it: "characters".
func (u Unit) String() string { return u.name }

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
	ReasonUnknown          = Reason{"unknown"}             // names something that does not exist where the member looks
	ReasonNotForKind       = Reason{"not_for_kind"}        // the member does not apply to the kind or mode the request chose
	ReasonNeedsOther       = Reason{"needs_other"}         // the value needs another member set, which the detail names
	ReasonOneOfTwo         = Reason{"one_of_two"}          // at least one of two members must be set or true
	ReasonWeakKey          = Reason{"weak_key"}            // a key too weak to be trusted: RSA below 2048 bits
	ReasonOwnProject       = Reason{"own_project"}         // a project's provisioning choice names its own project only
	ReasonFixedValue       = Reason{"fixed_value"}         // the member takes one value only, which the detail names
	ReasonWellKnown        = Reason{"well_known"}          // the address of a well-known registry, which has its own choice already
	ReasonCredentialHost   = Reason{"credential_host"}     // a credential would be sent to a host the remote does not trust with it
	ReasonUnreadable       = Reason{"unreadable"}          // a section the request may not read or write
	ReasonNoVersionInRange = Reason{"no_version_in_range"} // a version range that holds no version
	ReasonCountry          = Reason{"country"}             // a country as two capital letters (ISO 3166)
	ReasonURI              = Reason{"uri"}                 // an absolute URI with a host and without user information
	ReasonEmail            = Reason{"email"}               // an e-mail address
	ReasonHTTPSOrigin      = Reason{"https_origin"}        // an https origin, https://host[:port], and nothing more
	ReasonQuaderHost       = Reason{"quader_host"}         // a host of Quader or one below it, where a client's credential would go
	ReasonTrustedRoot      = Reason{"trusted_root"}        // a Sigstore trusted_root.json that reads and names its authorities
	ReasonExpired          = Reason{"expired"}             // a certificate or key that has expired
	ReasonNoWorker         = Reason{"no_worker"}           // no worker runs the queue, so there is nothing to choose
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
		ReasonHeaderValue, ReasonRegexp, ReasonPublicKey, ReasonCertificate, ReasonJSONObject, ReasonCron, ReasonHost, ReasonPattern,
		ReasonPrincipal, ReasonMediaType, ReasonNumber, ReasonPath, ReasonSyntax,
		ReasonUnknown, ReasonNotForKind, ReasonNeedsOther, ReasonOneOfTwo, ReasonWeakKey, ReasonOwnProject, ReasonFixedValue,
		ReasonWellKnown, ReasonCredentialHost, ReasonUnreadable, ReasonNoVersionInRange, ReasonCountry, ReasonURI, ReasonEmail,
		ReasonHTTPSOrigin, ReasonQuaderHost, ReasonTrustedRoot, ReasonExpired, ReasonNoWorker,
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
	return FieldError{Pointer: pointer, Code: FieldOutOfRange, Detail: detail, Min: lo, Max: hi, Unit: unit.name}
}

// Duplicate is the entry of a value a list holds twice, or that another entry of its kind holds; detail says which.
func Duplicate(pointer, detail string) FieldError {
	return FieldError{Pointer: pointer, Code: FieldDuplicate, Detail: detail}
}

// InvalidValue is the entry of a value refused for reason; detail is the English sentence for a client and a script, which a screen shows
// under its technical details only.
func InvalidValue(pointer string, reason Reason, detail string) FieldError {
	return FieldError{Pointer: pointer, Code: FieldInvalid, Detail: detail, Reason: reason.key}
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

// WithPointer is the entry at another pointer: a validator that checks a member below its place prefixes the place.
func (f FieldError) WithPointer(pointer string) FieldError {
	f.Pointer = pointer
	return f
}

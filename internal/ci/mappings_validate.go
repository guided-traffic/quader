package ci

import (
	"errors"
	"fmt"
	"slices"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/ci/reason"
	"github.com/guided-traffic/quader/internal/errs"
)

// The shape rules of a mapping and the answer to a rule violation (R-CI-009, R-CI-019, Q-CI-30). The
// functions here are pure; the rules that need the database are in mappings_bind.go and
// mappings_write.go.

// namedMappingCodes are the rules the specification names by their code (R-CI-010 to R-CI-014, R-CI-019,
// Q-CI-26): such a violation is also the problem's `code`, and the first of them decides it. Any other
// violation (invalid_name, out_of_range, immutable, invalid_pattern, …) answers
// validation_failed (Q-CI-30). A function, not a package variable (R-ARCH-032).
func namedMappingCodes() []string {
	return []string{
		errs.CodePinRequired, errs.CodeCatchAllCondition, errs.CodeUnprotectedWrite, errs.CodeUnpinnedWrite,
		errs.CodeActionNotAllowed, errs.CodeEmptyGrant, errs.CodeTemplateInvalid, errs.CodeTemplateUnanchored,
		errs.CodeConditionInvalid, errs.CodeUnconfirmedWriteUnpinned,
		errs.CodeEveryJobOnPublicIssuer, errs.CodeEveryJobReadOnly, errs.CodeEveryJobTierOnly,
		errs.CodeGroupsNotAllowedInProject, errs.CodePolicyOutsideProject, errs.CodeRepositoryOutsideProject,
		errs.CodeUnknownPolicy, errs.CodeUnknownGroup, errs.CodeMappingLimitReached, errs.CodeIssuerNotAvailable,
		errs.CodeDerivedGrantNotAllowedInTier, errs.CodeUnknownServiceAccount, errs.CodeUnknownLoginProvider,
		errs.CodeLoginProviderIssuerMismatch, errs.CodeClaimGroupsOnPublicIssuer, errs.CodeClaimGroupsAllowedUnanchored,
	}
}

// mappingViolation builds the 422 of a list of field errors in the shape of the rest of the management
// API (R-API-009, Q-CI-30): errors[] lists every violation with its pointer and code, and a named rule is
// also the problem's `code`.
func mappingViolation(fields []errs.FieldError) error {
	if len(fields) == 0 {
		return nil
	}
	code, detail := errs.CodeValidation, fields[0].Detail
	if len(fields) > 1 {
		detail = fmt.Sprintf("%d fields are invalid.", len(fields))
	}
	for _, f := range fields {
		if f.Answers() != "" {
			code, detail = f.Answers(), f.Detail
			break
		}
	}
	return errs.E(errs.Invalid, code, detail, errs.WithFields(fields...))
}

// RefusalOfClaims is the 422 a save answers for the refusal of the claim engine, a field error at its pointer; any other error is returned
// as it is.
func RefusalOfClaims(err error) error {
	var ce *claims.Error
	if errors.As(err, &ce) {
		return mappingViolation([]errs.FieldError{FieldOfClaims(ce)})
	}
	return err
}

// FieldOfClaims is the entry of the claim engine's refusal: a pattern or a value that does not read is the entry of its rule; a rule that the
// specification names by its code (namedMappingCodes) answers with it at the top; a grant beyond a delegation or beyond the author's
// own rights is the member refused with that code, which a screen words as that problem. The engine refuses with no other reason
// at a save (TestR_API_009_EveryRefusalOfTheClaimEngineHasAnEntry): its other reasons are the exchange's (a render, a scope), and one
// of them would read as a member whose writing the detail names.
func FieldOfClaims(ce *claims.Error) errs.FieldError {
	switch ce.Reason {
	case reason.InvalidPattern:
		return errs.InvalidValue(ce.Pointer, errs.ReasonPattern, ce.Detail)
	case reason.InvalidValue:
		return errs.InvalidValue(ce.Pointer, errs.ReasonSyntax, ce.Detail)
	case reason.OutsideDelegation:
		return errs.Refused(ce.Pointer, errs.CodeOutsideDelegation, ce.Detail)
	case reason.OutsideOwnRights:
		return errs.Refused(ce.Pointer, errs.CodeOutsideOwnRights, ce.Detail)
	}
	if slices.Contains(namedMappingCodes(), string(ce.Reason)) {
		return named(ce.Pointer, ce.Reason, ce.Detail)
	}
	return errs.InvalidValue(ce.Pointer, errs.ReasonSyntax, ce.Detail)
}

// maxMappingPriority is the largest priority (R-CI-009).
const maxMappingPriority = 1000000

// shapeFields are the violations of a mapping input that need neither the issuer nor the database: the
// name, the priority, the description and the lifetime. The rules of the condition and the grants are
// claims.Check's.
func (s *MappingService) shapeFields(in MappingInput) []errs.FieldError {
	var fe []errs.FieldError
	if !issuerNamePattern.MatchString(in.Name) {
		fe = append(fe, field("/name", errs.ReasonName, "The name matches ^[a-z0-9][a-z0-9._-]{1,63}$."))
	}
	if in.Priority < 1 || in.Priority > maxMappingPriority {
		fe = append(fe, errs.Between("/priority", 1, maxMappingPriority, errs.UnitNumber))
	}
	if utf8.RuneCountInString(in.Description) > maxDescription {
		fe = append(fe, errs.AtMost("/description", 1024, errs.UnitCharacters))
	}
	fe = append(fe, labelFields(in.Labels)...)
	if in.MaxTTLSeconds != nil {
		// The floor is ci.token.min_ttl (R-CI-016, Q-CI-47): a bound below it would refuse every exchange the mapping
		// owns with ttl_below_minimum, or give a contribution shorter than any token is worth.
		limit := int64(s.o.Config.Token.MaxTTL.Seconds())
		floor := max(int64(s.o.Config.Token.MinTTL.Seconds()), 1)
		if *in.MaxTTLSeconds < floor || *in.MaxTTLSeconds > limit {
			fe = append(fe, errs.Between("/maxTtlSeconds", floor, limit, errs.UnitSeconds).Saying(
				fmt.Sprintf("maxTtlSeconds is between ci.token.min_ttl (%d seconds) and ci.token.max_ttl (%d seconds).", floor, limit)))
		}
	}
	return fe
}

// The bounds of a mapping's labels (R-CI-038, Q-CI-84): the column's check holds the same.
const (
	maxLabels      = 16
	maxLabelLength = 256
)

// labelFields refuses labels beyond their bounds: at most 16 entries, each key and text 1 to 256 characters.
func labelFields(labels map[string]string) []errs.FieldError {
	if len(labels) > maxLabels {
		return []errs.FieldError{errs.AtMost("/labels", maxLabels, errs.UnitEntries)}
	}
	for k, v := range labels {
		if n, m := utf8.RuneCountInString(k), utf8.RuneCountInString(v); n < 1 || n > maxLabelLength || m < 1 || m > maxLabelLength {
			return []errs.FieldError{errs.Between("/labels", 1, maxLabelLength, errs.UnitCharacters).Saying(
				fmt.Sprintf("A label's value and text have 1 to %d characters each.", maxLabelLength))}
		}
	}
	return nil
}

// withDefaults fills the defaults of a mapping (R-CI-009): enabled, options
// deny and false. A PUT is a full replacement, so an omitted member takes its default.
func withDefaults(in MappingInput) (enabled bool, opts claims.Options) {
	enabled = in.Enabled == nil || *in.Enabled
	if in.Options != nil {
		opts = *in.Options
	}
	return enabled, opts
}

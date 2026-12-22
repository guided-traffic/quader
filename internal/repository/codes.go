package repository

// Codes of other areas that the validation reports. They are registered by the
// areas that own them (invalid_pattern by authz, reserved_name by api); the
// repository package names them as strings so that it does not depend on which
// area lands first. The codes of this area are the errs.Code constants; a refused
// value of a closed list, a range or a rule is made by errs.NotOneOf, errs.Between,
// errs.InvalidValue and their kin (R-API-009).
const (
	codeInvalidPattern = "invalid_pattern"
	codeReservedName   = "reserved_name"
)

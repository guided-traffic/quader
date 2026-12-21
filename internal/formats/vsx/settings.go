package vsx

import (
	_ "embed" // the settings schema
)

// settingsSchema is the JSON Schema 2020-12 of the vsx member of a repository document (R-VSX-022). The repository service validates the
// member against it when a document is written, and GET /api/v1/formats serves it to the repository's form. The filter that holds a
// version back by it is VSX-7's (filter.go).
//
//go:embed settings.schema.json
var settingsSchema []byte

// DefaultMinimumReleaseAge is the value in the field of vsx.minimumReleaseAge, in days (Q-VSX-19): the schema's default.
const DefaultMinimumReleaseAge = 7

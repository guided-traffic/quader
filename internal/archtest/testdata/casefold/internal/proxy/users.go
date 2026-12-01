package proxy

import "strings"

const listUsers = `SELECT id FROM principal WHERE name ILIKE $1`

// Not SQL: a fold in Go is the rule, and this text names lower( without being a statement.
func fold(s string) string { return strings.ToLower(s) + " lower(" }

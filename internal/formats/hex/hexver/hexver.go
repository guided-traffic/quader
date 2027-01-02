// Package hexver holds the names, versions and requirements of Hex packages (R-HEX-003, Q-HEX-15 of docs/spec/formats/hex.md).
//
// A new name is hex.pm's rule (hexpm/hexpm at 288b29d6f772, lib/hexpm/repository/package.ex): 2 to 63 bytes of [a-z][a-z0-9_]* that
// do not end with "_" ([ValidName]), and none of hex.pm's reserved names ([Reserved], [CheckNewName], Q-HEX-52). A name already
// published may be of an older rule that admitted upper-case letters and a "_" at the end ([ValidLegacyName], Q-HEX-53): a route
// and a remote read it, a publish never makes one.
//
// A version and a requirement are Elixir's Version and Version.Requirement as Elixir 1.20.5 reads them (elixir-lang/elixir at the
// tag v1.20.5, commit 4a28692668be, lib/elixir/lib/version.ex): the same grammar, the same order and the same matching, ported
// function by function. A release's version is held to hex.pm's rule besides ([CheckRelease], Q-HEX-50), and a requirement to what
// Hex's client reads and hex.pm accepts ([ParseRequirement], Q-HEX-51).
//
// The package is a leaf: it imports the standard library only.
package hexver

import "errors"

var (
	// ErrName is returned for a name outside hex.pm's rule and for a reserved name.
	ErrName = errors.New("the name is no Hex package name")
	// ErrApp is returned for an app outside the rule of ValidApp.
	ErrApp = errors.New("the name is no OTP application's name")
	// ErrVersion is returned for a string that is no version Elixir's Version reads, and for a release's version outside
	// hex.pm's rule.
	ErrVersion = errors.New("the version is no Hex version")
	// ErrRequirement is returned for a string that is no requirement Elixir's Version.Requirement reads, and for one Hex's client
	// does not read.
	ErrRequirement = errors.New("the requirement is no Hex requirement")
)

// short cuts a string the caller sent to a length an error can repeat.
func short(s string) string {
	const n = 64
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

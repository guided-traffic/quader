// Package refs holds Conan's recipe references (formats/conan.md R-CONAN-003, Q-CONAN-8, Q-CONAN-18) as Conan 2.35.0 reads, checks and
// matches them (RecipeReference of conan/api/model/refs.py and the reference server's conans/server/service/v2/search.py at the tag
// 2.35.0): a reference is name/version with an optional @user or @user/channel; in a path its four segments stand with "_" for a
// missing user and channel. Quader's package is the name and its version the rest, version[@user[/channel]].
//
// It is a leaf: it imports errs, internal/formats/versionkey, internal/formats/conan/version and the standard library only.
package refs

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/conan/version"
	"github.com/guided-traffic/quader/internal/formats/versionkey"
)

// MaxLength is the longest reference, name/version@user/channel, Conan's bound.
const MaxLength = 200

// None is the path segment of a missing user or channel.
const None = "_"

// Ref is a recipe reference without its revision. User and Channel are empty when the reference has none; a channel needs a user.
type Ref struct {
	Name, Version, User, Channel string
}

// New checks the parts of a reference against Conan's validate_ref: the whole in lower case and at most [MaxLength] characters, and
// name, version and the user and channel given each of ^[a-z0-9_][a-z0-9_+.-]{1,100}$. A channel without a user is refused, as
// Conan cannot write one. The error is 400 conan_invalid_reference naming the part.
func New(name, ver, user, channel string) (Ref, error) {
	r := Ref{Name: name, Version: ver, User: user, Channel: channel}
	if why := r.rule(); why != "" {
		return Ref{}, errs.E(errs.Invalid, errs.CodeConanInvalidReference,
			fmt.Sprintf("The reference %q is refused: %s.", short(r.String()), why))
	}
	return r, nil
}

func (r Ref) rule() string {
	s := r.String()
	switch {
	case s != strings.ToLower(s):
		return "Conan references are all lower case"
	case len(s) > MaxLength:
		return fmt.Sprintf("it is longer than %d characters", MaxLength)
	case r.Channel != "" && r.User == "":
		return "it has a channel without a user"
	}
	for _, p := range [...]struct{ what, value string }{
		{"name", r.Name}, {"version", r.Version}, {"user", r.User}, {"channel", r.Channel},
	} {
		if (p.what == "name" || p.what == "version" || p.value != "") && !part(p.value) {
			return fmt.Sprintf("the %s %q is not 2 to 101 of a-z, 0-9, _, +, . and -, starting with a-z, 0-9 or _", p.what, short(p.value))
		}
	}
	return ""
}

// part is ^[a-z0-9_][a-z0-9_+.-]{1,100}$.
func part(s string) bool {
	if len(s) < 2 || len(s) > 101 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if !nameChar(rune(s[i])) || i == 0 && (s[0] == '+' || s[0] == '.' || s[0] == '-') {
			return false
		}
	}
	return true
}

// nameChar reports a character of [a-z0-9_+.-].
func nameChar(c rune) bool {
	return c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_' || c == '+' || c == '.' || c == '-'
}

// FromPath reads the four segments of a reference in a route, name/version/user/channel, "_" for a missing user and channel; an empty
// segment is refused.
func FromPath(name, ver, user, channel string) (Ref, error) {
	if user == "" || channel == "" {
		return Ref{}, notReference(name + "/" + ver + "/" + user + "/" + channel)
	}
	return New(name, ver, noneToEmpty(user), noneToEmpty(channel))
}

func noneToEmpty(s string) string {
	if s == None {
		return ""
	}
	return s
}

// Parse reads a reference as Conan's RecipeReference.loads does, name/version[@user[/channel]], "@" alone after the version or "/"
// alone after the user meaning none, and checks it with [New]: "_" is no user or channel of a reference a person writes (Conan refuses
// it since 2.x).
func Parse(s string) (Ref, error) {
	name, text, ok := strings.Cut(s, "/")
	if !ok || name == "" {
		return Ref{}, notReference(s)
	}
	return ParseVersionText(name, text)
}

// ParseResult reads a reference of a recipe search's answer, where a remote may write a missing user and channel as "_"
// (zlib/1.3.1@_/_), as the client reads it (RestV2Methods.search).
func ParseResult(s string) (Ref, error) {
	name, text, ok := strings.Cut(s, "/")
	if !ok || name == "" {
		return Ref{}, notReference(s)
	}
	ver, user, channel, ok := splitVersionText(text)
	if !ok {
		return Ref{}, notReference(s)
	}
	return New(name, ver, noneToEmpty(user), noneToEmpty(channel))
}

// ParseVersionText reads Quader's version of a package back into its reference, the inverse of [Ref.VersionText].
func ParseVersionText(name, text string) (Ref, error) {
	ver, user, channel, ok := splitVersionText(text)
	if !ok {
		return Ref{}, notReference(name + "/" + text)
	}
	return New(name, ver, user, channel)
}

// splitVersionText splits version[@user[/channel]]; ok is false for an empty version.
func splitVersionText(text string) (ver, user, channel string, ok bool) {
	ver, uc, _ := strings.Cut(text, "@")
	user, channel, _ = strings.Cut(uc, "/")
	return ver, user, channel, ver != ""
}

func notReference(s string) *errs.Error {
	return errs.E(errs.Invalid, errs.CodeConanInvalidReference,
		fmt.Sprintf("The reference %q is refused: it is not name/version[@user[/channel]].", short(s)))
}

// String is the reference as Conan writes it and Quader answers it: name/version, then @user and /channel where given.
func (r Ref) String() string { return r.Name + "/" + r.VersionText() }

// Path is the reference's four segments in a route and in storage, "_" for a missing user and channel.
func (r Ref) Path() string {
	return r.Name + "/" + r.Version + "/" + emptyToNone(r.User) + "/" + emptyToNone(r.Channel)
}

func emptyToNone(s string) string {
	if s == "" {
		return None
	}
	return s
}

// VersionText is Quader's version of the reference (Q-CONAN-8): the version, then @user and /channel where given.
func (r Ref) VersionText() string {
	s := r.Version
	if r.User != "" {
		s += "@" + r.User
	}
	if r.Channel != "" {
		s += "/" + r.Channel
	}
	return s
}

// VersionKey is the stored sort key of a version text (api-and-ui.md Q-API-429): Conan's version order of the version, then the user
// and the channel as text, as Conan orders the references of a name; a text whose parts break the rule of [New] sorts before every
// version.
func VersionKey(text string) []byte {
	ver, user, channel, ok := splitVersionText(text)
	if !ok || !part(ver) || user != "" && !part(user) || channel != "" && !part(channel) || channel != "" && user == "" {
		return versionkey.Of(nil, false, text)
	}
	k := version.Order(version.Parse(ver))
	k = versionkey.Text(versionkey.Text(k, user), channel)
	return versionkey.Of(k, true, text)
}

// CompareVersionTexts orders two version texts by [VersionKey].
func CompareVersionTexts(a, b string) int { return bytes.Compare(VersionKey(a), VersionKey(b)) }

// short cuts a string the caller sent to a length an error detail can repeat.
func short(s string) string {
	if len(s) > 80 {
		return s[:80] + "…"
	}
	return s
}

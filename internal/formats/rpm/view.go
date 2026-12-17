package rpm

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmver"
	"github.com/guided-traffic/quader/internal/formats/versionkey"
)

// The package screens of the format (R-RPM-026, package RPM-11 adds the details): a version row is keyed by its <EVR> and ordered by
// rpm's order (R-RPM-004).

// View is the format's part of the package screens.
func (f *Format) View() formats.ViewAdapter { return viewAdapter{} }

type viewAdapter struct{}

var _ formats.ViewAdapter = viewAdapter{}

// Compare orders versions as rpm orders packages: epoch, then version, then release (R-RPM-004).
func (viewAdapter) Compare(a, b string) int {
	return rpmver.CompareEVR(rpmver.ParseEVR(a), rpmver.ParseEVR(b))
}

// SortKey is the stored key of a version (sortKey).
func (viewAdapter) SortKey(v string) []byte { return sortKey(v) }

// Prerelease is false for every version: dnf installs the highest version a root lists, a `~rc1` included, so no version is passed
// over.
func (viewAdapter) Prerelease(string) bool { return false }

// Stored lists the versions a local repository serves of a package: those with a live file, the newest upload first.
func (viewAdapter) Stored(ctx context.Context, ports formats.DataPorts, q formats.StoredQuery) (formats.Stored, error) {
	if q.Repo.Class != formats.Local || q.Limit <= 0 {
		return formats.Stored{}, nil
	}
	st, err := hostPort(ports)
	if err != nil {
		return formats.Stored{}, err
	}
	vs, err := st.StoredVersions(ctx, q.Repo.ID, q.Package, q.Limit)
	return formats.Stored{Versions: vs}, err
}

// Withheld names none: a version the format does not serve has no live file.
func (viewAdapter) Withheld(context.Context, formats.DataPorts, []string) ([]formats.VersionID, error) {
	return nil, nil
}

// Find has nothing to search beyond the name until the details of package RPM-11.
func (viewAdapter) Find(context.Context, formats.DataPorts, formats.ViewFind, int) ([]formats.VersionID, error) {
	return nil, nil
}

// Describe adds nothing to the generic rows until the details of package RPM-11.
func (viewAdapter) Describe(_ context.Context, _ formats.DataPorts, vs []formats.ViewVersion, _ formats.ViewFields, _ func(string) bool) (map[formats.VersionID]formats.ViewData, error) {
	out := make(map[formats.VersionID]formats.ViewData, len(vs))
	for _, v := range vs {
		out[v.ID] = formats.ViewData{}
	}
	return out, nil
}

// The classes of a token of rpmvercmp in the order Compare gives them (R-RPM-004): `~` before anything, the end of a part before `^`,
// `^` before anything but the end, letters before digits.
const (
	classTilde byte = iota
	classEnd
	classCaret
	classLetters
	classDigits
)

// sortKey is the stored sort key of an <EVR> (api-and-ui.md R-API-029, Q-API-429): bytes.Compare of the keys of two versions has the
// sign of Compare wherever Compare is not zero. The encoding is the epoch as a number, then the tokens of the version and of the release,
// each its class byte and, for letters and digits, its value, and the class of the end after each part. Every string is a version rpm
// orders, so no key is versionkey.NotVersion.
func sortKey(v string) []byte {
	e := rpmver.ParseEVR(v)
	k := versionkey.Number(nil, trimZeros(e.Epoch))
	k = appendTokens(k, e.Version)
	k = appendTokens(k, e.Release)
	return versionkey.Of(k, true, v)
}

// appendTokens appends the tokens of one part as rpmvercmp splits it: every byte that is no ASCII letter, digit, `~` or `^` separates
// and is no token; a run of digits is a number without its leading zeros, a run of letters its bytes.
func appendTokens(k []byte, s string) []byte {
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c == '~':
			k = append(k, classTilde)
			i++
		case c == '^':
			k = append(k, classCaret)
			i++
		case isDigit(c):
			j := i
			for j < len(s) && isDigit(s[j]) {
				j++
			}
			k = versionkey.Number(append(k, classDigits), trimZeros(s[i:j]))
			i = j
		case isLetter(c):
			j := i
			for j < len(s) && isLetter(s[j]) {
				j++
			}
			k = versionkey.Text(append(k, classLetters), s[i:j])
			i = j
		default:
			i++
		}
	}
	return append(k, classEnd)
}

func trimZeros(s string) string {
	for len(s) > 0 && s[0] == '0' {
		s = s[1:]
	}
	return s
}

func isDigit(c byte) bool  { return c >= '0' && c <= '9' }
func isLetter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

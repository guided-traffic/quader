package hex

import (
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/hex/etf"
	"github.com/guided-traffic/quader/internal/formats/hex/hexver"
	"github.com/guided-traffic/quader/internal/formats/hex/registry"
	"github.com/guided-traffic/quader/internal/formats/hex/rows"
)

// A release is retired as a whole (R-HEX-014): it stays in its Package and its tarball stays served, Mix warns of it and `mix hex.audit`
// fails on it. `mix hex.retire` and the platform's yank of a version (api-and-ui.md R-API-085) are one operation. Hex's retirement is a
// reason of five and a message, the platform's yank one text: the text of a retirement with the reason other is its message, that of any
// other "<reason>: <message>", read back the same way (Q-HEX-62).

var _ formats.Yanker = (*Format)(nil)

// reasons are the words of Hex's reasons, by their number (registry.RetirementReason).
var reasons = [...]string{
	registry.RetiredOther: "other", registry.RetiredInvalid: "invalid", registry.RetiredSecurity: "security",
	registry.RetiredDeprecated: "deprecated", registry.RetiredRenamed: "renamed",
}

// The message of a retirement a client sends, in characters: hex.pm's rule. Package carries no more of a longer one the platform's yank
// set.
const (
	minRetireMessage = 3
	maxRetireMessage = 140
)

// reasonWord is a reason's word; one Hex added later reads as other.
func reasonWord(reason int32) string {
	if reason < 0 || int(reason) >= len(reasons) {
		return reasons[registry.RetiredOther]
	}
	return reasons[reason]
}

// yankText is a retirement as the platform's yank reads it (Q-HEX-62).
func yankText(r rows.Retirement) string {
	word := reasonWord(r.Reason)
	switch {
	case word == reasons[registry.RetiredOther]:
		return r.Message
	case r.Message == "":
		return word
	}
	return word + ": " + r.Message
}

// retirementOf is the retirement of a yank's text: yankText read back, and the reason other with the text for any other text.
func retirementOf(text string) rows.Retirement {
	if word, message, ok := strings.Cut(text, ": "); ok && message != "" {
		if i := slices.Index(reasons[:], word); i > int(registry.RetiredOther) {
			return rows.Retirement{Reason: int32(i), Message: message} //nolint:gosec // G115: an index of five reasons
		}
	}
	return rows.Retirement{Reason: int32(registry.RetiredOther), Message: text}
}

// clientMessage is a retirement's message as a client is handed it: its first 140 characters (R-HEX-014).
func clientMessage(s string) string {
	if utf8.RuneCountInString(s) <= maxRetireMessage {
		return s
	}
	return string([]rune(s)[:maxRetireMessage])
}

// Yank retires, changes the retirement of or unretires one release of a local repository (R-API-085, R-HEX-014).
func (f *Format) Yank(ctx context.Context, rq *formats.Request, c formats.YankChange) (*formats.Yank, bool, error) {
	if c.Yank == nil {
		changed, err := f.retire(ctx, rq, c.Package, c.Version, nil)
		return nil, changed, err
	}
	r := retirementOf(c.Yank.Reason)
	changed, err := f.retire(ctx, rq, c.Package, c.Version, &r)
	if err != nil {
		return nil, false, err
	}
	return &formats.Yank{Reason: yankText(r)}, changed, nil
}

// handleRetire is POST api/packages/<name>/releases/<version>/retire, `mix hex.retire` with {"reason", "message"} as a term, and DELETE
// of the same path, `mix hex.retire --unretire` (R-HEX-014): 204, also when the release already is in that state. A retired release
// takes the new retirement, as hex.pm's does.
func (f *Format) handleRetire(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	rq, err := writeTarget(ctx, rq)
	if err != nil {
		return err
	}
	l := parsePath(rq.Path.Path)
	var r *rows.Retirement
	if rq.Route.Name == routeRetire {
		// Decided before the body is read, as retire decides it.
		if err := rq.Host.Authorize(ctx, rq, retireTarget(l.name, l.version)); err != nil {
			return err
		}
		read, err := readRetirement(rq.Body)
		if err != nil {
			return err
		}
		r = &read
	}
	if _, err := f.retire(ctx, rq, l.name, l.version, r); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// readRetirement reads the body of a retire within R-HEX-008's bounds: a map with a reason of Hex's five and a message of 3 to 140
// characters, which may be left out (hex.pm's rule); a member the client's map holds besides is passed over.
func readRetirement(body io.Reader) (rows.Retirement, error) {
	m, err := readTerm(body)
	if err != nil {
		return rows.Retirement{}, err
	}
	word, _ := textOf(m, "reason")
	i := slices.Index(reasons[:], word)
	if i < 0 {
		return rows.Retirement{}, refused(errs.CodeValidation, fieldReason, "The reason is one of "+strings.Join(reasons[:], ", ")+".", nil)
	}
	message, ok := textOf(m, "message")
	if n := utf8.RuneCountInString(message); !ok || (n > 0 && n < minRetireMessage) || n > maxRetireMessage || !utf8.ValidString(message) ||
		strings.ContainsRune(message, 0) {
		return rows.Retirement{}, refused(errs.CodeValidation, fieldMessage, "The message is a text of "+strconv.Itoa(minRetireMessage)+
			" to "+strconv.Itoa(maxRetireMessage)+" characters.", nil)
	}
	return rows.Retirement{Reason: int32(i), Message: message}, nil //nolint:gosec // G115: an index of five reasons
}

// textOf is the value of a map's binary key as a text: a binary or an atom; "" and true for a key left out or nil.
func textOf(m etf.Map, key string) (string, bool) {
	v, ok := m.Get(key)
	if !ok {
		return "", true
	}
	switch v := v.(type) {
	case string:
		return v, true
	case etf.Atom:
		if v == "nil" {
			return "", true
		}
		return string(v), true
	}
	return "", false
}

// readTerm reads a request's term body (R-HEX-008): at most 64 KiB, a map.
func readTerm(body io.Reader) (etf.Map, error) {
	lim := etf.DefaultLimits()
	if body == nil {
		body = http.NoBody
	}
	b, err := io.ReadAll(io.LimitReader(body, int64(lim.MaxBytes)+1))
	if err != nil {
		return nil, ioError(err)
	}
	if len(b) > lim.MaxBytes {
		return nil, errs.E(errs.TooLarge, errs.CodeTooLarge, "The body is larger than "+strconv.Itoa(lim.MaxBytes)+" bytes.",
			errs.WithBound(errs.BoundHexTermBytes, int64(lim.MaxBytes), int64(len(b))))
	}
	v, err := etf.Decode(b, lim)
	if err != nil {
		return nil, errs.E(errs.Invalid, errs.CodeInvalid, "The body is no Erlang term Quader reads: "+err.Error()+".", errs.WithCause(err))
	}
	m, ok := v.(etf.Map)
	if !ok {
		return nil, errs.E(errs.Invalid, errs.CodeInvalid, "The body is no map.", errs.WithCause(errors.New("a term of another kind")))
	}
	return m, nil
}

// retireTarget is the decision of a retirement: deploy on the release.
func retireTarget(name, version string) formats.Target {
	return formats.Target{Package: name, Version: version, Path: TarballPath(name, version), Actions: []formats.Action{formats.ActionDeploy}}
}

// retire sets the retirement of a release, nil for none: deploy on the release and the package's ownership (R-AUTHZ-018), a release the
// repository does not serve answered as missing, then under the package's lock the row, the package's revision and the audit event in
// one transaction. A change that changes nothing writes and records nothing.
func (f *Format) retire(ctx context.Context, rq *formats.Request, name, version string, r *rows.Retirement) (changed bool, err error) {
	if hexver.ValidLegacyName(name) != nil || !validVersion(version) {
		return false, noRelease(short(name), short(version))
	}
	target := retireTarget(name, version)
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return false, err
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return false, err
	}
	repo := rq.RepoRef()
	if _, err := served(ctx, st, nil, repo.ID, name, version); err != nil {
		return false, err
	}
	err = rq.Host.Write(ctx, rq, func(tx formats.Tx, pw formats.PackageWriter) error {
		changed = false
		pkg, _, err := pw.EnsureLocked(ctx, repo, name, name)
		if err != nil {
			return err
		}
		if err := pw.Claim(ctx, target, formats.OwnershipWrite{}); err != nil {
			return err
		}
		held, err := served(ctx, st, tx, repo.ID, name, version)
		if err != nil {
			return err
		}
		if sameRetirement(held.Retired, r) {
			return nil
		}
		c := rows.RetireChange{RepoID: repo.ID, RepoKey: rq.Repo.Name.String(), Actor: rq.Subject.ID, Name: name, Version: version, Retired: r}
		if r != nil {
			c.Text = yankText(*r)
		}
		if err := st.SetRetirement(ctx, tx, c); err != nil {
			return err
		}
		changed = true
		_, _, err = pw.BumpRevision(ctx, pkg)
		return err
	})
	return changed && err == nil, err
}

// sameRetirement reports whether two retirements are the same, nil for none.
func sameRetirement(a, b *rows.Retirement) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// served reads the row of a release the repository serves; 404 for one it does not hold or holds in the trash.
func served(ctx context.Context, st Store, tx formats.Tx, repoID int64, name, version string) (rows.Held, error) {
	held, found, err := st.Release(ctx, tx, repoID, name, version)
	switch {
	case err != nil:
		return rows.Held{}, err
	case !found || !held.Live():
		return rows.Held{}, noRelease(name, version)
	}
	return held, nil
}

// Package hopmark is the loop mark of the requests Quader sends to the upstream of a remote repository
// (repositories-and-proxy.md R-REPO-025): every such request carries a Via entry that names the installation, after the
// marks of the client request that caused it. A request that carries the installation's own mark left it for a remote's
// upstream: a local repository serves it, and where it would go upstream again it is refused with 502 upstream_loop
// ([Self.Refuse]: before a remote's fetch joins a flight, and before any upstream request it would cause is sent). The edge
// refuses a request that names more installations than [MaxHops]. A remote whose url leads back to a remote of the
// installation, directly or through other installations, so ends at its second hop with an answer instead of at a timeout,
// and a remote whose url is a local repository of the installation serves.
//
// The mark is a pseudonym derived from the installation's incarnation (system_state, R-ARCH-030): every replica of one
// installation sends and recognises the same mark, a copy restored elsewhere gets a new incarnation and a mark of its own,
// and the upstream learns no identifier of the installation it could look up.
package hopmark

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/guided-traffic/quader/internal/errs"
)

// Header is the field the mark travels in (RFC 9110 section 7.6.3: Via is how a request's intermediaries are named and
// loops are found).
const Header = "Via"

// MaxHops is the most Quader installations a request may have passed: a request that names more is refused as a loop.
const MaxHops = 8

const (
	prefix    = "quader-"
	hexDigits = 16
	protocol  = "1.1"
)

// Mark is the pseudonym of one installation in a Via entry: "quader-" and 16 lower-case hexadecimal digits.
type Mark string

// Of is the mark of the installation whose incarnation is given.
func Of(incarnation string) Mark {
	sum := sha256.Sum256([]byte("quader hop mark\x00" + incarnation))
	return Mark(prefix + hex.EncodeToString(sum[:hexDigits/2]))
}

// valid reports whether m has the form of a mark.
func (m Mark) valid() bool {
	s, ok := strings.CutPrefix(string(m), prefix)
	if !ok || len(s) != hexDigits {
		return false
	}
	for i := range len(s) {
		if c := s[i]; (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// Parse returns the marks among the entries of Via field values, in their order, at most MaxHops+1 of them (enough to tell
// that there are too many). An entry of another intermediary, a reverse proxy in front of the installation, is skipped.
func Parse(values []string) []Mark {
	var out []Mark
	for _, v := range values {
		for entry := range strings.SplitSeq(v, ",") {
			f := strings.Fields(entry)
			if len(f) < 2 || !Mark(f[1]).valid() {
				continue
			}
			out = append(out, Mark(f[1]))
			if len(out) > MaxHops {
				return out
			}
		}
	}
	return out
}

// TooMany reports whether marks name more installations than MaxHops: the edge refuses such a request, the bound of a loop
// through other installations.
func TooMany(marks []Mark) bool { return len(marks) > MaxHops }

// TooManyError is the edge's answer to a request whose marks are TooMany.
func TooManyError() *errs.Error {
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamLoop, "The request passed more than "+strconv.Itoa(MaxHops)+
		" installations: the urls of remote repositories lead in a circle through other installations.")
}

// Value is the Via value of an outbound request: the marks the client request carried and own last.
func Value(received []Mark, own Mark) string { return Join(append(slices.Clip(received), own)) }

// Join is the Via value that names marks in their order, "" for none: what a Bastion, which sends no mark of its own, passes on
// of a caller's Via.
func Join(marks []Mark) string {
	entries := make([]string, len(marks))
	for i, m := range marks {
		entries[i] = protocol + " " + string(m)
	}
	return strings.Join(entries, ", ")
}

// Self holds the installation's own mark once the replica has read its incarnation; the zero value holds none, and a replica
// that holds none neither sends nor recognises a mark.
type Self struct{ v atomic.Pointer[Mark] }

// Set records the installation's mark.
func (s *Self) Set(m Mark) {
	if s != nil {
		s.v.Store(&m)
	}
}

// Get returns the installation's mark, "" before Set or on a nil Self.
func (s *Self) Get() Mark {
	if s == nil {
		return ""
	}
	if p := s.v.Load(); p != nil {
		return *p
	}
	return ""
}

// Refuse returns 502 upstream_loop when the client request of ctx carries the installation's own mark (WithReceived): it left
// this installation for a remote's upstream and came back, and what it asks would go upstream again. Nil for any other
// request, before Set and on a nil Self.
func (s *Self) Refuse(ctx context.Context) error {
	own := s.Get()
	if own == "" {
		return nil
	}
	for _, m := range Received(ctx) {
		if m == own {
			return errs.E(errs.UpstreamFailed, errs.CodeUpstreamLoop, "The request came back to a remote repository of the installation "+
				"that sent it: the url of a remote repository leads back to this installation, directly or through other installations.")
		}
	}
	return nil
}

type ctxKey struct{}

// WithReceived returns ctx carrying the marks of the client request: what the requests to an upstream that the client request
// causes pass on before their own mark.
func WithReceived(ctx context.Context, marks []Mark) context.Context {
	if len(marks) == 0 {
		return ctx
	}
	return context.WithValue(ctx, ctxKey{}, marks)
}

// Received returns the marks WithReceived put into ctx.
func Received(ctx context.Context) []Mark {
	m, _ := ctx.Value(ctxKey{}).([]Mark)
	return m
}

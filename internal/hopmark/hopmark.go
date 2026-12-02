// Package hopmark is the loop mark of the requests Quader sends to the upstream of a remote repository
// (repositories-and-proxy.md R-REPO-025): every such request carries a Via entry that names the installation, after the
// marks of the client request that caused it, and the edge refuses a request whose Via names this installation or more
// installations than [MaxHops]. A remote whose url is the installation itself, directly or through other installations,
// so ends at its second hop with an answer instead of at a timeout.
//
// The mark is a pseudonym derived from the installation's incarnation (system_state, R-ARCH-030): every replica of one
// installation sends and recognises the same mark, a copy restored elsewhere gets a new incarnation and a mark of its own,
// and the upstream learns no identifier of the installation it could look up.
package hopmark

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"sync/atomic"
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

// Loops reports whether a request that carries marks is a loop for the installation whose mark is own: own is among them, or
// they name more than MaxHops installations.
func Loops(marks []Mark, own Mark) bool {
	if len(marks) > MaxHops {
		return true
	}
	for _, m := range marks {
		if own != "" && m == own {
			return true
		}
	}
	return false
}

// Value is the Via value of an outbound request: the marks the client request carried and own last.
func Value(received []Mark, own Mark) string {
	var b strings.Builder
	for _, m := range received {
		b.WriteString(protocol + " " + string(m) + ", ")
	}
	b.WriteString(protocol + " " + string(own))
	return b.String()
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

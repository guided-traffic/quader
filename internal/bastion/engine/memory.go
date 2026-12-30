package engine

import (
	"net/http"

	"github.com/guided-traffic/quader/internal/bastion/answers"
)

// What a kept answer, negative entry or private copy costs its store in bytes (R-BAS-020, R-BAS-023, R-BAS-024). A caller can make a
// value larger (a refusal repeats the path it was asked for), so a store of values has a bound in bytes beside its bound in entries.
// The figures are measured (Q-BAS-596): an answer of the kinds credential, shape and URL takes about 0.7 KiB of heap, a kept 404 1.3 to
// 1.5 KiB, a kept 403 1.7 KiB.
const (
	// keptBytesPerEntry is what a store may hold per entry of its bound on average: above an ordinary entry of every kind, so that the
	// bound in entries is the one that binds.
	keptBytesPerEntry = 2 << 10
	// keptBytesMin is the least bound: a store of few entries still takes a refusal of maxRefusalBody.
	keptBytesMin = 1 << 20

	// costEntry is the store's own part of an entry (the hashed key, the map's slot, the list's element) and the value's struct.
	costEntry = 512
	// costHeader is a header's map, costString what a string of a list takes beside its bytes.
	costHeader = 384
	costString = 16
)

// keptBytes is the bound in bytes of a store of at most maxEntries values.
func keptBytes(maxEntries int) int64 { return max(int64(maxEntries)*keptBytesPerEntry, keptBytesMin) }

func costOfHeader(h http.Header) int64 {
	n := costHeader
	for k, vs := range h {
		n += len(k) + costOfStrings(vs)
	}
	return int64(n)
}

func costOfStrings(vs []string) int {
	n := 0
	for _, v := range vs {
		n += costString + len(v)
	}
	return n
}

func costOfAnswer(a answers.Answer) int64 {
	return int64(costEntry + len(a.TokenID) + len(a.PrincipalID) + len(a.Repository) + costOfStrings(a.Rules))
}

func (r *refusal) cost() int64 { return costOfHeader(r.Header) + int64(cap(r.Body)) }

func (v *answerVal) cost() int64 {
	n := costOfAnswer(v.Answer) + int64(len(v.SHA256)+len(v.Subject.TokenID)+len(v.Subject.PrincipalID))
	if l := v.Subject.Limits; l != nil {
		n += int64(len(l.Key) + costOfStrings(l.Rules))
	}
	if v.Refusal != nil {
		n += v.Refusal.cost()
	}
	return n
}

func (n *negEntry) cost() int64 { return int64(costEntry+len(n.Repository)) + n.Refusal.cost() }

func (d *privDoc) cost() int64 {
	return costOfAnswer(d.Answer) + costOfHeader(d.Header) + int64(cap(d.Body)+len(d.ETag)+len(d.Download)+len(d.Signature))
}

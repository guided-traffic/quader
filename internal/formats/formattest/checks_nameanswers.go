package formattest

import (
	"context"
	"slices"

	"github.com/guided-traffic/quader/internal/formats"
)

// CheckNameAnswers is check 42 (repositories-and-proxy.md R-REPO-048), for a format whose shadowing check reads the remote's stored indexes
// (formats.NameServer): a name no index lists is known and not served, and the answer names the documents it rests on, one at least and none
// that the remote does not store; an offline remote's answer names none. Of a remote that has read nothing, a format whose indexes do not
// stand beside its packages queues what the answer lacks, and a question of stored rows alone (formats.NameQuery.StoredOnly) queues nothing.
// A format without the interface is skipped. In process, one question each, milliseconds.
const CheckNameAnswers Check = 42

// NamesFixture is the remote of check 42, required of a format that implements formats.NameServer.
type NamesFixture struct {
	// Edit changes the options of the remote's host; nil for none.
	Edit func(*HostOptions)
	// Seed stores an index of everything the question has to have read.
	Seed func(h *Host) error
	// Query is the question; the check sets its remote. No index lists its name.
	Query formats.NameQuery
	// Stored are the paths of the documents Seed stores.
	Stored []string
	// Unread is the remote that has read nothing the question needs, required of a format without formats.NameIndexer; Query is asked.
	Unread *UnreadNames
}

// UnreadNames is the remote of check 42 that has read nothing.
type UnreadNames struct {
	// Edit changes the options of the remote's host, Seed the host; nil for none.
	Edit func(*HostOptions)
	Seed func(h *Host) error
	// Queued counts the fills, parses and renewals the format had queued.
	Queued func(h *Host) int
}

// NameFacts takes the answer of a [formats.NameServer] apart, for a test that asks for no more.
func NameFacts(a formats.NameAnswer, err error) (served, known bool, _ error) {
	return a.Served, a.Known, err
}

// nameAnswers is check 42.
func (r *run) nameAnswers() {
	names, fx := formats.CapabilitiesOf(r.f).Remote.Names, r.fx.NameAnswers
	switch {
	case names == nil && fx == nil:
		r.res.Skipped = "the format's shadowing check asks no formats.NameServer"
		return
	case names == nil:
		r.failf("%s: the fixture has NameAnswers and the format does not implement formats.NameServer", CheckNameAnswers)
		return
	case fx == nil:
		r.failf("%s: the format implements formats.NameServer and its fixture has no NameAnswers", CheckNameAnswers)
		return
	}
	h := r.hostWith(formats.Remote, fx.Edit)
	if err := fx.Seed(h); err != nil {
		r.failf("%s: the seed: %v", CheckNameAnswers, err)
		return
	}
	q := fx.Query
	q.Remote = h.Ref()
	for _, offline := range []bool{false, true} {
		q.Offline = offline
		a, err := names.ServesName(context.Background(), h, q)
		switch {
		case err != nil || a.Served || !a.Known:
			r.failf("%s: offline %v: %+v, %v; want a name no stored index lists known and not served", CheckNameAnswers, offline, a, err)
		case offline && len(a.Rests) > 0:
			r.failf("%s: the answer of an offline remote rests on %v; nothing of it can be renewed, so it names none", CheckNameAnswers, a.Rests)
		case !offline && len(a.Rests) == 0:
			r.failf("%s: the answer names no stored document it rests on, so an index past its period would never be renewed", CheckNameAnswers)
		}
		for _, p := range a.Rests {
			if !slices.Contains(fx.Stored, p.Path) {
				r.failf("%s: the answer rests on %s, which the remote does not store", CheckNameAnswers, p.Path)
			}
		}
	}
	r.unreadNames(names, fx)
}

// unreadNames is the part of check 42 about a remote that has read nothing: what an ordinary question queues, one of stored rows alone does
// not. The ordinary one shows first that the fixture counts.
func (r *run) unreadNames(names formats.NameServer, fx *NamesFixture) {
	if fx.Unread == nil {
		if formats.CapabilitiesOf(r.f).Remote.NameIndexes == nil {
			r.failf("%s: the format queues what a question lacks and its fixture has no Unread", CheckNameAnswers)
		}
		return
	}
	h := r.hostWith(formats.Remote, fx.Unread.Edit)
	if fx.Unread.Seed != nil {
		if err := fx.Unread.Seed(h); err != nil {
			r.failf("%s: the seed of the remote that has read nothing: %v", CheckNameAnswers, err)
			return
		}
	}
	q := fx.Query
	q.Remote = h.Ref()
	for _, stored := range []bool{false, true} {
		q.StoredOnly = stored
		before := fx.Unread.Queued(h)
		a, err := names.ServesName(context.Background(), h, q)
		queued := fx.Unread.Queued(h) - before
		switch {
		case err != nil || a.Served || a.Known:
			r.failf("%s: a remote that has read nothing, stored rows alone %v: %+v, %v; want the name open", CheckNameAnswers, stored, a, err)
		case !stored && queued == 0:
			r.failf("%s: a name is open and nothing is queued that would settle it", CheckNameAnswers)
		case stored && queued != 0:
			r.failf("%s: a question of stored rows alone queued %d jobs", CheckNameAnswers, queued)
		}
	}
}

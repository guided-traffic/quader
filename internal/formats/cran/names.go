package cran

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cran/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The shadowing check of a remote member (repositories-and-proxy.md R-REPO-048, formats/cran.md R-CRAN-019, Q-CRAN-77): a repository root
// has no document per package, so the check reads the package lists the remote stores and the names it holds files of: the source list,
// and the list of every platform and R version its clients have read, since a name can stand among built packages alone. The check
// fetches a list in two cases, both by the job cran-remote-index: no source list is stored, or a stored list's bytes are lost. While no
// list has the name, the answer is unknown then, and the engine asks again until the fill has stored it, at most 10 s. An offline remote
// fetches nothing and serves only what it stores, so without a stored list of the name it does not serve it (R-REPO-048 step 3,
// Q-CRAN-77); a stored list it cannot read may have named it. A remote online whose upstream fails stays unknown: the upstream may list
// the name (H-4591, H-5263).
//
//	ServesName ─▶ a live file of the name the remote holds ─▶ served
//	           ─▶ the names of each stored list, a directory's PACKAGES.gz, else its PACKAGES, read once per content ─▶ one lists it: served
//	           ─▶ no list has the name, one could not be read ─▶ the stored lists once more:
//	                a list lost, online ─▶ QueueIndexFill ─▶ job cran-remote-index ─▶ FillIndex ─▶ unknown until then
//	                a list lost, offline, or one that does not read ─▶ that error: the check stays undetermined
//	                the list left out, since the upstream deleted it and its bytes are lost ─▶ as if it had not been stored
//	           ─▶ no list has the name, the source list stored or the remote offline ─▶ not served, which rests on the stored lists of a
//	                remote online (NameAnswer.Rests): the engine renews one that is due first
//	           ─▶ no list has the name, no source list, online ─▶ QueueIndexFill, unknown until then

var _ formats.NameServer = remoteAdapter{}

// ServesName implements [formats.NameServer]. A name is compared as written (R-CRAN-003). The virtual repository's settings name no
// scope: R reads the source index of every repository it names.
func (a remoteAdapter) ServesName(ctx context.Context, h formats.Host, q formats.NameQuery) (formats.NameAnswer, error) {
	var none formats.NameAnswer
	served := formats.NameAnswer{Served: true, Known: true}
	st, err := portOf(h.FormatData(ID))
	if err != nil {
		return none, err
	}
	if held, err := st.StoredVersions(ctx, q.Remote.ID, q.Name, 1); err != nil {
		return none, err
	} else if len(held) > 0 {
		return served, nil
	}
	lists, err := st.RemoteIndexes(ctx, q.Remote.ID)
	if err != nil {
		return none, err
	}
	c := listCheck{c: h.Readings(), st: st, name: q.Name, asked: map[askedList]error{}}
	if listed, err := c.any(ctx, lists); err != nil {
		return none, err
	} else if listed {
		return served, nil
	}
	if c.failed {
		// A read that found a list's bytes lost has marked it: what is stored is asked once more.
		if lists, err = st.RemoteIndexes(ctx, q.Remote.ID); err != nil {
			return none, err
		}
		if listed, err := c.any(ctx, lists); err != nil {
			return none, err
		} else if listed {
			return served, nil
		}
		switch lost, unread := c.unread(lists); {
		case lost && !q.Offline:
			return none, queueFill(ctx, st, q)
		case unread != nil:
			return none, unread
		}
	}
	switch {
	case q.Offline:
		return formats.NameAnswer{Known: true}, nil
	case !hasSourceIndex(lists):
		return none, queueFill(ctx, st, q)
	}
	out := formats.NameAnswer{Known: true}
	for _, l := range lists {
		out.Rests = append(out.Rests, formats.Path{Path: l.Path})
	}
	return out, nil
}

// queueFill queues the fill of the remote's index, but for a question of stored rows alone.
func queueFill(ctx context.Context, st Store, q formats.NameQuery) error {
	if q.StoredOnly {
		return nil
	}
	return st.QueueIndexFill(ctx, q.Remote.ID)
}

// listCheck asks the stored lists of a remote for one name, each list once.
type listCheck struct {
	c    formats.ReadingCache
	st   Store
	name string
	// asked are the lists asked so far, none of which has the name: nil for one that was read, else why it could not be.
	asked  map[askedList]error
	failed bool
}

// askedList is a stored list by its place and its content.
type askedList struct {
	path   string
	sha256 [32]byte
}

func asked(d rows.StoredDocument) askedList { return askedList{path: d.Path, sha256: d.SHA256} }

// any reports whether one of the lists names the package. A list that cannot be read hides no other: it is noted, and the others are read
// on. The error is the request's end.
func (c *listCheck) any(ctx context.Context, lists []rows.StoredDocument) (bool, error) {
	for _, d := range lists {
		if _, done := c.asked[asked(d)]; done {
			continue
		}
		names, err := remoteNames(ctx, c.c, c.st, d)
		if err != nil && ctx.Err() != nil {
			return false, err
		}
		if _, ok := names[c.name]; ok {
			return true, nil
		}
		c.asked[asked(d)] = err
		c.failed = c.failed || err != nil
	}
	return false, nil
}

// unread says of the lists a remote stores that could not be read whether the bytes of one are lost, and the error of the first.
func (c *listCheck) unread(lists []rows.StoredDocument) (lost bool, first error) {
	for _, d := range lists {
		err := c.asked[asked(d)]
		if err == nil {
			continue
		}
		lost = lost || d.Lost
		if first == nil {
			first = err
		}
	}
	return lost, first
}

// hasSourceIndex reports that the source list is among a remote's stored lists, where it is the first (RemoteIndexes).
func hasSourceIndex(lists []rows.StoredDocument) bool { return len(lists) > 0 && lists[0].Source() }

// remoteIndex is a package list a remote stores, parsed once per content and kept with the lists the remote's routes parsed.
func remoteIndex(ctx context.Context, c formats.ReadingCache, st Store, d rows.StoredDocument) (*upstreamIndex, error) {
	l, err := listLocation(d)
	if err != nil {
		return nil, err
	}
	return loadIndex(ctx, c, l.dir, l.file, d.SHA256, func(ctx context.Context) (*upstreamIndex, error) {
		return openIndex(ctx, st, d, l.dir)
	})
}

// listedNames are the names a package list has, a map for the question alone.
type listedNames map[string]struct{}

// nameBytes is what a kept name weighs beside its bytes.
const nameBytes = 64

// remoteNames are the names of a package list a remote stores, those upstreamIndex.lists answers for, read once per content and kept
// without the list (Q-CRAN-30940): they weigh a small part of it, so a check that asks many lists finds them kept.
func remoteNames(ctx context.Context, c formats.ReadingCache, st Store, d rows.StoredDocument) (listedNames, error) {
	l, err := listLocation(d)
	if err != nil {
		return nil, err
	}
	return formats.LoadReading(ctx, c, readingKey(readingIndexNames, l.dir.String()+"/"+l.file, d.SHA256), func(ctx context.Context) (listedNames, int64, error) {
		x, err := openIndex(ctx, st, d, l.dir)
		if err != nil {
			return nil, 0, err
		}
		names, weight := make(listedNames, len(x.newest)), int64(0)
		for n := range x.newest {
			names[n] = struct{}{}
			weight += nameBytes + int64(len(n))
		}
		return names, weight, nil
	})
}

// listLocation is where a stored package list lies.
func listLocation(d rows.StoredDocument) (location, error) {
	l, ok := parsePath(d.Path)
	if !ok {
		return location{}, errs.E(errs.Internal, errs.CodeInternal, "cran: a stored package list lies outside the directories R reads: "+d.Path)
	}
	return l, nil
}

// openIndex reads a stored package list whole, charged beside what readUpstreamIndex makes of it.
func openIndex(ctx context.Context, st Store, d rows.StoredDocument, dir contribDir) (*upstreamIndex, error) {
	release, err := workmem.Charge(ctx, d.Size)
	if err != nil {
		return nil, err
	}
	defer release()
	rc, err := st.OpenDocument(ctx, d)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	b, err := io.ReadAll(untrusted.WithContext(ctx, untrusted.Limit(rc, MaxDocumentBytes)))
	if err != nil {
		return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "A package list the remote stores could not be read.", errs.WithCause(err))
	}
	return readUpstreamIndex(ctx, bytes.NewReader(b), strings.HasSuffix(d.Path, ".gz"), dir)
}

// FillIndex is the work of the job cran-remote-index (R-CRAN-019): the index of each directory through the remote's background upstream,
// PACKAGES where PACKAGES.gz is missing, so that the shadowing check finds it stored. The upstream answers a fresh stored copy, revalidates
// a stale one and fetches one whose bytes are lost whole. A directory that fails hides no other; its error makes the job try again.
func FillIndex(ctx context.Context, up discover.Upstream, dirs []string) error {
	var failed []error
	for _, dir := range dirs {
		for _, file := range []string{FilePackagesGz, FilePackages} {
			_, found, err := up.Document(ctx, dir+"/"+file, "")
			if err != nil {
				failed = append(failed, err)
			}
			if err != nil || found {
				break
			}
		}
		if ctx.Err() != nil {
			break
		}
	}
	return errors.Join(failed...)
}

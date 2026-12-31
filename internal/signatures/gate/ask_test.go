package gate

import (
	"context"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/malware"
	"github.com/guided-traffic/quader/internal/signatures"
	"github.com/guided-traffic/quader/internal/vuln"
)

// TestR_SIG_067_TheGateAsksForTheFetchItLacks: a refusal over a remote's file waits for the fetch of its signatures while that is queued,
// was never made or is old enough to make again, and the wait queues it for the holder; a recent fetch, a passing signature, a release, a
// remote that fetches none, a file without a target and a view that does not read the holder ask for none. Deciding alone, as a screen's
// question does, queues nothing. Unit, milliseconds.
func TestR_SIG_067_TheGateAsksForTheFetchItLacks(t *testing.T) {
	const target = "tools/tool.tar.gz@sha256:01"
	remote := filesInternal
	remote.Class, remote.Fetches = classRemote, true
	quiet, member := remote, remote
	quiet.Fetches = false
	member.Setting = Setting{}
	virtual := filesInternal
	virtual.ID, virtual.Class = 9, "virtual"
	other := member
	other.ID = 8
	through := func(members ...Repo) Download {
		d := dl(member)
		d.Addressed, d.Members = virtual, members
		return d
	}
	state := func(f Fetch) []Fetch {
		f.RepoID, f.Target, f.Subject = 7, target, fileBlob
		return []Fetch{f}
	}
	unnamed := dl(remote)
	unnamed.Path = "tools/tool.tar.gz.asc"
	for what, c := range map[string]struct {
		d        Download
		rows     []Row
		fetches  []Fetch
		released bool
		want     Outcome
	}{
		"never fetched":                          {d: dl(remote), want: Pending},
		"never fetched, an invalid signature":    {d: dl(remote), rows: []Row{{Subject: fileBlob, State: signatures.StateInvalid}}, want: Pending},
		"through a virtual repository":           {d: through(other, member), want: Pending},
		"a view without the holder":              {d: through(other), want: Refused},
		"fetched by another remote":              {d: through(other, member), fetches: []Fetch{{RepoID: 8, Target: target, Subject: fileBlob, Fetched: true}}, want: Pending},
		"fetched an hour ago":                    {d: dl(remote), fetches: state(Fetch{Fetched: true, Ended: time.Hour}), want: Refused},
		"fetched a day ago":                      {d: dl(remote), fetches: state(Fetch{Fetched: true, Ended: 24 * time.Hour}), want: Pending},
		"fetched a day ago, queued again":        {d: dl(remote), fetches: state(Fetch{Fetched: true, Queued: true, Ended: 24 * time.Hour}), want: Pending},
		"failed a minute ago":                    {d: dl(remote), fetches: state(Fetch{Failed: true, Ended: time.Minute}), want: Refused},
		"failed an hour ago":                     {d: dl(remote), fetches: state(Fetch{Failed: true, Ended: time.Hour}), want: Pending},
		"a signature a client brought passes":    {d: dl(remote), rows: []Row{valid(fileBlob, TrustInternal, 3)}, want: Pass},
		"released":                               {d: dl(remote), released: true, want: Pass},
		"a remote that fetches no signatures":    {d: dl(quiet), want: Refused},
		"a file its format names no target for":  {d: unnamed, want: Refused},
		"a local repository's file is not asked": {d: dl(filesInternal), want: Refused},
	} {
		t.Run(what, func(t *testing.T) {
			st := &fakeStore{fetches: c.fetches}
			st.set(c.rows...)
			if c.released {
				st.released = map[int64]map[[32]byte]bool{7: {fileBlob: true}}
			}
			var queued []Fetch
			g := newGate(st, &recorder{}, Options{
				FetchTarget: func(_, path string, _ [32]byte) (string, bool) { return target, path == "tools/tool.tar.gz" },
				QueueFetch: func(_ context.Context, f Fetch, format string) error {
					if format != "generic" {
						t.Errorf("queued for the format %q", format)
					}
					queued = append(queued, f)
					return nil
				},
			})
			v, err := g.Decide(context.Background(), c.d)
			if err != nil || v.Outcome != c.want {
				t.Fatalf("outcome %d (%v), want %d", v.Outcome, err, c.want)
			}
			if len(queued) != 0 {
				t.Fatal("deciding queued a fetch")
			}
			if v.Outcome != Pending {
				return
			}
			if _, err := g.Begin(context.Background(), v); err == nil {
				t.Fatal("a wait without time did not end at once")
			}
			if len(queued) != 1 || queued[0].RepoID != 7 || queued[0].Target != target || queued[0].Subject != fileBlob {
				t.Errorf("queued %+v", queued)
			}
			if len(st.raised) == 0 || st.raised[0].Target != target {
				t.Errorf("the fetch was not raised: %+v", st.raised)
			}
		})
	}
}

// TestR_STOR_019_HoldAskingAsksWhatADownloadAsks: a question that asks for the pending checks asks each pending gate for what the wait of a
// download asks, holds no slot and answers as Hold does; where a check refuses, nothing is asked. Unit, milliseconds, fakes of the gates.
func TestR_STOR_019_HoldAskingAsksWhatADownloadAsks(t *testing.T) {
	const target = "tools/tool.tar.gz@sha256:01"
	clean := malware.Verdict{Known: true, State: malware.StateClean}
	pendingSig := Row{Subject: fileBlob, State: signatures.StatePending}
	remote := filesInternal
	remote.Class, remote.Fetches = classRemote, true
	for _, tc := range []struct {
		name            string
		mv              malware.Verdict
		of              Repo
		rows            []Row
		code            string
		scans, raised   int32
		queued, wakened int
	}{
		{"both pending", malware.Verdict{}, filesInternal, []Row{pendingSig}, errs.CodeMalwareCheckPending, 1, 1, 0, 1},
		{"the scan pending", malware.Verdict{}, filesInternal, []Row{valid(fileBlob, TrustInternal, 3)}, errs.CodeMalwareCheckPending, 1, 0, 0, 0},
		{"the signature pending", clean, filesInternal, []Row{pendingSig}, errs.CodeSignatureCheckPending, 0, 1, 0, 1},
		{"a remote's signatures not fetched", clean, remote, nil, errs.CodeSignatureCheckPending, 0, 1, 1, 1},
		{"no signature", malware.Verdict{}, filesInternal, nil, errs.CodeSignatureNotVerified, 0, 0, 0, 0},
		{"nothing pending", clean, filesInternal, []Row{valid(fileBlob, TrustInternal, 3)}, "", 0, 0, 0, 0},
	} {
		// The question and a download whose time has passed, which asks and does not wait.
		for _, how := range []string{"HoldAsking", "Run"} {
			st := &fakeStore{}
			st.set(tc.rows...)
			ms := &malwareStore{v: tc.mv}
			s := serveOf(ms, tc.mv, vuln.Block{}, st)
			queued, wakened := 0, 0
			s.Signatures = newGate(st, &recorder{}, Options{
				Wait: 5 * time.Second, Poll: 10 * time.Millisecond,
				FetchTarget: func(string, string, [32]byte) (string, bool) { return target, true },
				QueueFetch:  func(context.Context, Fetch, string) error { queued++; return nil },
				WakeQueues:  func(...string) { wakened++ },
			})
			s.SignaturesOf = dl(tc.of)
			var code string
			var err error
			if how == "Run" {
				if tc.name == "both pending" {
					continue // a download asks the second gate once it waits at the first
				}
				past := time.Now().Add(-time.Hour)
				s.MalwareOf.Arrived, s.SignaturesOf.Arrived = past, past
				code = codeOf(t, s.Run(t.Context()))
			} else {
				held, herr := s.Hold(t.Context())
				if herr != nil || ms.asked.Load() != 0 || st.asked.Load() != 0 || queued != 0 || wakened != 0 {
					t.Errorf("%s: Hold %q %v asked for something", tc.name, held, herr)
				}
				if code, err = s.HoldAsking(t.Context()); err != nil || code != held {
					t.Errorf("%s: %q %v, Hold %q", tc.name, code, err, held)
				}
			}
			if code != tc.code {
				t.Errorf("%s, %s: %q, want %q", tc.name, how, code, tc.code)
			}
			if ms.asked.Load() != tc.scans || st.asked.Load() != tc.raised || queued != tc.queued || wakened != tc.wakened {
				t.Errorf("%s, %s: %d scans, %d raised, %d queued, %d wakened", tc.name, how, ms.asked.Load(), st.asked.Load(), queued, wakened)
			}
			if s.Malware.Waiting() != 0 || len(s.Signatures.slots) != 0 {
				t.Errorf("%s, %s: a slot is held", tc.name, how)
			}
		}
	}
}

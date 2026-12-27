package cleanup

import (
	"context"
	"time"
)

// PreviewItems is how many of the units an unsaved rule's preview selects it names, in the order a stored preview records them: the
// editor shows the first 20 (api-and-ui.md R-UI-282); a stored preview's report holds every one.
const PreviewItems = 20

// previewBound bounds an unsaved rule's preview, which answers within its request (Q-STOR-554): one that reaches it answers what it
// found so far, stopped at the limit, as a stored preview stops at cleanup.max_run_duration.
const previewBound = 20 * time.Second

// draftKey stands for the key of an unsaved rule whose editor has no key yet: a preview selects the same without one.
const draftKey = "unsaved-rule"

// draftSink is what an unsaved rule's preview collects in memory: its first selected items and whether it selected more, and its first
// kept items (Q-STOR-790), whose count is the counters'.
type draftSink struct {
	items []RunItem
	more  bool
	kept  []RunItem
}

func (d *draftSink) add(rows []itemRow) {
	for _, r := range rows {
		list := &d.items
		if r.Status == ItemKept {
			list = &d.kept
		}
		if len(*list) == PreviewItems {
			if r.Status != ItemKept {
				d.more = true
			}
			continue
		}
		*list = append(*list, itemOf(r, int64(len(*list)+1)))
	}
}

// itemOf is a row as a run's item reads, numbered seq.
func itemOf(r itemRow, seq int64) RunItem {
	it := RunItem{
		Seq: seq, RepoID: r.RepoID, Repository: r.Repository, Package: r.Package, Version: r.Version, Path: r.Path,
		Size: r.Size, BytesFreed: r.BytesFreed, Status: r.Status, Reasons: r.Reasons,
	}
	if r.Message != "" {
		m := r.Message
		it.Message = &m
	}
	if r.VersionID != 0 {
		id := r.VersionID
		it.VersionID = &id
	}
	if r.ItemID != 0 {
		id := r.ItemID
		it.ItemID = &id
	}
	if r.CreatedUs != 0 {
		at := time.UnixMicro(r.CreatedUs).UTC()
		it.CreatedAt = &at
	}
	if r.LastDownloadUs != 0 {
		at := time.UnixMicro(r.LastDownloadUs).UTC()
		it.LastDownloadAt = &at
	}
	it.RevisedAt = fromMicros(r.RevisedUs)
	return it
}

// DraftPreview is what the preview of an unsaved rule answers: the counters a stored preview's run holds, its first items, whether it
// selected more, its first kept items with their reasons, its status (completed, or stopped at a limit with the code and detail of a
// run), and the rule's warnings.
type DraftPreview struct {
	Counters
	Items []RunItem
	More  bool
	// KeptItems are its first kept units with their reasons; Counters.Kept counts them all.
	KeptItems []RunItem
	Status    string
	Code      string
	Detail    string
	Warnings  []Warning
}

// PreviewDraft previews a rule that is not stored (Q-STOR-554): the input a create takes, validated as a create validates it, evaluated
// by the executor of a stored rule's preview over what is committed now, with no rule, no run, no item row and no audit event written.
// An unsaved rule has no marks and no exceptions. It answers within previewBound and cleanup.max_versions_per_run.
func (s *Service) PreviewDraft(ctx context.Context, t Target, in Input) (DraftPreview, error) {
	now := s.o.Now()
	if in.Key == "" {
		in.Key = draftKey
	}
	in, err := validate(in, t, s.o.Formats, now, s.o.Settings().MinScheduleInterval)
	if err != nil {
		return DraftPreview{}, err
	}
	r := Rule{
		RepoID: t.Repo.NumericID(), Key: in.Key, Description: in.Description, Enabled: true, Lifetime: in.Lifetime, Schedule: in.Schedule,
		RunAt: in.RunAt, Action: in.Action, Execute: in.Execute, Spec: in.Spec,
	}
	st := s.o.Settings()
	run := Run{Kind: KindPreview, Trigger: "person", Status: StatusRunning, Scope: r.Scope(), RuleKey: r.Key}
	if r.RepoID != 0 {
		id := r.RepoID
		run.RepoID = &id
	}
	x := &executor{
		s: s, run: run, snap: SnapshotOf(r), deadline: now.Add(min(previewBound, st.MaxRunDuration)), batch: max(st.BatchSize, 1),
		maxUnits: int64(st.MaxVersionsPerRun), maxKept: int64(st.MaxKeptItemsPerRun), pct: st.ErrorThresholdPercent, draft: &draftSink{},
	}
	if x.ev, err = newEval(r.Spec, nil, now); err != nil {
		return DraftPreview{}, err
	}
	x.exec(ctx)
	if x.err != nil {
		return DraftPreview{}, x.err
	}
	status, code, detail := x.outcome()
	return DraftPreview{
		Counters: x.c, Items: x.draft.items, More: x.draft.more, KeptItems: x.draft.kept, Status: status, Code: code, Detail: detail, Warnings: Warnings(r, t.Repo),
	}, nil
}

package files

import (
	"context"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/repository"
)

// The merged folder of a virtual repository whose format's protocol is /files/ (storage.md R-STOR-017, Q-STOR-719; formats/generic.md
// R-GENERIC-029): the union of the same folder of each member the caller may read. A name stands once, from the member that would serve
// it (the local members, then the remote members' stored files, each in member order, as servingMember walks them); each entry carries
// resolvedFrom, except for a caller of an endpoint with exposure rules, who learns of no member (endpoints.md R-EP-018). An entry is
// listed when the virtual repository's grants and patterns and the member's admit it, so a level that reads an unlisted member lists
// nothing of it (R-GENERIC-018). No upstream is asked.
//
// Pages are in the byte order of the path. Each page asks every listed member for a page after the cursor and merges them up to the
// lowest frontier among the members that have more, where a member's frontier is its last entry or, when its page ended at the store's
// scan limit, the last row it read. The cursor is the last path of the page, or at a scan limit's frontier, which may name a row the
// caller may not read, the member's sealed position after memberPosition (memberCursor).

// memberPosition marks a cursor of a merged listing that continues at a member's sealed position: memberPosition, the member's
// repository ID, memberPosition, the position the store sealed for that member and folder. A canonical path never holds a control
// character, so the mark is no path, and the store refuses it as a cursor of one repository.
const memberPosition = "\x01"

// mergesMembers reports whether a listing of the repository is the merged folder of its members: a virtual repository of a format
// whose protocol is /files/ (repository.AnyFormatMembers).
func (s *Service) mergesMembers(repo repository.Repository) bool {
	if repo.Class != repository.Virtual {
		return false
	}
	info, ok := s.catalog.Lookup(repo.Format)
	return ok && repository.AnyFormatMembers(info.Facts)
}

// mergedChildren is Children of a virtual repository whose listing merges its members; the folder itself was decided on the virtual
// repository.
func (s *Service) mergedChildren(ctx context.Context, c Caller, v repository.Repository, cq ChildrenQuery) (items.ChildrenPage, error) {
	if cq.Path != "" && !admits(v, cq.Path, true, s.classify(v, cq.Path, true)) {
		return items.ChildrenPage{}, notFound()
	}
	members, err := s.listedMembers(ctx, c, v, cq.Path)
	if err != nil {
		return items.ChildrenPage{}, err
	}
	if len(members) == 0 && cq.Path != "" {
		return items.ChildrenPage{}, notFound()
	}
	own := s.keptFrom(c, v, nil, serves)
	after, resume, err := s.openMergedCursor(ctx, own, members, cq)
	if err != nil {
		return items.ChildrenPage{}, err
	}
	pages := make([]items.ChildrenPage, len(members))
	for i, m := range members {
		if resume != nil && resume.index == i {
			pages[i] = resume.page
			continue
		}
		if pages[i], err = s.memberPage(ctx, own, m, cq, after); err != nil {
			return items.ChildrenPage{}, err
		}
	}
	page := mergePages(v, members, pages, cq.Limit)
	if c.Subject.ExposureRules {
		for i := range page.Items {
			page.Items[i].ResolvedFrom = ""
		}
	}
	return page, nil
}

// listedMembers are the members whose folder the listing merges, in the order a read through the virtual repository walks them:
// members that take part, local before remote, each in member order, whose patterns admit the folder, whose folder the caller may
// read and which hold it (the root always). Asking a member costs a decision in memory and, below the root, one lookup.
//
// What is kept from the caller in a member is asked as a read through the virtual repository is; each member is returned with it.
func (s *Service) listedMembers(ctx context.Context, c Caller, v repository.Repository, path string) ([]*kept, error) {
	ordered := slices.Clone(v.Members())
	slices.SortStableFunc(ordered, func(a, b repository.Repository) int { return rank(a) - rank(b) })
	out := make([]*kept, 0, len(ordered))
	for _, m := range ordered {
		if m.Class == repository.Virtual || !m.TakesPart() {
			continue
		}
		pc := s.classify(m, path, true)
		if path != "" && !admits(m, path, true, pc) {
			continue
		}
		ok, err := c.mayList(ctx, m.Name, path, pc)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		k := s.keptFrom(c, m, &v, serves)
		if path != "" {
			it, found, err := k.live(ctx, items.RepoOf(m), path)
			if err != nil {
				return nil, err
			}
			if !found || it.Kind != items.KindFolder {
				continue
			}
		}
		out = append(out, k)
	}
	return out, nil
}

// memberPage reads one member's page after the path, its entries decided on the virtual repository and on the member.
func (s *Service) memberPage(ctx context.Context, v, m *kept, cq ChildrenQuery, after string) (items.ChildrenPage, error) {
	return s.items.Children(ctx, items.RepoOf(m.repo), items.ChildrenQuery{
		Path: cq.Path, Recursive: cq.Recursive, MaxDepth: cq.MaxDepth, Folders: cq.Folders, FoldersOnly: cq.FoldersOnly, After: after, Limit: cq.Limit,
	}, func(ctx context.Context, rows []items.Child) ([]bool, error) {
		return s.mergedRows(ctx, v, m, rows)
	})
}

// mergedRows says which entries of the member m its caller is listed in the merged folder of v: decided on both.
func (s *Service) mergedRows(ctx context.Context, v, m *kept, rows []items.Child) ([]bool, error) {
	through, err := s.visibleRows(ctx, v, true, rows)
	if err != nil {
		return nil, err
	}
	own, err := s.visibleRows(ctx, m, true, rows)
	if err != nil {
		return nil, err
	}
	for i := range through {
		through[i] = through[i] && own[i]
	}
	return through, nil
}

// resumed is the page of the member whose sealed position a cursor named: read first, because it turns the position into the path
// every other member continues after.
type resumed struct {
	index int
	page  items.ChildrenPage
}

// openMergedCursor turns the cursor of a merged listing into the path every member continues after. A path is that path; a member's
// sealed position is opened by reading that member's page from it, which the store refuses for a forged or foreign position. A
// position of a member the listing no longer asks, and a cursor of one repository's listing, answer 400 invalid_cursor.
func (s *Service) openMergedCursor(ctx context.Context, v *kept, members []*kept, cq ChildrenQuery) (string, *resumed, error) {
	rest, sealed := strings.CutPrefix(cq.After, memberPosition)
	if !sealed {
		if strings.ContainsAny(cq.After, "\x00"+memberPosition) {
			return "", nil, invalidCursor()
		}
		return cq.After, nil, nil
	}
	id, pos, ok := strings.Cut(rest, memberPosition)
	i := slices.IndexFunc(members, func(m *kept) bool { return m.repo.ID == id })
	if !ok || i < 0 {
		return "", nil, invalidCursor()
	}
	page, err := s.memberPage(ctx, v, members[i], cq, pos)
	if err != nil {
		return "", nil, err
	}
	return page.After, &resumed{index: i, page: page}, nil
}

// memberCursor is the cursor that continues a merged listing at a member's sealed position.
func memberCursor(m repository.Repository, sealed string) string {
	return memberPosition + m.ID + memberPosition + sealed
}

func invalidCursor() error {
	return errs.E(errs.Invalid, errs.CodeInvalidCursor, "The cursor is not valid for this request. Start the traversal again without a cursor.")
}

// mergePages merges the members' pages, given in the order a read walks the members: the first member that lists a path gives its
// entry. The page ends at the lowest frontier of a member that has more, so no entry of that member before it is skipped, and at the
// limit.
func mergePages(v repository.Repository, members []*kept, pages []items.ChildrenPage, limit int) items.ChildrenPage {
	frontier, next := "", ""
	for i, p := range pages {
		f, n := p.Next, p.Next
		if p.Reached != "" { // ended at the scan limit: the last row read, which the client must not learn
			f, n = p.Reached, memberCursor(members[i].repo, p.Next)
		}
		if f != "" && (frontier == "" || f < frontier) {
			frontier, next = f, n
		}
	}
	seen := map[string]bool{}
	var out []items.Child
	for i, p := range pages {
		ref := repository.MemberRef(v.Name.Project, members[i].repo.Name)
		for _, e := range p.Items {
			if seen[e.Abs] || frontier != "" && e.Abs > frontier {
				continue
			}
			seen[e.Abs] = true
			e.ResolvedFrom, e.Member = ref, members[i].repo.Name
			out = append(out, e)
		}
	}
	slices.SortFunc(out, func(a, b items.Child) int { return strings.Compare(a.Abs, b.Abs) })
	if len(out) > limit {
		out = out[:limit]
		next = out[limit-1].Abs
	}
	if out == nil {
		out = []items.Child{}
	}
	return items.ChildrenPage{Items: out, Next: next}
}

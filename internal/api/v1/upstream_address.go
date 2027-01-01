package v1

import (
	"context"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/repository"
)

// Who is told an address of a remote's upstream (remote-curation.md Q-CUR-325, Q-CUR-344, Q-CUR-93310): the one rule of the failures of downloads
// (failureReader), of a file's description and of the origin of its signatures.

// readsAddresses reports whether the caller reads the addresses of the project's remotes without managing one: it reads their
// configuration (repositories:read-config or the Owner of the project, the full document of R-REPO-010). A decision that fails withholds
// them.
func (s *Server) readsAddresses(ctx context.Context, project string) bool {
	cfg, err := s.readsConfig(ctx, project)
	return err == nil && cfg
}

// tellsUpstreamAddress reports whether the caller is told the address the item was fetched from. Whether every reader is told it was
// decided when the file was fetched and lies with the item ([items.UpstreamAddress]). Any other address is part of the configuration of the
// remote that holds the file, the member behind a virtual one: a manager of it and a reader of its configuration are told it there, and
// nobody is at a copy in a local repository, whose managers read no remote's configuration. False for an item without an address, before
// anything is looked up, and wherever a lookup fails. Everything it asks is a question: an address withheld is no refusal in the audit log.
func (s *Server) tellsUpstreamAddress(ctx context.Context, it items.Item) bool {
	switch {
	case it.UpstreamURL == "":
		return false
	case it.UpstreamPublic:
		return true
	case s.o.Repositories.Reader == nil:
		return false
	}
	repo, err := s.o.Repositories.Reader.ByName(ctx, it.Repository)
	if err != nil || repo.Class != repository.Remote {
		return false
	}
	if actx, acc, err := requestHolder(ctx, s.o.Repositories.Authz); err == nil && manages(actx, acc, it.Repository) {
		return true
	}
	return s.readsAddresses(ctx, it.Repository.Project)
}

// audienceOf is what the caller is told of a stored item beyond the file: the address it was fetched from, and who uploaded it. An
// endpoint with exposure rules tells nobody the address, as it tells no cache state (R-EP-018, Q-EP-60): it names the upstream.
func (s *Server) audienceOf(ctx context.Context, it items.Item) edge.ItemAudience {
	return edge.ItemAudience{Address: !SubjectFrom(ctx).ExposureRules && s.tellsUpstreamAddress(ctx, it), Names: internalCaller(ctx)}
}

// describeItem is the description of a stored item for the caller (storage.md R-STOR-016).
func (s *Server) describeItem(ctx context.Context, it items.Item, l edge.Links) edge.ItemView {
	return edge.DescribeItem(it, l, s.o.ContentTypes, s.audienceOf(ctx, it))
}

package ansible

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats/ansible/rows"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The documentation fragments of a collection version, which the entries of other collections take over at a read (R-ANS-063): the table
// ansible_doc_fragments, written by PutArchiveTexts.

// putFragments replaces the fragments of a version.
func putFragments(ctx context.Context, qs *q.Queries, repoID int64, name, version string, list []rows.DocFragment) error {
	if err := qs.AnsibleFragmentsDelete(ctx, q.AnsibleFragmentsDeleteParams{RepoID: repoID, Name: name, Version: version}); err != nil {
		return err
	}
	for _, f := range list {
		if err := qs.AnsibleFragmentInsert(ctx, q.AnsibleFragmentInsertParams{
			RepoID: repoID, Name: name, Version: version, Fragment: f.Name, Attribute: f.Attribute, Doc: f.Doc,
		}); err != nil {
			return err
		}
	}
	return nil
}

// DocFragments implements ansible.DocsStore.
func (s docsStore) DocFragments(ctx context.Context, repoID int64, name, version string, names []string) ([]rows.DocFragment, error) {
	p := q.AnsibleFragmentsGetParams{RepoID: repoID, Name: name, Version: version, Every: names == nil, Fragments: names}
	if names == nil {
		p.Fragments = []string{}
	}
	var out []rows.DocFragment
	err := s.read(ctx, nil, func(qs *q.Queries) error {
		got, err := qs.AnsibleFragmentsGet(ctx, p)
		for _, r := range got {
			out = append(out, rows.DocFragment{Name: r.Fragment, Attribute: r.Attribute, Doc: r.Doc})
		}
		return err
	})
	return out, err
}

// FragmentHolders implements ansible.DocsStore.
func (s docsStore) FragmentHolders(ctx context.Context, repoIDs []int64, name string) ([]rows.DocVersionKey, error) {
	if len(repoIDs) == 0 {
		return nil, nil
	}
	var out []rows.DocVersionKey
	err := s.read(ctx, nil, func(qs *q.Queries) error {
		got, err := qs.AnsibleFragmentHolders(ctx, q.AnsibleFragmentHoldersParams{RepoIds: repoIDs, Name: name})
		for _, r := range got {
			out = append(out, rows.DocVersionKey{RepoID: r.RepoID, Name: name, Version: r.Version})
		}
		return err
	})
	return out, err
}

// Requirement implements ansible.DocsStore.
func (s docsStore) Requirement(ctx context.Context, repoID int64, name, version, collection string) (string, error) {
	var out string
	err := s.read(ctx, nil, func(qs *q.Queries) (err error) {
		out, err = qs.AnsibleVersionRequirement(ctx, q.AnsibleVersionRequirementParams{RepoID: repoID, Name: name, Version: version, Collection: collection})
		if postgres.IsNoRows(err) {
			return nil
		}
		return err
	})
	return out, err
}

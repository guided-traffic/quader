package store

import (
	"context"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The reads of an upload's check of attestations (R-SIG-081, R-SIG-082): the anchor epoch it keeps its roots under, and the CI job whose
// token made the upload.

// Epoch answers the anchor epoch: a write of an anchor, a block or a stored public root raises it (R-SIG-012), so material read under an
// epoch holds until it moves.
func (s *Store) Epoch(ctx context.Context) (int64, error) {
	var epoch int64
	err := s.in(ctx, func(qs *q.Queries, _ meta.Tx) error {
		st, err := qs.SignatureEpoch(ctx)
		epoch = st.AnchorEpoch
		return err
	})
	return epoch, err
}

// UploadJob is the CI job a token was issued to, as its issuance record and its issuer name it (ci-federation.md R-CI-031): the issuer's
// kind (github, gitlab, bitbucket, generic) and URL, the repository path, the workflow (GitHub's workflow_ref, GitLab's
// ci_config_ref_uri) and the environment.
type UploadJob struct {
	IssuerKind  string
	Issuer      string
	Repository  string
	Workflow    string
	Environment string
}

// UploadJob answers the CI job of a CI token by its ID; ok is false for a token without an issuance record.
func (s *Store) UploadJob(ctx context.Context, tokenID string) (job UploadJob, ok bool, err error) {
	err = s.in(ctx, func(qs *q.Queries, _ meta.Tx) error {
		rows, err := qs.CiIssuancePublisher(ctx, tokenID)
		if err != nil || len(rows) == 0 {
			return err
		}
		r := rows[0]
		job, ok = UploadJob{IssuerKind: r.Kind, Issuer: r.Issuer, Repository: r.RepositoryPath, Workflow: r.Workflow, Environment: r.Environment}, true
		return nil
	})
	return job, ok, err
}

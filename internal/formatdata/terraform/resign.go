package terraform

import (
	"bytes"
	"context"
	"crypto/sha256"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The job terraform-resign (R-TF-021): it walks the provider versions a repository serves that its next key has not signed, in the order
// of package and version, renders each version's SHA256SUMS from the digests of its stored zips, and stores the next key's signature of
// it. A version whose stored SHA256SUMS is not what its zips render is left unsigned and counted: the job never signs what it did not
// check, and the promotion waits for it. The job checkpoints by package and version and ends quietly when the repository has no next key
// or another one than the key it started with, which starts over.

// resignBatch is the number of versions one step signs in one transaction: an RSA 3072 signature costs a few milliseconds, an ECDSA one less.
const resignBatch = 100

// resignCheckpoint is the state of the job a drain resumes from: the key it signs with and the last version it handled.
type resignCheckpoint struct {
	Fingerprint  string `json:"fingerprint"`
	AfterName    string `json:"afterName"`
	AfterVersion string `json:"afterVersion"`
	Signed       int64  `json:"signed"`
	Skipped      int64  `json:"skipped"`
}

// ResignStepResult is what one step did.
type ResignStepResult struct {
	Signed, Skipped int64
	// Remaining is the number of the versions the key had not signed when the step began, its own included.
	Remaining int64
	// Done says the walk reached the last version, or there is no next key to sign with.
	Done bool
}

// ResignStep signs the next versions after the checkpoint with the next key, in one transaction that share-locks the keys: a promotion
// or a removal of the next key waits for it.
func (s *Store) ResignStep(ctx context.Context, repoID int64, cp *resignCheckpoint) (ResignStepResult, error) {
	ring, err := s.ring()
	if err != nil {
		return ResignStepResult{}, err
	}
	var res ResignStepResult
	var after resignCheckpoint
	err = s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		res, after = ResignStepResult{}, *cp
		qs, err := txQueries(tx)
		if err != nil {
			return err
		}
		if _, err := qs.TerraformShareSigners(ctx, repoID); err != nil {
			return err
		}
		secrets, err := qs.TerraformSigningKeySecrets(ctx, repoID)
		if err != nil {
			return err
		}
		next, ok := nextOf(secrets)
		if !ok {
			res.Done = true
			return nil
		}
		if after.Fingerprint != next.Fingerprint {
			after = resignCheckpoint{Fingerprint: next.Fingerprint}
		}
		if res.Remaining, err = qs.TerraformUnsignedCount(ctx, q.TerraformUnsignedCountParams{RepoID: repoID, Fingerprint: next.Fingerprint}); err != nil {
			return err
		}
		list, err := qs.TerraformUnsignedAfter(ctx, q.TerraformUnsignedAfterParams{
			RepoID: repoID, Fingerprint: next.Fingerprint, AfterName: after.AfterName, AfterVersion: after.AfterVersion, RowLimit: resignBatch,
		})
		if err != nil {
			return err
		}
		res.Done = len(list) < resignBatch
		now := time.Now()
		for _, v := range list {
			files, err := qs.TerraformVersionFiles(ctx, q.TerraformVersionFilesParams{RepoID: repoID, Name: v.Name, Version: v.Version})
			if err != nil {
				return err
			}
			rendered, ok := checkedSums(files)
			if !ok {
				res.Skipped++
			} else {
				sig, err := signWith(ring, next.ID, next.PrivateKey, rendered, now)
				if err != nil {
					return err
				}
				if _, err := qs.TerraformPutSignature(ctx, q.TerraformPutSignatureParams{
					RepoID: repoID, Name: v.Name, Version: v.Version, Fingerprint: next.Fingerprint, Signature: sig,
				}); err != nil {
					return err
				}
				res.Signed++
			}
			after.AfterName, after.AfterVersion = v.Name, v.Version
		}
		after.Signed += res.Signed
		after.Skipped += res.Skipped
		return nil
	})
	if err == nil {
		*cp = after
	}
	return res, err
}

// checkedSums renders a provider version's SHA256SUMS from the digests of its stored zips and answers it when it is the SHA256SUMS the
// version stores, the one its publish signed; ok is false for a version without zips or whose stored SHA256SUMS differs.
func checkedSums(files []q.TerraformVersionFilesRow) (rendered []byte, ok bool) {
	zips := map[string][]byte{}
	var stored []byte
	for _, f := range files {
		switch {
		case strings.Contains(f.File, "/"):
			// a file of the publisher
		case strings.HasSuffix(f.File, ".zip"):
			zips[f.File] = f.Sha256
		case strings.HasSuffix(f.File, "_SHA256SUMS"):
			stored = f.Sha256
		}
	}
	if len(zips) == 0 || stored == nil {
		return nil, false
	}
	rendered = rows.RenderSHA256SUMS(zips)
	sum := sha256.Sum256(rendered)
	return rendered, bytes.Equal(sum[:], stored)
}

// ResignHandler is the handler of the job terraform-resign: it steps through the versions of the repository the job names until the
// last, saves its checkpoint and its progress in versions after each step, and records how many it signed and skipped.
func ResignHandler(st *Store) jobs.Handler {
	return func(ctx context.Context, run *jobs.Run) error {
		repoID, err := strconv.ParseInt(run.TargetKey, 10, 64)
		if err != nil {
			return jobs.Permanent(errNotBuilt("a re-signing without a repository"))
		}
		var cp resignCheckpoint
		if _, err := run.LoadCheckpoint(&cp); err != nil {
			return err
		}
		for {
			res, err := st.ResignStep(ctx, repoID, &cp)
			if err != nil {
				return err
			}
			if err := run.SaveCheckpoint(ctx, cp); err != nil {
				return err
			}
			// Remaining counted the versions skipped before as well: they stay unsigned behind the cursor.
			done := cp.Signed + cp.Skipped
			if err := run.SaveProgress(ctx, done, done+max(res.Remaining-res.Signed-cp.Skipped, 0), jobs.UnitVersions); err != nil {
				return err
			}
			if res.Done {
				break
			}
		}
		return run.SetResult(map[string]int64{"signed": cp.Signed, "skipped": cp.Skipped})
	}
}

// resignTimeout bounds one attempt: it only stops a run that hangs.
const resignTimeout = 30 * time.Minute

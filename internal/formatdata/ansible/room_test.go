package ansible

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/ansible/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/workmem"
)

// chargingReader charges one part of each archive, leaves it open and asks for another.
type chargingReader struct{ rows.ArchiveReader }

func (chargingReader) charge(ctx context.Context) error {
	if _, err := workmem.Charge(ctx, 10); err != nil {
		return err
	}
	_, err := workmem.Charge(ctx, 10)
	return err
}

func (r chargingReader) ReadArchive(ctx context.Context, _ rows.ArchiveRef) (rows.ArchiveFacts, error) {
	return rows.ArchiveFacts{}, r.charge(ctx)
}

func (r chargingReader) ReadDocs(ctx context.Context, _ rows.ArchiveRef) (rows.DocSet, error) {
	return rows.DocSet{}, r.charge(ctx)
}

func (r chargingReader) ReadArchiveTexts(ctx context.Context, _ rows.ArchiveRef) (rows.ArchiveTexts, error) {
	return rows.ArchiveTexts{}, r.charge(ctx)
}

func (r chargingReader) ReadRoleArchive(ctx context.Context, _ rows.ArchiveRef) (rows.RoleArchive, error) {
	return rows.RoleArchive{}, r.charge(ctx)
}

// TestR_ANS_012_AnArchiveTheMemoryHasNoRoomForIsNotPassedOver (R-ARCH-005 step 4, R-ANS-044): in every step of the reindex an archive that
// finds no room ends the step with server_busy, so the job's next attempt reads it, and is never taken for one the reader refuses; what
// its read charged is given back. Unit tier, no database, milliseconds.
func TestR_ANS_012_AnArchiveTheMemoryHasNoRoomForIsNotPassedOver(t *testing.T) {
	sum := make([]byte, 32)
	s, r := &group{}, chargingReader{}
	for step, read := range map[string]func(context.Context) error{
		"rows": func(ctx context.Context) error {
			return localStore{s}.rebuildArchive(ctx, 1, r, q.AnsibleArchivesAfterRow{Sha256: sum}, &RebuildResult{})
		},
		"documentation": func(ctx context.Context) error {
			return docsStore{s}.rebuildVersionDocs(ctx, 1, r, q.AnsibleDocsStaleVersionsRow{Sha256: sum})
		},
		"texts": func(ctx context.Context) error {
			return docsStore{s}.rebuildArchiveTexts(ctx, 1, r, q.AnsibleChangelogStaleVersionsRow{Sha256: sum})
		},
		"roles": func(ctx context.Context) error {
			return roleStore{s}.rereadRoleArchive(ctx, 1, r, q.AnsibleRoleArchivesStaleRow{Sha256: sum})
		},
	} {
		job := &formattest.JobLedger{WorkLedger: formattest.WorkLedger{Refuse: true, Grants: 1}}
		if err := read(job.In(t.Context())); !untrusted.NoRoom(err) || job.Charged != 10 || job.Held != 0 {
			t.Errorf("%s: %v, %d charged and %d held; want server_busy and nothing held", step, err, job.Charged, job.Held)
		}
	}
}

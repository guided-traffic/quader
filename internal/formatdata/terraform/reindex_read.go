package terraform

import (
	"context"
	"encoding/json"

	"github.com/guided-traffic/quader/internal/formats/terraform/moduledoc"
	"github.com/guided-traffic/quader/internal/formats/terraform/providerdocs"
	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The files a step of the reindex needs, read before its transaction, which reads nothing from the object store (architecture.md
// R-ARCH-019):
//
//	RebuildStep ─▶ the rows after the checkpoint ─▶ their files, up to stepBytes of what they hold
//	            ─▶ one transaction: the rows again, each file taken by its digest ─▶ one that was not read ends the step before it
//
// A file that could not be read carries why; the transaction fails with it where it needs the file.

// stepBytes bounds what a step holds of the files it read: it reads no further version's files once it holds more, and the next step goes
// on there.
const stepBytes = 16 << 20

// readOf is what a step read of the files of one kind, by the digest of each.
type readOf[T any] map[string]fileRead[T]

type fileRead[T any] struct {
	value T
	err   error
}

// of is what was read of the file with the digest; ok is false where the step has not read it.
func (r readOf[T]) of(sha256 []byte) (value T, ok bool, err error) {
	f, ok := r[string(sha256)]
	return f.value, ok, f.err
}

// moduleDocs reads what the archives document, in their order, until it holds more than limit bytes.
func (s *Store) moduleDocs(ctx context.Context, list []q.TerraformArchivesAfterRow, limit int) readOf[moduledoc.Module] {
	out, held := readOf[moduledoc.Module]{}, 0
	for _, a := range list {
		_, _, file, ok := archiveAt(a.Path)
		if _, again := out[string(a.Sha256)]; !ok || again {
			continue
		}
		doc, err := s.moduleDoc(ctx, file, a.Sha256, a.Size)
		out[string(a.Sha256)] = fileRead[moduledoc.Module]{doc, err}
		size, jsonErr := json.Marshal(doc)
		if held += len(size); err != nil || jsonErr != nil || held > limit {
			break
		}
	}
	return out
}

// providerFiles are the files a step of the providers needs.
type providerFiles struct {
	small readOf[[]byte]       // the signatures and the manifests
	docs  readOf[*rows.DocSet] // the documentation archives of the versions without a set; nil for one the reader refuses
}

// providerNeeds are the files of one version folder that its rebuild reads.
type providerNeeds struct{ sig, manifest, docs *providerItem }

// needsOf names the files the rebuild of a version folder reads: none for one whose files prove no version. Its documentation archive is
// read when the version holds no set (R-TF-023).
func needsOf(ctx context.Context, qs *q.Queries, repoID int64, g providerGroup) (providerNeeds, error) {
	if g.foreign {
		return providerNeeds{}, nil
	}
	p, ok := proofOf(g)
	if !ok {
		return providerNeeds{}, nil
	}
	docs := docsArchive(g)
	if docs != nil {
		have, err := qs.TerraformDocSet(ctx, q.TerraformDocSetParams{MaxResumes: maxResumes, RepoID: repoID, Name: g.name, Version: g.ver})
		if err != nil {
			return providerNeeds{}, err
		}
		if len(have) > 0 {
			docs = nil
		}
	}
	return providerNeeds{p.sig, p.manifest, docs}, nil
}

// readProviders reads the files the version folders need, in their order, until it holds more than limit bytes; the files of one folder
// are read together or not at all.
func (s *Store) readProviders(ctx context.Context, needs []providerNeeds, limit int) providerFiles {
	out, held := providerFiles{readOf[[]byte]{}, readOf[*rows.DocSet]{}}, 0
	if s.o.Blobs == nil {
		return out
	}
	for _, n := range needs {
		failed := false
		for _, it := range []*providerItem{n.sig, n.manifest} {
			if it != nil {
				body, err := s.readSmall(ctx, it)
				out.small[string(it.Sha256)] = fileRead[[]byte]{body, err}
				held, failed = held+len(body), failed || err != nil
			}
		}
		if n.docs != nil {
			set, err := s.readDocs(ctx, n.docs)
			out.docs[string(n.docs.Sha256)] = fileRead[*rows.DocSet]{set, err}
			failed = failed || err != nil
			if set != nil {
				for _, p := range set.Pages {
					held += len(p.Body)
				}
			}
		}
		if failed || held > limit {
			break
		}
	}
	return out
}

// has reports whether the step read every file the version folder needs.
func (f providerFiles) has(n providerNeeds) bool {
	for _, it := range []*providerItem{n.sig, n.manifest} {
		if it != nil {
			if _, ok, _ := f.small.of(it.Sha256); !ok {
				return false
			}
		}
	}
	if n.docs == nil {
		return true
	}
	_, ok, _ := f.docs.of(n.docs.Sha256)
	return ok
}

// readDocs reads the documentation archive a publish stored with the publish's reader: nil for one the reader refuses. One the replica's
// memory has no room for now is an error, and the job's next attempt reads it.
func (s *Store) readDocs(ctx context.Context, it *providerItem) (*rows.DocSet, error) {
	r, err := s.o.Blobs.Open(ctx, [32]byte(it.Sha256), it.Size)
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()
	set, err := providerdocs.Read(ctx, r)
	if untrusted.NoRoom(err) {
		return nil, err
	}
	if err != nil {
		return nil, nil //nolint:nilerr // an archive the reader refuses is a version without documentation, not a failure of the job
	}
	return &set, nil
}

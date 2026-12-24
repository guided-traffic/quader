package v1

import (
	"context"
	"path"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/qname"
)

// FileNamer answers the words that name a file whose upstream names it by a content address (*formathost.ViewAdapters, R-UI-283,
// formats/rubygems.md R-GEMS-024); a file absent from the answer keeps its own name.
type FileNamer interface {
	FileNames(ctx context.Context, files []formats.FileRef) (map[formats.FileRef]string, error)
}

// labelledFile is a file of an answer and where its member label goes.
type labelledFile struct {
	repo qname.Repo
	path string
	to   **string
}

// labelFiles sets the member label of the files of one answer that lists stored files the caller may see: one read for all of them, and
// none where no file's name ends in a content address. Without the namer no file carries one.
func (s *Server) labelFiles(ctx context.Context, files []labelledFile) error {
	if s.o.FileNames == nil || len(files) == 0 {
		return nil
	}
	refs := make([]formats.FileRef, len(files))
	for i, f := range files {
		refs[i] = formats.FileRef{Repo: f.repo, Path: f.path}
	}
	names, err := s.o.FileNames.FileNames(ctx, refs)
	if err != nil {
		return err
	}
	for i, f := range files {
		if l, ok := names[refs[i]]; ok {
			*f.to = &l
		}
	}
	return nil
}

// childrenLabels sets the member label of the files of a folder's page; a merged folder's entry is its member's file (R-STOR-017).
func (s *Server) childrenLabels(ctx context.Context, repo qname.Repo, folder string, reps []childRep) error {
	files := make([]labelledFile, 0, len(reps))
	for i, c := range reps {
		if c.Kind != items.KindFile {
			continue
		}
		f := labelledFile{repo: repo, path: path.Join(folder, c.Path), to: &reps[i].Label}
		if c.ResolvedFrom != "" {
			f.repo = c.Member
		}
		files = append(files, f)
	}
	return s.labelFiles(ctx, files)
}

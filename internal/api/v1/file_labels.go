package v1

import (
	"context"
	"path"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/qname"
)

// FileNamer answers the words that name a file whose upstream names it by a content address (*formathost.ViewAdapters, R-UI-283,
// formats/rubygems.md R-GEMS-024) or a folder a format names by one (formats/conan.md R-CONAN-027); one absent from the answer keeps its
// own name.
type FileNamer interface {
	FileNames(ctx context.Context, files []formats.FileRef) (map[formats.FileRef]string, error)
}

// FolderTimer answers the time of the revision a folder holds whose name is a hash (*items.Store, R-UI-283); a folder absent from the
// answer has none.
type FolderTimer interface {
	FolderTimes(ctx context.Context, folders []items.FolderRef) (map[items.FolderRef]time.Time, error)
}

// labelledFile is a file of an answer and where its member label goes.
type labelledFile struct {
	repo qname.Repo
	path string
	to   **string
}

// labelFiles sets the member label of the files of one answer that lists stored files the caller may see: one read for all of them, and
// none where no name ends in a content address. Without the namer no file carries one.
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

// childrenLabels sets what names the entries of a folder's page whose own names are hashes: the member label of its files and folders, and
// the member revisedAt of its folders. A merged folder's entry is its member's file (R-STOR-017).
func (s *Server) childrenLabels(ctx context.Context, repo qname.Repo, folder string, reps []childRep) error {
	files := make([]labelledFile, 0, len(reps))
	var folders []items.FolderRef
	var at []int
	for i, c := range reps {
		f := labelledFile{repo: repo, path: path.Join(folder, c.Path), to: &reps[i].Label}
		if !c.Member.IsZero() {
			f.repo = c.Member
		}
		files = append(files, f)
		if c.Kind == items.KindFolder {
			folders, at = append(folders, items.FolderRef{Repo: f.repo, Path: f.path}), append(at, i)
		}
	}
	times, err := s.folderTimes(ctx, folders)
	if err != nil {
		return err
	}
	for n, f := range folders {
		if t, ok := times[f]; ok {
			reps[at[n]].RevisedAt = &t
		}
	}
	return s.labelFiles(ctx, files)
}

func (s *Server) folderTimes(ctx context.Context, folders []items.FolderRef) (map[items.FolderRef]time.Time, error) {
	if s.o.FolderTimes == nil || len(folders) == 0 {
		return nil, nil
	}
	return s.o.FolderTimes.FolderTimes(ctx, folders)
}

// pathNameRep is a folder on an item's path whose own name is a hash, with what a person knows it by.
type pathNameRep struct {
	Path      string     `json:"path"`
	Label     *string    `json:"label,omitempty"`
	RevisedAt *time.Time `json:"revisedAt,omitempty"`
}

// pathNames is the member pathNames of an item: the folders on its path, itself among them where it is one, that have a label or a time;
// nil where every folder has a name of its own. The caller may read the item, which its folders lead to.
func (s *Server) pathNames(ctx context.Context, it items.Item) ([]pathNameRep, error) {
	parts := strings.Split(it.Path, "/")
	if it.Kind != items.KindFolder {
		parts = parts[:len(parts)-1]
	}
	reps := make([]pathNameRep, len(parts))
	files := make([]labelledFile, len(parts))
	folders := make([]items.FolderRef, len(parts))
	for i := range parts {
		p := strings.Join(parts[:i+1], "/")
		reps[i].Path = p
		files[i] = labelledFile{repo: it.Repository, path: p, to: &reps[i].Label}
		folders[i] = items.FolderRef{Repo: it.Repository, Path: p}
	}
	times, err := s.folderTimes(ctx, folders)
	if err != nil {
		return nil, err
	}
	if err := s.labelFiles(ctx, files); err != nil {
		return nil, err
	}
	var out []pathNameRep
	for i, r := range reps {
		if t, ok := times[folders[i]]; ok {
			r.RevisedAt = &t
		}
		if r.Label != nil || r.RevisedAt != nil {
			out = append(out, r)
		}
	}
	return out, nil
}

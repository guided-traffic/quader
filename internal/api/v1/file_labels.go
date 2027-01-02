package v1

import (
	"context"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/files"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/qname"
)

// FileNamer answers the words that name a file whose upstream names it by a content address (*formathost.ViewAdapters, R-UI-283,
// formats/rubygems.md R-GEMS-024) or a folder a format names by one (formats/conan.md R-CONAN-027); one absent from the answer keeps its
// own name. shown is the caller's decision, which the words that come from another file are held to.
type FileNamer interface {
	FileNames(ctx context.Context, files []formats.FileRef, shown formats.Shown) (map[formats.FileRef]string, error)
}

// FolderVersioner answers what a person knows a version by, of the folders whose name is a version that is a hash, a commit's (R-UI-283,
// formats/huggingface.md R-HF-014); a folder that is none, one nothing names and one whose version shown keeps from the caller is absent.
type FolderVersioner interface {
	FolderVersions(ctx context.Context, folders []formats.FileRef, shown formats.Shown) (map[formats.FileRef]formats.VersionName, error)
}

// FolderTimer answers the time of the revision a folder holds whose name is a hash (*items.Store, R-UI-283); a folder absent from the
// answer has none.
type FolderTimer interface {
	FolderTimes(ctx context.Context, folders []items.FolderRef) (map[items.FolderRef]time.Time, error)
}

// labelledFile is a file of an answer and where its member label goes. through is the virtual repository the file was read through, the zero
// name for a file of the repository the request addressed.
type labelledFile struct {
	repo, through qname.Repo
	path          string
	to            **string
}

// road is the repository an answer's file was read from and the one it was read through.
type road struct{ repo, through qname.Repo }

// shownTo is the files service's own decision for the caller, in the repository and on the road each named file was read: what a name says
// beyond the row it stands on is listed to the caller as a row of its own (R-UI-283). A repository read on two roads shows what both do,
// and one the answer did not read from nothing.
func (s *Server) shownTo(c files.Caller, roads []road) formats.Shown {
	through := map[qname.Repo][]qname.Repo{}
	for _, r := range roads {
		if !slices.Contains(through[r.repo], r.through) {
			through[r.repo] = append(through[r.repo], r.through)
		}
	}
	return func(ctx context.Context, of []formats.FileRef) ([]bool, error) {
		out := make([]bool, len(of))
		if s.o.Files == nil {
			return out, nil
		}
		at := map[qname.Repo][]int{}
		for i, f := range of {
			at[f.Repo] = append(at[f.Repo], i)
		}
		for repo, is := range at {
			paths := make([]string, len(is))
			for j, i := range is {
				paths[j], out[i] = of[i].Path, len(through[repo]) > 0
			}
			for _, v := range through[repo] {
				ok, err := s.o.Files.Listed(ctx, c, v, repo, paths)
				if err != nil {
					return nil, err
				}
				for j, i := range is {
					out[i] = out[i] && j < len(ok) && ok[j]
				}
			}
		}
		return out, nil
	}
}

// labelFiles sets the member label of the files of one answer that lists stored files the caller may see: one read for all of them, and
// none where no name ends in a content address. Without the namer no file carries one; names that could not be read are logged and left
// out: a name is an addition to the answer, which stands without it.
func (s *Server) labelFiles(ctx context.Context, c files.Caller, files []labelledFile) {
	if s.o.FileNames == nil || len(files) == 0 {
		return
	}
	refs, roads := make([]formats.FileRef, len(files)), make([]road, len(files))
	for i, f := range files {
		refs[i], roads[i] = formats.FileRef{Repo: f.repo, Path: f.path}, road{repo: f.repo, through: f.through}
	}
	names, err := s.o.FileNames.FileNames(ctx, refs, s.shownTo(c, roads))
	if err != nil {
		httpserver.Logger(ctx).Warn("the names of files at a content address could not be read", "error", err)
		return
	}
	for i, f := range files {
		if l, ok := names[refs[i]]; ok {
			*f.to = &l
		}
	}
}

// childrenLabels sets what names the entries of a folder's page whose own names are hashes: the member label of its files and folders, and
// the members revisedAt, refs and committedAt of its folders. A merged folder's entry is its member's file (R-STOR-017), read through the
// virtual repository.
func (s *Server) childrenLabels(ctx context.Context, c files.Caller, repo qname.Repo, folder string, reps []childRep) {
	named := make([]labelledFile, 0, len(reps))
	var folders []labelledFile
	var at []int
	for i, e := range reps {
		f := labelledFile{repo: repo, path: path.Join(folder, e.Path), to: &reps[i].Label}
		if !e.Member.IsZero() {
			f.repo, f.through = e.Member, repo
		}
		named = append(named, f)
		if e.Kind == items.KindFolder {
			folders, at = append(folders, f), append(at, i)
		}
	}
	names := s.folderNames(ctx, c, folders)
	for n, i := range at {
		reps[i].RevisedAt, reps[i].Refs, reps[i].CommittedAt = names[n].RevisedAt, names[n].Refs, names[n].CommittedAt
	}
	s.labelFiles(ctx, c, named)
}

// folderName is what tells a folder whose name is a hash from those beside it: the time of the revision it holds, or what names the commit
// it is named by.
type folderName struct {
	RevisedAt   *time.Time               `json:"revisedAt,omitempty"`
	Refs        *[]gen.PackageVersionRef `json:"refs,omitempty"`
	CommittedAt *time.Time               `json:"committedAt,omitempty"`
}

// folderNames reads the names of the folders, by their place. Names that could not be read are logged and left out: a listing never fails for
// them (version_names_api.go).
func (s *Server) folderNames(ctx context.Context, c files.Caller, folders []labelledFile) []folderName {
	out := make([]folderName, len(folders))
	refs, roads := make([]items.FolderRef, len(folders)), make([]road, len(folders))
	of := make([]formats.FileRef, len(folders))
	for i, f := range folders {
		refs[i], roads[i] = items.FolderRef{Repo: f.repo, Path: f.path}, road{repo: f.repo, through: f.through}
		of[i] = formats.FileRef{Repo: f.repo, Path: f.path}
	}
	times := s.folderTimes(ctx, refs)
	var versions map[formats.FileRef]formats.VersionName
	if s.o.FolderVersions != nil && len(folders) > 0 {
		var err error
		if versions, err = s.o.FolderVersions.FolderVersions(ctx, of, s.shownTo(c, roads)); err != nil {
			httpserver.Logger(ctx).Warn("the names of the commits' folders could not be read", "error", err)
			versions = nil
		}
	}
	for i := range folders {
		if t, ok := times[refs[i]]; ok {
			out[i].RevisedAt = &t
		}
		if n, ok := versions[of[i]]; ok {
			out[i].Refs = versionRefs(n)
			if !n.CommittedAt.IsZero() {
				out[i].CommittedAt = &n.CommittedAt
			}
		}
	}
	return out
}

func (s *Server) folderTimes(ctx context.Context, folders []items.FolderRef) map[items.FolderRef]time.Time {
	if s.o.FolderTimes == nil || len(folders) == 0 {
		return nil
	}
	times, err := s.o.FolderTimes.FolderTimes(ctx, folders)
	if err != nil {
		httpserver.Logger(ctx).Warn("the times of the revisions' folders could not be read", "error", err)
		return nil
	}
	return times
}

// pathNameRep is a folder on an item's path whose own name is a hash, with what a person knows it by.
type pathNameRep struct {
	Path  string  `json:"path"`
	Label *string `json:"label,omitempty"`
	folderName
}

// pathNames is the member pathNames of an item read through the repository of that name (its own, or a virtual one): the folders on its
// path, itself among them where it is one, that have a label, a time or a commit's names; nil where every folder has a name of its own. The
// caller may read the item, which its folders lead to.
func (s *Server) pathNames(ctx context.Context, c files.Caller, through qname.Repo, it items.Item) []pathNameRep {
	parts := strings.Split(it.Path, "/")
	if it.Kind != items.KindFolder {
		parts = parts[:len(parts)-1]
	}
	reps := make([]pathNameRep, len(parts))
	folders := make([]labelledFile, len(parts))
	for i := range parts {
		reps[i].Path = strings.Join(parts[:i+1], "/")
		folders[i] = itemLabel(through, it, reps[i].Path, &reps[i].Label)
	}
	names := s.folderNames(ctx, c, folders)
	s.labelFiles(ctx, c, folders)
	var out []pathNameRep
	for i, r := range reps {
		if r.folderName = names[i]; r.Label != nil || r.folderName != (folderName{}) {
			out = append(out, r)
		}
	}
	return out
}

// itemLabel is the file or the folder at p of an item's repository, on the road the item was read.
func itemLabel(through qname.Repo, it items.Item, p string, to **string) labelledFile {
	f := labelledFile{repo: it.Repository, path: p, to: to}
	if through != it.Repository {
		f.through = through
	}
	return f
}

package files

import (
	"context"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/servefacts"
)

// PathClass is what a format makes of a path of one of its repositories
// (R-REPO-003): how the request behaves and which package it belongs to. The
// generic layer decides a request on this coordinate (R-EP-014: package name and
// version for npm, the path alone for generic) and applies the repository's
// patterns to what they match for the format (R-REPO-005).
type PathClass struct {
	Kind    authz.RequestKind
	Package string
	Version string
	// VersionInRow marks the file of one version whose path does not say which (Version is ""): its stored row names it, and decides the
	// file wherever a version does (formats.PathInfo.VersionInRow).
	VersionInRow bool
	// RoutingName is the name the format derives for an artifact that belongs to no package (R-REPO-003). The refusal of a globally
	// claimed name (kept) and the routing of a virtual repository (servingMember) read it, a permission and the repository's own
	// patterns do not.
	RoutingName string
	// ByName says the format's include and exclude patterns match package names
	// (its pattern subject): they are applied to Package, and a path the format
	// places in no package is package-less and admitted, as a protocol request
	// without a name is.
	ByName bool
}

// Removal is a removal of files a format is asked about (Formats.CheckRemoval), or
// their restore from the trash can (Formats.CheckRestore): the files of one
// repository, and the index and the subject the request decided on, so that the format's rules are decided on what the request's actions were
// (R-AUTHZ-015).
type Removal struct {
	Repo repository.Repository
	// Files are the canonical paths of the files the act takes away or brings back.
	Files   []string
	Index   *authz.Index
	Subject authz.Subject
}

// Exposure is what an endpoint with rules exposes of the repository a request addresses: the view of its rules, with the endpoint's name
// and the fingerprint of the rules it was read from. The zero value is an endpoint that does not restrict.
type Exposure struct {
	Endpoint, Fingerprint string
	Addressed             qname.Repo
	View                  ExposureView
	// RowVersions are the versions the stored rows name, by path, of the files asked about whose path does not say theirs
	// (PathClass.VersionInRow); a file that is not among them has none.
	RowVersions map[string]string
}

// ExposureView answers what the rules expose of a package (formats.ExposureView).
type ExposureView interface {
	Package(name string) bool
	Version(name, version string) bool
}

// ExposureReader reads the exposure of the addressed repository on the endpoint of a request, on the index the request decides on, with
// its view in the names of repo: the addressed repository, or the member of it that holds the items (authz.ExposureView.ForMember).
type ExposureReader func(ctx context.Context, x *authz.Index, endpoint string, addressed, repo qname.Repo) Exposure

// Formats is the seam to the formats from the generic layer: /files/ is the raw
// view of every repository, npm's included, so a format keeps a say about its own
// items there. The composition root injects an implementation over the format
// registry (internal/formathost.FilesSeam); a layer without one treats every
// repository as the generic format.
//
// The generic layer is a domain package and cannot import the edge-layer format
// contract; the seam is the interface it needs of it (Q-ARCH-206).
type Formats interface {
	// Classify classifies a canonical path of a repository.
	Classify(repo repository.Repository, p repository.Cleaned) PathClass
	// ServeCheck runs before a stored file is served: errs.NotFound refuses it
	// because of format state the item row does not carry (R-ARCH-008 "Serve-time
	// check"). It reads the stored marks only and never contacts an upstream.
	ServeCheck(ctx context.Context, repo repository.Repository, it items.Item) error
	// ServeFactsKey names the rows ServeCheck decides on for a path of a repository, the zero key when it wants none: the item
	// lookup reads them with the item, in the same statement, and ServeCheck finds them in items.Item.Facts (R-ARCH-027).
	ServeFactsKey(repo repository.Repository, path string) servefacts.Key
	// DeliverySubject is what the delivery rules decide a stored file of a remote repository by (R-CUR-003): the package pkg the file was
	// classified in and its version, or for a format whose file names do not carry them what the facts read with the item name (R-DEB-036).
	DeliverySubject(repo repository.Repository, path, pkg string, facts servefacts.Facts) servefacts.Subject
	// ImageManifest names the image whose manifest the stored path holds, for a format whose images are scanned: its block stands on the
	// manifest's digest and not on the item (R-VULN-015, Q-VULN-16590). ok is false for any other path, a layer's included.
	ImageManifest(repo repository.Repository, path string) (name string, ok bool)
	// RawDeploy says whether /files/ deploys a file or a folder into a repository
	// of the format: nil for a format whose protocol is /files/ itself (the generic
	// format), else the refusal, 409 with the format's own way in (R-STOR-007,
	// R-API-025, Q-ARCH-223). It is asked before the body is read.
	RawDeploy(repo repository.Repository) error
	// ChecksumSidecars says whether the repository's format answers checksum files beside its files through /files/ (the catalogue
	// fact catalog.Facts.ChecksumSidecars, storage.md R-STOR-010).
	ChecksumSidecars(repo repository.Repository) bool
	// Unexposed says for each path of a file of the repository whether the endpoint of the exposure does not expose it: content a format
	// names by a digest, which the rules cannot decide (an image's layer, Q-EP-119), or without a part of its version (an RPM's epoch,
	// formats/rpm.md R-RPM-029), and a stored file whose path names no version where
	// the rules cut versions (Q-EP-78360). The decision point admitted the paths before. nil says that every path is exposed.
	Unexposed(ctx context.Context, repo repository.Repository, x Exposure, paths []string) ([]bool, error)
	// CheckRemoval runs in the transaction that removes files of a repository, or
	// that queues the job removing them, before anything is removed: the format's
	// rules for removing its content, the ownership of R-AUTHZ-018 for the packages
	// the files belong to. An error stops the removal with nothing changed
	// (R-STOR-018, Q-AUTHZ-161).
	CheckRemoval(ctx context.Context, tx meta.Tx, rm Removal) error
	// CheckRestore asks the same of files a restore brings back from the trash can
	// (R-STOR-023), in its transaction and before its first unit: the answer holds
	// what it refuses by path, so that the other files come back.
	CheckRestore(ctx context.Context, tx meta.Tx, rm Removal) (items.CheckedOwners, error)
}

// MaxUpload reads the repository's own upload limit, storage.maxUploadSize of its document
// in bytes (R-STOR-004 admission); zero means none. A format's upload is spooled
// under the same limit.
func MaxUpload(repo repository.Repository) (int64, error) { return maxUpload(repo) }

// Classified completes a coordinate that names a canonical path of a repository
// with the package and the version the repository's format gives the path
// (R-EP-014), for a decision made before this layer is reached: the shared
// authorization step of the items operations of the management API, which
// decides on the path its declaration names. A coordinate that names a package
// already or names no path is returned as it is, and so is one whose repository
// the replica's snapshot does not hold, which the decision refuses. The caller
// checks that the path is canonical first.
func (s *Service) Classified(ctx context.Context, c authz.Coordinate) authz.Coordinate {
	if s.formats == nil || c.Path == "" || c.Package != "" {
		return c
	}
	repo, err := s.repos.ByName(ctx, c.Repository)
	if err != nil {
		return c
	}
	pc := s.classify(repo, c.Path, false)
	c.Package, c.Version = pc.Package, pc.Version
	return c
}

// ClassOf is what the format of a repository makes of a canonical path, with the
// format's name, for a question that names the path (POST /api/v1/authz/check,
// R-AUTHZ-023, Q-AUTHZ-252). ok is false when the replica's snapshot does not hold
// the repository; the caller checks that the path is canonical first.
func (s *Service) ClassOf(ctx context.Context, repoKey qname.Repo, path string) (pc PathClass, format string, ok bool) {
	repo, err := s.repos.ByName(ctx, repoKey)
	if err != nil {
		return PathClass{}, "", false
	}
	return s.classify(repo, path, false), repo.Format, true
}

// classify is what the repository's format makes of a path; the zero class (the
// generic format's) without a seam.
func (s *Service) classify(repo repository.Repository, path string, folder bool) PathClass {
	if s.formats == nil {
		return PathClass{}
	}
	return s.formats.Classify(repo, repository.Cleaned{Path: path, Folder: folder})
}

// classifier is the classification of the repository's paths as the decision
// point takes it for the entries of a listing and the items of a subtree
// (R-EP-014); nil without a seam.
func (s *Service) classifier(repo repository.Repository) authz.Classifier {
	if s.formats == nil {
		return nil
	}
	return func(path string) (string, string) {
		c := s.formats.Classify(repo, repository.Cleaned{Path: path})
		return c.Package, c.Version
	}
}

// admits applies the repository's include and exclude patterns (R-REPO-005) to
// what they match for its format: the package name the format gives the path when
// the patterns match names, else the path.
func admits(repo repository.Repository, path string, folder bool, c PathClass) bool {
	if c.ByName {
		return c.Package == "" || repo.Admits(c.Package, false)
	}
	return repo.Admits(path, folder)
}

// rawDeploy is the format's answer to a deploy through /files/; every deploy is
// accepted without a seam.
func (s *Service) rawDeploy(repo repository.Repository) error {
	if s.formats == nil {
		return nil
	}
	return s.formats.RawDeploy(repo)
}

// checkRemoval asks the format about the files a removal takes away, in its transaction, on the index and for the subject the removal
// is decided on: the request's for a delete, the batch's for a batch of the delete job (Q-STOR-190).
func (s *Service) checkRemoval(ctx context.Context, tx meta.Tx, repo repository.Repository, files []string, idx *authz.Index, sub authz.Subject) error {
	if s.formats == nil || len(files) == 0 {
		return nil
	}
	return s.formats.CheckRemoval(ctx, tx, newRemoval(repo, files, idx, sub))
}

// trashRemovals are the questions of a restore and of a permanent removal (R-STOR-023) about the files of their units, on the index and for
// the subject of c: the request's, or those of the job's batch. It returns what the format is asked for the files of a repository of the units.
func (s *Service) trashRemovals(ctx context.Context, c Caller, units []items.TrashUnit) (func(items.RepoRef, []string) Removal, error) {
	repos := map[int64]repository.Repository{}
	for _, u := range units {
		if _, ok := repos[u.Repo.ID]; ok {
			continue
		}
		repo, err := s.repos.ByID(ctx, u.Repo.ID)
		if err != nil {
			return nil, err
		}
		repos[u.Repo.ID] = repo
	}
	return func(r items.RepoRef, paths []string) Removal {
		return newRemoval(repos[r.ID], paths, c.Access.Index(), c.Subject)
	}, nil
}

// newRemoval is the one place a [Removal] is built, so that a field the seam needs is set for every removal alike.
func newRemoval(repo repository.Repository, files []string, idx *authz.Index, sub authz.Subject) Removal {
	return Removal{Repo: repo, Files: files, Index: idx, Subject: sub}
}

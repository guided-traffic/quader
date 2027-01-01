package rows

import (
	"context"
	"encoding/json"
	"time"
)

// The states of a role's README (R-ANS-056): never asked, a fetch queued, the upstream's README held, the upstream has none, or the
// fetch failed (RoleReadme.Reason says why, one of the DocReason* words).
const (
	RoleReadmeNone        = "none"
	RoleReadmeQueued      = "queued"
	RoleReadmeAvailable   = "available"
	RoleReadmeAbsent      = "absent"
	RoleReadmeUnavailable = "unavailable"
)

// MaxRoleReadmeBytes bounds the README HTML of a role that is kept (R-ANS-056): a larger one is unavailable with the reason too_large.
const MaxRoleReadmeBytes = 512 << 10

// Role is what a remote keeps of a role of its upstream's v1 API (R-ANS-056, the table ansible_roles): the facts of the role document
// of a lookup, as the upstream sent them, and the state of its README. Nothing of it decides a request: the package of a role stays
// "role/<id>" (Q-ANS-36).
type Role struct {
	// ID is the upstream's id of the role: a number, or the text of another Quader's virtual repository (Q-ANS-41580).
	ID                                   string
	Owner, Name, Description             string
	GitHubUser, GitHubRepo, GitHubBranch string
	Tags, Dependencies                   []string
	// Downloads is the upstream's download count, -1 when the document names none.
	Downloads int64
	// Commit is the commit the upstream imported the role from; a lookup that names another one asks for the README again.
	Commit   string
	Imported time.Time
	Readme   RoleReadme
	// Packaged says that the repository holds a version of the role, an archive it cached, so the role has a page whose README is wanted.
	// Read by RoleStore.Role only.
	Packaged bool
}

// RoleReadme is the state of a role's README and, when asked for, its HTML (the upstream's readme_html, untrusted).
type RoleReadme struct {
	State, Reason, File string
	// Commit is the commit the README was fetched for.
	Commit string
	HTML   string
}

// RoleView is the facts of a role as the screens read them for one generic version of the role's package.
type RoleView struct {
	VersionID int64
	Package   string
	Role
}

// UnheldRole is a role with facts whose last archive left the repository (Q-ANS-14850).
type UnheldRole struct {
	ID string
	// Owner and Name are what a lookup asks for the role by.
	Owner, Name string
	// Listed is false when a later answer to the role's lookup no longer listed the role: no stored lookup stands for its facts.
	Listed bool
	// Recorded is when the facts were recorded, as the data port wrote it; DropRoleFacts leaves facts recorded anew since then.
	Recorded string
}

// RoleArchive is what the archive of a role version says of the role (R-ANS-020, R-ANS-056, Q-ANS-19880; the table ansible_role_archives):
// galaxy_info of meta/main.yml and the entry points of the argument specs. The zero value of a fact is a fact the archive does not name.
type RoleArchive struct {
	// Generator is the docgen.Version that read the archive.
	Generator         int
	MinAnsibleVersion string
	Licenses          []string
	Platforms         []RolePlatform
	// EntryPoints is the documentation of the entry points as DocEntry.Doc of a collection's role has it, nil for none; ShortDescription and
	// SearchText belong to it.
	EntryPoints      json.RawMessage
	ShortDescription string
	SearchText       string
	// Refused is the code of argument specs that could not be read, "" else, as RoleSpecs has it.
	Refused string
}

// RolePlatform is a platform a role supports, with the releases it names.
type RolePlatform struct {
	Name     string   `json:"name"`
	Versions []string `json:"versions,omitempty"`
}

// RoleArchiveView is what the screens read of a role version's archive.
type RoleArchiveView struct {
	VersionID         int64
	MinAnsibleVersion string
	Licenses          []string
	Platforms         []RolePlatform
}

// RoleArchiveReader reads the facts of a stored role archive, for the reindex of a remote.
type RoleArchiveReader interface {
	ReadRoleArchive(ctx context.Context, ref ArchiveRef) (RoleArchive, error)
}

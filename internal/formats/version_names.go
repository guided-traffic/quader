package formats

import (
	"context"
	"time"
)

// VersionNamer is the optional interface of a [Format] whose version is a hash no person recognises, a commit (api-and-ui.md R-UI-283):
// VersionNames answers, of the given versions of a repository, what a person knows each by, so that a list that holds no version row, the
// download queue and the running downloads (remote-curation.md R-CUR-012, operations-and-observability.md R-OPS-052), names it as the
// package's page does. A version nothing names is absent, and so is one of a class the format names none in.
//
// A list is read again every few seconds while it is seen, so an implementation asks its data port once for all the versions, whatever
// their number, and bounds what one call reads: past the bound a version is named by less, or not at all, and the call does not fail for
// it. It reads what the repository has stored, never the upstream. Its error is a fault of the read, for which the list leaves the versions
// unnamed. [CapabilitiesOf] finds it.
//
// Hugging Face names a commit by the branches and tags that resolve to it and by its date (formats/huggingface.md R-HF-014). An OCI tag
// that is a git commit needs no namer: nothing a repository stores says more of it.
type VersionNamer interface {
	VersionNames(ctx context.Context, ports DataPorts, repo RepoRef, of []NameVersion) (map[NameVersion]VersionName, error)
}

// NameVersion is a version of a package, both normalized.
type NameVersion struct {
	Name, Version string
}

// VersionName is what a person knows a version by: at most [MaxVersionRefs] of the refs that name it, in the order they are read out, and
// when it was made, zero where the repository has not stored it.
type VersionName struct {
	Refs        []VersionRef
	CommittedAt time.Time
}

// MaxVersionRefs bounds the refs of a [VersionName]: a row says a few names, the package's page every one.
const MaxVersionRefs = 3

// VersionRef is a name of a version: its kind is branch, tag, revision or former, as the version list gives it (api-and-ui.md R-API-029).
type VersionRef struct {
	Name, Kind string
}

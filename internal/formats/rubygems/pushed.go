package rubygems

import (
	"context"
	"encoding/hex"
	"slices"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemfile"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemver"
	"github.com/guided-traffic/quader/internal/formats/rubygems/index"
	"github.com/guided-traffic/quader/internal/formats/rubygems/names"
	"github.com/guided-traffic/quader/internal/formats/rubygems/rows"
)

// What a push stores a .gem as, and whether it may (R-GEMS-003, R-GEMS-010): the file is named by its specification and published once
// per name, a content-addressable build once per version, platform and Ruby.
//
//	a pure gem                                       acme-1.0.gem
//	a content-addressable build                      acme-1.0-<first digits of its SHA-256>.gem
//	any other gem of a platform                      acme-1.0-<platform as RubyGems writes it today>.gem
//
// A copy keeps its source's names, so a version may hold a platform under another spelling: a push of that platform is refused beside it
// (respells, Q-GEMS-38920).
//
// The platform is never the gem's own spelling of it, which rubygems.org keeps in the name: Bundler asks for a file by today's alone.

// pushedName is the name of the file a push stores for a .gem of the specification and the SHA-256 sum. held are the files the repository
// holds of the gem: a content address is one digit longer for each it shares with another file of the version.
func pushedName(s gemfile.Spec, sum [32]byte, held []rows.File) names.Full {
	full := s.Full()
	if s.ContentAddressable() {
		digits := hex.EncodeToString(sum[:])
		n := names.MinAddress
		for n < names.MaxAddress && slices.ContainsFunc(held, func(f rows.File) bool {
			return f.Version == s.Version.String() && f.Platform == digits[:n] && f.SHA256 != sum
		}) {
			n++
		}
		full.Platform = digits[:n]
		return full
	}
	return full
}

// admissible applies R-GEMS-003 and R-GEMS-010 to a read .gem before a push stores it, as of now. A name the repository holds in another
// spelling is 409 rubygems_name_taken. A live file of the version with the same bytes is the repeat, whatever its name ends in, and is
// returned. A file of the same name, and one of the same build (build), with other bytes that is live, in the trash or a tombstone
// younger than 90 days is 409 rubygems_version_exists, as is the same file in the trash and, for a push, a live file of the platform in
// another spelling (respells). A version the repository holds live or in the
// trash written otherwise but equal in RubyGems' order (1.0 beside 1.0.0) is 409 too. It returns the gem's files as read, for the commit.
func admissible(ctx context.Context, st Store, tx formats.Tx, repoID int64, k fileKey, now time.Time) (repeat *rows.File, files []rows.File, err error) {
	g, found, err := st.Gem(ctx, tx, repoID, k.fold)
	switch {
	case err != nil:
		return nil, nil, err
	case found && g.Name != k.name:
		return nil, nil, nameTaken(k.name, g.Name)
	}
	if files, err = st.Files(ctx, tx, repoID, k.fold); err != nil {
		return nil, nil, err
	}
	for i, f := range files {
		if f.Version == k.version() && f.State == rows.StateLive && f.SHA256 == k.sha256 && (f.Platform == k.platform || !k.placed) {
			return &files[i], files, nil
		}
	}
	for _, f := range files {
		if f.Version == k.version() {
			if err := k.beside(f, now); err != nil {
				return nil, nil, err
			}
			continue
		}
		if f.State == rows.StateDeleted {
			continue
		}
		if v, err := gemver.Parse(f.Version); err == nil && gemver.Equal(v, k.v) {
			return nil, nil, versionEqual(k.name, k.version(), f.Version)
		}
	}
	return nil, files, nil
}

// fileKey is what R-GEMS-010's checks know of a file: its gem's fold and spelling, its version, the last part of its name, its SHA-256 and
// the build it is.
type fileKey struct {
	fold, name, platform string
	v                    gemver.Version
	sha256               [32]byte
	build                build
	// placed says that the file stands at its own path already, as a copy's does: only the file of the same name is its repeat.
	placed bool
}

func (k fileKey) version() string { return k.v.String() }

// label is the file's version and the last part of its name as rubygems.org names them in its answers: <version>[-<last part>].
func (k fileKey) label() string { return labelOf(k.version(), k.platform) }

func labelOf(version, part string) string {
	if part = indexPlatform(part); part == "" {
		return version
	}
	return version + "-" + part
}

// said names the file in a refusal: a content-addressable build by its platform and its Ruby, since its address says nothing to a person
// (R-UI-283), any other by its label.
func (k fileKey) said() string {
	if !k.build.known() {
		return k.label()
	}
	return k.version() + " for " + k.build.platform + " and Ruby " + k.build.ruby
}

// respells reports whether a push brings the platform of the live file f, which stands under another spelling of it. A copy may, since a
// remote's version can list a platform under more than one spelling and is copied as it is (Q-GEMS-64). Two platforms RubyGems does not know
// are both "unknown" to it and are not compared (H-5016), nor is a file at a content address, whose platform is its build's.
func (k fileKey) respells(f rows.File) bool {
	if k.placed || f.State != rows.StateLive || f.Platform == k.platform || names.Address(f.Platform) || names.Address(k.platform) {
		return false
	}
	platform := canonicalPlatform(f.Platform)
	return platform == canonicalPlatform(k.platform) && !strings.HasSuffix(platform, "unknown")
}

// beside is the refusal of the file k beside a held file f of its version, nil where both may stand.
func (k fileKey) beside(f rows.File, now time.Time) error {
	if k.respells(f) {
		return versionExists(k.name, k.said())
	}
	same := f.SHA256 == k.sha256
	if f.Platform != k.platform && (same || !k.build.known() || buildOf(f) != k.build) {
		return nil
	}
	switch {
	case f.State == rows.StateLive:
		return versionExists(k.name, k.said())
	case f.State == rows.StateTrashed:
		return versionTrashed(k.name, k.said())
	case !same && now.Sub(f.RemovedAt) < tombstoneKeeps:
		return versionExists(k.name, k.said())
	}
	return nil
}

// key is the file a push brings.
func (in *incoming) key() fileKey {
	k := fileKey{fold: in.fold, name: in.name(), platform: in.full.Platform, v: in.spec.Version, sha256: in.gem.SHA256}
	if names.Address(k.platform) {
		k.build = newBuild(in.spec.Platform, in.spec.RequiredRuby)
	}
	return k
}

// build is what a file at a content address is built for: its platform as RubyGems writes it today and its Ruby, "4.0". It is empty for
// any other file.
type build struct{ platform, ruby string }

func (b build) known() bool { return b.platform != "" }

func newBuild(platform string, ruby gemver.Requirement) build {
	return build{platform: canonicalPlatform(platform), ruby: rubyWords(ruby)}
}

// buildOf is the build of a held file as its line says it, whatever its state; a line that names no platform leaves it unknown.
func buildOf(f rows.File) build {
	if !names.Address(f.Platform) {
		return build{}
	}
	l, err := index.ParseInfoLine(f.Line)
	platform := platformName(f.Platform, l.BuiltFor)
	if err != nil || platform == "" {
		return build{}
	}
	ruby, err := gemver.ParseRequirement(strings.Join(l.Ruby, "&"), "&")
	if err != nil {
		return build{}
	}
	return newBuild(platform, ruby)
}

package deb

import (
	"errors"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/deb/release"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
)

// TestR_DEB_024_AMirrorKeepsTheFilesOfDesktopsAndCommandNotFound: per component the metadata and the commands of the named architectures,
// not of all, and the icons, which have no architecture. No I/O.
func TestR_DEB_024_AMirrorKeepsTheFilesOfDesktopsAndCommandNotFound(t *testing.T) {
	got := scopeExtras(rows.MirrorScope{Components: []string{"main", "universe"}, Architectures: []string{"amd64", "arm64"}})
	var want []string
	for _, c := range []string{"main", "universe"} {
		want = append(want,
			c+"/dep11/Components-amd64.yml", c+"/cnf/Commands-amd64", c+"/dep11/Components-arm64.yml", c+"/cnf/Commands-arm64",
			c+"/dep11/icons-48x48.tar", c+"/dep11/icons-48x48@2.tar", c+"/dep11/icons-64x64.tar", c+"/dep11/icons-64x64@2.tar",
			c+"/dep11/icons-128x128.tar", c+"/dep11/icons-128x128@2.tar")
	}
	if !slices.Equal(got, want) {
		t.Errorf("extras = %v, want %v", got, want)
	}
}

// TestR_DEB_019_AReleaseRefusedAsOlderIsNamedToThePassAndTheBuild: a remote that holds no release and refuses the upstream's as older than
// the newest one it verified (Q-DEB-37510) makes a mirror's pass note the suite and go on, and a virtual repository's build fail with
// member_rollback; a document refused for another reason ends the pass and leaves the member unverified. No I/O.
func TestR_DEB_019_AReleaseRefusedAsOlderIsNamedToThePassAndTheBuild(t *testing.T) {
	older := errs.E(errs.UpstreamFailed, errs.CodeDebReleaseInvalid, "older", errs.WithCause(release.ErrRolledBack))
	garbage := errs.E(errs.UpstreamFailed, errs.CodeDebReleaseInvalid, "garbage")
	for _, c := range []struct {
		err          error
		note, reason string
	}{
		{older, noteReleaseRollback, ReasonMemberRollback},
		{garbage, "", ReasonMemberUnverified},
	} {
		if _, note, err := notedRefusal(c.err); note != c.note || (err == nil) != (c.note != "") {
			t.Errorf("%v: the pass notes %q and ends with %v, want the note %q", c.err, note, err, c.note)
		}
		var me *memberError
		if err := refusedRelease(VirtualMember{Name: "debian"}, c.err); !errors.As(err, &me) || me.reason != c.reason || me.member != "debian" {
			t.Errorf("%v: the build fails with %v, want %s", c.err, err, c.reason)
		}
	}
	for _, err := range []error{nil, errs.E(errs.Unavailable, errs.CodeUnavailable, "down")} {
		if got := refusedRelease(VirtualMember{Name: "debian"}, err); got != nil {
			t.Errorf("%v refuses the member: %v", err, got)
		}
	}
}

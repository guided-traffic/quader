//go:build integration

package rubygemslocal

import (
	"bytes"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/rubygems/gemtest"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// infoLines is a gem's info file of a repository as Bundler reads it: its lines after the "---", "" for a gem the repository does not
// list.
func (e *env) infoLines(key, name string) string {
	e.t.Helper()
	a := e.getIn(key, e.tokC, "info/"+name)
	if a.Status == http.StatusNotFound {
		return ""
	}
	if a.Status != http.StatusOK {
		e.t.Fatalf("info/%s of %s: %d %s", name, key, a.Status, a.Body)
	}
	return strings.TrimPrefix(string(a.Body), "---\n")
}

// hasLine reports whether an info file holds the line of a file: <version>[-<platform>] and a space.
func hasLine(info, label string) bool {
	for _, l := range strings.Split(info, "\n") {
		if strings.HasPrefix(l, label+" ") {
			return true
		}
	}
	return false
}

// fileState is the state of a file's row in a repository, "" for none.
func (e *env) fileState(key string, s gemtest.Spec) string {
	e.t.Helper()
	platform := s.Platform
	if platform == "" {
		platform = "ruby"
	}
	got, _ := e.st.TryText(`SELECT f.state FROM rubygems_files f JOIN repositories r ON r.id = f.repo_id
		WHERE r.key = $1 AND f.name_fold = $2 AND f.version = $3 AND f.platform = $4`, key, strings.ToLower(s.Name), s.Version, platform)
	return got
}

// TestR_GEMS_010_R_GEMS_013_DeleteRestoreCopyAndMove: the delete of one platform's .gem leaves its line out of the gem's info and the
// versions file, refuses its push naming the trash, and the trash's restore brings the line back as it was; the attestations kept beside a
// .gem are refused alone and go with it; a delete for good leaves the tombstone, which takes the same bytes again and refuses other bytes;
// a build per Ruby is a file of its own at its content address, one per platform and Ruby also after a delete (R-GEMS-003, R-GEMS-011); a copy of a version of two platforms serves both .gem files at the target with the
// same lines and records the source; a copy of a further platform into a version others own is refused as its push is (R-STOR-019); attestations a copy brings to
// a held .gem go with it into the next copy and with its delete; a move
// leaves the source each file's tombstone (R-GEMS-010, R-GEMS-013). One installation, about sixty requests, gems of 4 KB.
func TestR_GEMS_010_R_GEMS_013_DeleteRestoreCopyAndMove(t *testing.T) {
	e := newEnv(t)
	pure := gemtest.Spec{Name: "acme-multi", Version: "1.0.0"}
	linux := gemtest.Spec{Name: "acme-multi", Version: "1.0.0", Platform: "x86_64-linux"}
	attested := gemtest.Spec{Name: "acme-multi", Version: "2.0.0"}
	moved := gemtest.Spec{Name: "acme-moved", Version: "1.0.0"}
	for _, s := range []gemtest.Spec{pure, linux, moved} {
		status(t, e.push(e.tokA, gemtest.Gem(s)), http.StatusOK, "")
	}
	form, ct := gemtest.Multipart(gemtest.Gem(attested), "["+gemtest.Bundle(gemtest.Full(attested)+".gem")+"]")
	status(t, e.send(http.MethodPost, base+"api/v1/gems", e.tokA, bare, form, "Content-Type", ct), http.StatusOK, "")
	items := "/api/v1/projects/" + project + "/repositories/" + repo + "/items?path="
	del := func(token, p string) testenv.Answer {
		return e.st.Do(e.r, http.MethodDelete, items+url.QueryEscape(p), token, nil)
	}

	t.Run("a delete leaves the file out, the restore brings it back", func(t *testing.T) {
		e := e.at(t)
		before := e.infoLines(repo, "acme-multi")
		if !hasLine(before, "1.0.0-x86_64-linux") {
			t.Fatalf("before the delete the info reads %q", before)
		}
		status(t, del(e.tokC, gemtest.Path(linux)), http.StatusForbidden, "")
		status(t, del(e.tokA, gemtest.Path(linux)), http.StatusNoContent, "")
		if got := e.infoLines(repo, "acme-multi"); hasLine(got, "1.0.0-x86_64-linux") || !hasLine(got, "1.0.0") {
			t.Fatalf("after the delete the info reads %q", got)
		}
		status(t, e.get(e.tokC, gemtest.Path(linux)), http.StatusNotFound, "")
		if s := e.fileState(repo, linux); s != "trashed" {
			t.Fatalf("after the delete the row is %q", s)
		}
		if a := e.push(e.tokA, gemtest.Gem(linux)); a.Status != http.StatusConflict || !strings.Contains(string(a.Body), "trash") {
			t.Fatalf("the push of a trashed file: %d %s", a.Status, a.Body)
		}
		op := e.st.Text(`SELECT t.id::text FROM trash_operations t JOIN repositories r ON r.id = t.repo_id WHERE r.key = $1
			ORDER BY t.trashed_at DESC LIMIT 1`, repo)
		if a := e.st.Do(e.r, http.MethodPost, "/api/v1/trash-can/restorations", e.admin, map[string]any{"operationId": op}); a.Status != http.StatusOK {
			t.Fatalf("the restore: %d %s", a.Status, a.Body)
		}
		if got := e.infoLines(repo, "acme-multi"); got != before {
			t.Fatalf("after the restore the info reads %q, before %q", got, before)
		}
		if a := e.get(e.tokC, gemtest.Path(linux)); a.Status != http.StatusOK || !bytes.Equal(a.Body, gemtest.Gem(linux)) {
			t.Fatalf("the restored .gem: %d, %d bytes", a.Status, len(a.Body))
		}
	})

	t.Run("the attestations go with their .gem", func(t *testing.T) {
		e := e.at(t)
		att := gemtest.Path(attested) + ".attestations.json"
		held := func() int64 {
			return e.st.Number(`SELECT count(*) FROM items i JOIN repositories r ON r.id = i.repo_id
				WHERE r.key = $1 AND i.path = $2 AND i.trashed_at IS NULL`, repo, att)
		}
		status(t, del(e.tokA, att), http.StatusConflict, "")
		if held() != 1 {
			t.Fatal("the refused delete took the attestations")
		}
		status(t, del(e.tokA, gemtest.Path(attested)), http.StatusNoContent, "")
		if held() != 0 || hasLine(e.infoLines(repo, "acme-multi"), "2.0.0") {
			t.Fatalf("after the .gem's delete: attestations held %d, info %q", held(), e.infoLines(repo, "acme-multi"))
		}
	})

	t.Run("a delete for good leaves the tombstone", func(t *testing.T) {
		e := e.at(t)
		e.st.Exec(`UPDATE storage_settings SET trash_enabled = false WHERE id = 1`)
		defer e.st.Exec(`UPDATE storage_settings SET trash_enabled = true WHERE id = 1`)
		status(t, del(e.tokA, gemtest.Path(pure)), http.StatusNoContent, "")
		if s := e.fileState(repo, pure); s != "deleted" {
			t.Fatalf("after the delete for good the row is %q", s)
		}
		other := pure
		other.Summary = "Other bytes."
		status(t, e.push(e.tokA, gemtest.Gem(other)), http.StatusConflict, "rubygems_version_exists")
		status(t, e.push(e.tokA, gemtest.Gem(pure)), http.StatusOK, "")
		if s := e.fileState(repo, pure); s != "live" || !hasLine(e.infoLines(repo, "acme-multi"), "1.0.0") {
			t.Fatalf("the same bytes again: row %q, info %q", s, e.infoLines(repo, "acme-multi"))
		}
	})

	t.Run("a build per Ruby at its content address", func(t *testing.T) {
		e := e.at(t)
		build := func(ruby, summary string) (gem []byte, stored gemtest.Spec) {
			s := gemtest.Spec{
				Name: "acme-built", Version: "1.0.0", Platform: "arm64-darwin", Summary: summary,
				RequiredRuby: []string{"~> " + ruby + ".0"}, RequiredRubyGems: []string{">= 4.1.0.a"},
			}
			gem = gemtest.Gem(s)
			s.Platform = sum(gem)[:8]
			return gem, s
		}
		for _, ruby := range []string{"3.4", "4.0"} {
			gem, stored := build(ruby, "")
			if a := e.push(e.tokA, gem); a.Status != http.StatusOK || string(a.Body) != "Successfully registered gem: acme-built (1.0.0-"+stored.Platform+")" {
				t.Fatalf("the build for Ruby %s: %d %s", ruby, a.Status, a.Body)
			}
			line := "1.0.0-" + stored.Platform + " |checksum:" + sum(gem) + ",ruby:~> " + ruby + ".0,rubygems:>= 4.1.0.a,platform:arm64-darwin,created_at:"
			if info := e.infoLines(repo, "acme-built"); !strings.Contains(info, line) {
				t.Errorf("the info %q lacks %q", info, line)
			}
			if a := e.get(e.tokC, gemtest.Path(stored)); a.Status != http.StatusOK || !bytes.Equal(a.Body, gem) {
				t.Errorf("%s: %d, %d bytes", gemtest.Path(stored), a.Status, len(a.Body))
			}
		}
		again, _ := build("4.0", "Built again.")
		status(t, e.push(e.tokA, again), http.StatusConflict, "rubygems_version_exists")
		// The tombstone keeps what the build was for.
		e.st.Exec(`UPDATE storage_settings SET trash_enabled = false WHERE id = 1`)
		defer e.st.Exec(`UPDATE storage_settings SET trash_enabled = true WHERE id = 1`)
		_, gone := build("4.0", "")
		status(t, del(e.tokA, gemtest.Path(gone)), http.StatusNoContent, "")
		if s := e.fileState(repo, gone); s != "deleted" {
			t.Fatalf("after the delete for good the row is %q", s)
		}
		status(t, e.push(e.tokA, again), http.StatusConflict, "rubygems_version_exists")

		gem, stored := build("3.3", "")
		a := e.send(http.MethodPut, files+"gems/acme-built-1.0.0-arm64-darwin.gem", e.tokA, basic, gem)
		if a.Status != http.StatusUnprocessableEntity || !bytes.Contains(a.Body, []byte(`"canonicalPath":"`+gemtest.Path(stored)+`"`)) {
			t.Errorf("a deploy at the platform's path: %d %s", a.Status, a.Body)
		}
	})

	t.Run("attestations that a copy brings to a held .gem", func(t *testing.T) {
		e := e.at(t)
		late := gemtest.Spec{Name: "acme-late", Version: "1.0.0"}
		status(t, e.pushTo(release, e.tokA, gemtest.Gem(late)), http.StatusOK, "")
		form, ct := gemtest.Multipart(gemtest.Gem(late), "["+gemtest.Bundle(gemtest.Full(late)+".gem")+"]")
		status(t, e.send(http.MethodPost, base+"api/v1/gems", e.tokA, bare, form, "Content-Type", ct), http.StatusOK, "")
		copied := func(from, to, want string) {
			t.Helper()
			a := e.st.Do(e.r, http.MethodPost, "/api/v1/projects/"+project+"/repositories/"+from+"/packages/acme-late/versions/1.0.0/copy", e.tokA,
				map[string]any{"target": project + "/" + to})
			if a.Status != http.StatusOK || !bytes.Contains(a.Body, []byte(want)) {
				t.Fatalf("the copy from %s to %s: %d %s, want %s", from, to, a.Status, a.Body, want)
			}
		}
		info := e.infoLines(release, "acme-late")
		copied(repo, release, `"files":1`)
		if got := e.infoLines(release, "acme-late"); got != info {
			t.Errorf("the attestations changed the info from %q to %q", info, got)
		}
		copied(release, public, `"files":2`)
		if a := e.st.Do(e.r, http.MethodDelete, "/api/v1/projects/"+project+"/repositories/"+release+"/items?path="+url.QueryEscape(gemtest.Path(late)), e.tokA, nil); a.Status != http.StatusNoContent {
			t.Fatalf("the delete: %d %s", a.Status, a.Body)
		}
		if n := e.st.Number(`SELECT count(*) FROM items i JOIN repositories r ON r.id = i.repo_id
			WHERE r.key = $1 AND i.path LIKE 'gems/acme-late%' AND i.kind = 'file' AND i.trashed_at IS NULL`, release); n != 0 {
			t.Errorf("after the .gem's delete the repository holds %d files of it", n)
		}
	})

	t.Run("a copy of a version of two platforms", func(t *testing.T) {
		e := e.at(t)
		op := "/api/v1/projects/" + project + "/repositories/" + repo + "/packages/acme-multi/versions/1.0.0/copy"
		a := e.st.Do(e.r, http.MethodPost, op, e.tokA, map[string]any{"target": project + "/" + release})
		if a.Status != http.StatusOK || !bytes.Contains(a.Body, []byte(`"files":2`)) {
			t.Fatalf("the copy: %d %s", a.Status, a.Body)
		}
		src, dst := e.infoLines(repo, "acme-multi"), e.infoLines(release, "acme-multi")
		for _, line := range strings.Split(strings.TrimSpace(dst), "\n") {
			if !strings.HasPrefix(line, "1.0.0") || !strings.Contains(src, line) {
				t.Errorf("the target's line %q is not the source's (%q)", line, src)
			}
		}
		if strings.Count(dst, "\n") != 2 {
			t.Fatalf("the target's info reads %q", dst)
		}
		for _, s := range []gemtest.Spec{pure, linux} {
			if b := e.getIn(release, e.tokC, gemtest.Path(s)); b.Status != http.StatusOK || !bytes.Equal(b.Body, gemtest.Gem(s)) {
				t.Fatalf("the target's %s: %d, %d bytes", gemtest.Full(s), b.Status, len(b.Body))
			}
		}
		if n := e.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'package.published' AND repository = $1 AND details->>'copiedFrom' = $2`,
			project+"/"+release, project+"/"+repo); n != 2 {
			t.Errorf("%d package.published events of the copy", n)
		}
	})

	t.Run("R-STOR-019 a copy adds no platform to a version others own", func(t *testing.T) {
		e := e.at(t)
		held := gemtest.Spec{Name: "acme-owned", Version: "1.0.0"}
		added := gemtest.Spec{Name: "acme-owned", Version: "1.0.0", Platform: "x86_64-linux"}
		status(t, e.pushTo(release, e.tokA, gemtest.Gem(held)), http.StatusOK, "") // alice owns the gem in the target
		for _, s := range []gemtest.Spec{held, added} {
			status(t, e.push(e.tokB, gemtest.Gem(s)), http.StatusOK, "") // bob owns it in the source
		}
		status(t, e.pushTo(release, e.tokB, gemtest.Gem(added)), http.StatusForbidden, "package_owned_by_other_owner")
		op := "/api/v1/projects/" + project + "/repositories/" + repo + "/packages/acme-owned/versions/1.0.0/copy"
		before := e.infoLines(release, "acme-owned")
		for _, dry := range []bool{true, false} {
			a := e.st.Do(e.r, http.MethodPost, op, e.tokB, map[string]any{"target": project + "/" + release, "dryRun": dry})
			if !bytes.Contains(a.Body, []byte(`"package_owned_by_other_owner"`)) || !bytes.Contains(a.Body, []byte(`"files":0`)) {
				t.Errorf("bob's copy (dry run %t): %d %s", dry, a.Status, a.Body)
			}
			if got := e.infoLines(release, "acme-owned"); got != before || e.fileState(release, added) != "" {
				t.Fatalf("after bob's copy (dry run %t) the target's info reads %q, before %q; the row %q", dry, got, before, e.fileState(release, added))
			}
		}
		// The owner's copy of the same version brings the platform.
		a := e.st.Do(e.r, http.MethodPost, op, e.tokA, map[string]any{"target": project + "/" + release})
		if a.Status != http.StatusOK || !bytes.Contains(a.Body, []byte(`"files":1`)) || e.fileState(release, added) != "live" {
			t.Fatalf("alice's copy: %d %s, the row %q", a.Status, a.Body, e.fileState(release, added))
		}
	})

	t.Run("a move leaves the source its tombstone", func(t *testing.T) {
		e := e.at(t)
		move := func(from, to string) testenv.Answer {
			return e.st.Do(e.r, http.MethodPost, "/api/v1/content/move", e.tokA, map[string]any{
				"source": map[string]string{"repository": project + "/" + from, "path": gemtest.Path(moved)},
				"target": map[string]string{"repository": project + "/" + to, "path": gemtest.Path(moved)},
			})
		}
		if mv := move(repo, release); mv.Status != http.StatusOK || e.fileState(repo, moved) != "deleted" || e.fileState(release, moved) != "live" {
			t.Fatalf("the move: %d %s, the rows %q and %q", mv.Status, mv.Body, e.fileState(repo, moved), e.fileState(release, moved))
		}
		if e.infoLines(repo, "acme-moved") != "" || e.infoLines(release, "acme-moved") == "" {
			t.Fatalf("after the move the source's info reads %q, the target's %q", e.infoLines(repo, "acme-moved"), e.infoLines(release, "acme-moved"))
		}
	})
}

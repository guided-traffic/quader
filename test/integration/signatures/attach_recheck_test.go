//go:build integration

package signatures

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/signatures"
)

// TestR_SIG_006_AFirstAttachmentInARemoteWithUpstreamKeysHasTheSignatureCheckedAgain: a signature that no known key verified is due again
// when a remote whose upstream keys its check reads attaches it for the first time, and the next run decides it with that remote's keys
// too; so is another part of its object when the attachment reaches it. Attaching it there again, a repository whose keys no check reads
// and a valid signature make nothing due. A check that runs while the remote attaches the signature is repeated with that remote's keys.
// Integration, in this process, under a second beside the stack's start; the committed fixtures quader-hello (9.4 KB) and quader-six
// (6.6 KB).
func TestR_SIG_006_AFirstAttachmentInARemoteWithUpstreamKeysHasTheSignatureCheckedAgain(t *testing.T) {
	ctx := context.Background()
	u := newUpstreamRig(t, "sigattach")
	const dir = "../../../internal/formats/rpm/testdata/signed/"
	const path = "9/BaseOS/x86_64/os/Packages/quader-hello-1.0-1.noarch.rpm"
	hello, publisher := readFile(t, dir+"quader-hello-1.0-1.noarch.rpm"), string(readFile(t, dir+"publisher.asc"))
	attach := func(repo int64) {
		t.Helper()
		u.attach(t, repo, path, hello, signatures.SchemeOpenPGP, "rpm-header", rpmSignatures(t, hello))
	}
	state := func() string { t.Helper(); s, _, _ := strings.Cut(u.verdicts(t, hello)[0], " "); return s }
	due := func() int64 { t.Helper(); return u.st.Number(`SELECT count(*) FROM signatures WHERE due`) }
	undecided := func() { t.Helper(); u.st.Exec(`UPDATE signatures SET state = 'no_key', due = false`) }
	repository := func(key, class, format string) int64 {
		t.Helper()
		u.st.Repository("web/"+key, class, format, "")
		return u.st.Number(`SELECT id FROM repositories WHERE key = $1`, key)
	}

	a, b := u.remote(t, "rocky-a", "rpm", ""), u.remote(t, "rocky-b", "rpm", publisher)
	attach(a)
	if got := state(); got != "no_key" {
		t.Fatalf("without a key: %q, want no_key", got)
	}
	attach(b)
	if n := due(); n != 1 {
		t.Errorf("%d due once a remote with the key attaches the signature, want 1", n)
	}
	if got := state(); got != "valid" {
		t.Errorf("once a remote with the key attaches it: %q, want valid", got)
	}

	local := repository("rpm-local", "local", "rpm")
	for _, c := range []struct {
		name string
		repo int64
		want int64
	}{
		{"the same remote again", b, 0},
		{"a local repository", local, 0},
		{"a remote of a format whose keys no check reads", repository("pypi-r", "remote", "pypi"), 0},
		{"an npm remote", repository("npm-r", "remote", "npm"), 1},
		{"a Terraform remote", repository("tf-r", "remote", "terraform"), 1},
	} {
		undecided()
		attach(c.repo)
		if n := due(); n != c.want {
			t.Errorf("%s: %d due, want %d", c.name, n, c.want)
		}
	}

	// The other parts of a signature's object get their attachment as a copy of the first part's: a copy into such a remote that held
	// none makes an undecided part due, a copy elsewhere and a second one do not.
	first := u.st.Number(`SELECT min(id) FROM signatures`)
	parts := func() {
		t.Helper()
		if err := u.db.InTx(ctx, func(tx meta.Tx) error { _, err := u.s.AddParts(ctx, tx, first, 2); return err }); err != nil {
			t.Fatal(err)
		}
	}
	parts()
	for _, c := range []struct {
		name string
		repo int64
		want int64
	}{{"a part copied into a remote with upstream keys", b, 1}, {"a part copied into a local repository", local, 0}} {
		undecided()
		u.st.Exec(`DELETE FROM signature_attachments a USING signatures s WHERE s.id = a.signature_id AND s.part = 1 AND a.repo_id = $1`, c.repo)
		parts()
		if n := due(); n != c.want {
			t.Errorf("%s: %d due, want %d", c.name, n, c.want)
		}
	}
	undecided()
	if parts(); due() != 0 {
		t.Error("a part that was attached before is due again")
	}

	// A valid signature stays.
	u.st.Exec(`UPDATE signatures SET due = true WHERE part = 0`)
	if got := state(); got != "valid" {
		t.Fatalf("with rocky-b's key: %q, want valid", got)
	}
	if attach(repository("rocky-c", "remote", "rpm")); due() != 0 {
		t.Error("a valid signature is due again at a first attachment")
	}

	// A check in flight when a remote with the key attaches the signature.
	const path6 = "9/BaseOS/x86_64/os/Packages/quader-six-1.0-1.noarch.rpm"
	six := readFile(t, dir+"quader-six-1.0-1.noarch.rpm")
	attachSix := func(repo int64) {
		t.Helper()
		u.attach(t, repo, path6, six, signatures.SchemeOpenPGP, "rpm-header", rpmSignatures(t, six))
	}
	attachSix(a)
	u.blobs.onRead = func() { attachSix(b) }
	if got := u.verdicts(t, six); !slices.ContainsFunc(got, func(v string) bool { return strings.HasPrefix(v, "valid ") }) {
		t.Errorf("quader-six, attached by the remote with the publisher's key while it was checked: %q, want that signature valid", got)
	}
}

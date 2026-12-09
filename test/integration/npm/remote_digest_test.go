//go:build integration

package npm

import (
	"testing"

	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/npmstub"
	"github.com/guided-traffic/quader/test/npmstub/corpus"
)

// The digest an npm remote compares a tarball with (R-REPO-041, R-NPM-025). The repositories are rows of the seed, so the
// policies ignore and pass-through, which the API refuses for npm (Q-NPM-79), reach the engine and its own rule is what is tested.

// integritySection is the integrity member of a remote with the policy.
func integritySection(policy string) map[string]any {
	return map[string]any{
		"integrity": map[string]any{"checksumPolicy": policy, "blockUnexpectedContentTypes": true, "allowedContentTypes": []any{}},
	}
}

const itemCount = `SELECT count(*) FROM items i JOIN repositories r ON r.id = i.repo_id WHERE r.key = $1 AND i.path = $2`

// tamperedThenCorrect makes the upstream announce an integrity no tarball has, expects the refusal and no item in the remote, then
// restores the upstream and expects the correct tarball, stored once. The remote's period is 0, so the second request revalidates
// the document without waiting for a clock.
func (r *renv) tamperedThenCorrect(t *testing.T, rep *testenv.Replica, repo string, p *corpus.Package, label string) {
	t.Helper()
	v := p.Versions[0].Version
	path := p.Name + "/-/" + corpus.TarballFile(p.Name, v)
	if err := r.stub.SetMode(npmstub.Mode{BadIntegrity: []string{p.Name}}); err != nil {
		t.Fatal(err)
	}
	a := r.tarball(rep, repo, p.Name, v, r.tokA)
	if a.Status != 502 || code(t, a) != "upstream_integrity_mismatch" {
		t.Fatalf("a tampered tarball under %s: %d %.300s", label, a.Status, a.Body)
	}
	if n := r.st.Number(itemCount, rRemote, path); n != 0 {
		t.Errorf("%d items of the refused tarball under %s", n, label)
	}
	if err := r.stub.SetMode(npmstub.Mode{}); err != nil {
		t.Fatal(err)
	}
	b := r.tarball(rep, repo, p.Name, v, r.tokA)
	if b.Status != 200 || integrityOf(b.Body) != p.Versions[0].Dist.Integrity {
		t.Errorf("the correct tarball under %s: %d %.200s", label, b.Status, b.Body)
	}
	if n := r.st.Number(itemCount, rRemote, path); n != 1 {
		t.Errorf("%d items of the served tarball under %s, want 1", n, label)
	}
}

// TestR_REPO_041_NpmAlwaysVerifiesTheAnnouncedIntegrityWhateverTheChecksumPolicySays is the one case end to end, with the loosest
// policy, through a virtual repository, whose fill builds an engine request of its own. The rule under every policy is the engine's
// (TestVerify of internal/proxy), fed by npm's catalog fact (TestR_REPO_003_TheCatalogFactsOfNPM) through formathost's AlwaysVerify
// (TestR_DEB_021_ADigestInThePathBindsTheFillWhateverThePolicy); the remote's own requests under pass-through are the mirror pass's
// (TestR_REPO_041_AMirrorPassOfAnNpmRemoteStoresNoTarballThatDoesNotMatchItsAnnouncedIntegrityAndEnds of test/integration/mirror).
func TestR_REPO_041_NpmAlwaysVerifiesTheAnnouncedIntegrityWhateverTheChecksumPolicySays(t *testing.T) {
	r := newRemoteEnv(t, remoteOptions{MetadataTTL: everyRequest, Remote: integritySection("pass-through")})
	rep := r.start(1)[0]
	r.tamperedThenCorrect(t, rep, rAll, upstreamPackage(t, 3), "a virtual repository over a pass-through remote")
}

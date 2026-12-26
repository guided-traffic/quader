package formattest

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
)

// The tampered-bytes case of check 28 (repositories-and-proxy.md R-REPO-041, architecture.md Q-ARCH-1390): an upstream that serves other
// bytes under the name of a file a version's plan fetches. Each planned file is served with one byte of its own changed, at its start,
// its middle and its end, each alone, so the body keeps its size and no size check refuses it. The engine stores none of them: the
// digests the format's gate announces refuse them, or the format's own fill check (an identity against a signed index, a hash its
// listing or a checksum database names), or the commit; and the refusal is one the download queue classifies integrity
// (remote-curation.md R-CUR-034): the upstream sent bytes that do not match what they are checked against. A format whose documented gap
// leaves a file unbound by any digest says so in Fixture.Unchecked.
//
//	planned file, its byte 0, n/2 or n-1 changed ─▶ gate ─▶ held digests ─▶ fill check ─▶ commit
//	  refused at one of the three steps as integrity, nothing stored: passes
//	  stored, or refused as anything else: fails, unless Fixture.Unchecked names the file with its gap's H-<n>
//	  a file Fixture.Unchecked names and a refusal of it as integrity: fails (the gap is closed)

// gapID is the identifier of a documented gap that a Fixture.Unchecked entry names.
var gapID = regexp.MustCompile(`\bH-[0-9]+\b`)

// tampered is how the case's failures name what it did.
const tampered = "the download ahead with other bytes"

// tamperedPlan plans the version with plan on a world of its own and stores the plan as the download ahead stores it, each planned file
// served with other bytes first (tamperedFill). It runs once the download ahead stored the plan without a failure, so what it reports is
// the other bytes' alone.
func (r *run) tamperedPlan(fx *DeliveryFixture, v string, plan planFunc) {
	for _, p := range sortedKeys(r.fx.Unchecked) {
		if !gapID.MatchString(r.fx.Unchecked[p]) {
			r.failf("Fixture.Unchecked names %s without the H-<n> of the documented gap that lets other bytes through: %q", p, r.fx.Unchecked[p])
		}
	}
	ctx := context.Background()
	w, ok := r.planWorld(fx)
	if !ok {
		return
	}
	items, err := plan(ctx, w.u)
	if err != nil {
		r.failf("%s of %s %s fails: %v", tampered, fx.Package, v, err)
		return
	}
	fetched := map[string]bool{}
	r.storePlan(ctx, w, fx, v, tampered, items, func(p string) {
		fetched[p] = true
		r.tamperedFill(ctx, w, p)
	})
	for _, p := range sortedKeys(r.fx.Unchecked) {
		if !fetched[p] {
			r.failf("Fixture.Unchecked names %s, which the download ahead of %s %s does not fetch", p, fx.Package, v)
		}
	}
}

// tamperedFill serves the planned file p with other bytes of its size, one at a time, and holds the fill of each to a refusal as integrity
// that stores nothing; a file Fixture.Unchecked names is bound by no digest, so its other bytes are stored (the first one stored stays, as
// it would in production) or refused for what the format's reader makes of them, never as integrity. After the refusals the file's own
// bytes are stored, so the plan's next file meets what it meets in production.
func (r *run) tamperedFill(ctx context.Context, w *planWorld, p string) {
	data := w.u.up.Artifacts[p]
	path := formats.Path{Path: p}
	announced, err := w.u.ra.BeforeArtifact(ctx, w.h, w.h.bareRequest(ctx, http.MethodGet, p), path)
	if err != nil || len(data) == 0 {
		return // the download ahead reported the gate's refusal; an empty file has no other bytes of its size
	}
	held := r.heldTo(w.h, path, announced)
	gap, unchecked := r.fx.Unchecked[p]
	var refused []string
	for _, at := range changedBytes(len(data)) {
		items, versions := w.h.livePaths(), w.h.versionSet()
		step, err := r.fillAt(ctx, w, p, changedAt(data, at), held)
		if step == "" {
			if !unchecked {
				r.failf("%s stored %s with its byte %d of %d changed: neither the digests its gate announces nor the format's fill check or "+
					"commit refuse a file the upstream changed under its name (R-REPO-041); a format whose documented gap lets such bytes "+
					"through names the file in Fixture.Unchecked with the gap's H-<n>", tampered, p, at, len(data))
			}
			return
		}
		if !maps.Equal(items, w.h.livePaths()) || !maps.Equal(versions, w.h.versionSet()) {
			r.failf("%s: %s refused %s with its byte %d changed and something was stored all the same: a refused fill stores nothing "+
				"(R-REPO-041)", tampered, step, p, at)
		}
		switch isIntegrity := integrity(err); {
		case unchecked && isIntegrity:
			refused = append(refused, fmt.Sprintf("byte %d: %s: %v", at, step, err))
		case !unchecked && !isIntegrity:
			r.failf("R-CUR-034 a tampered file is integrity: %s: %s refused %s with its byte %d changed as %v, which the download queue "+
				"does not classify integrity: a refusal of other bytes under a file's name carries the engine's %s or a code of the "+
				"class integrity (%s), and no bound of Quader's", tampered, step, p, at, err, errs.CodeUpstreamIntegrityMismatch,
				strings.Join(integrityCodes(), ", "))
		}
	}
	if len(refused) > 0 {
		r.failf("Fixture.Unchecked says that no digest binds %s (%s), and the kit's other bytes were refused as integrity (%s): the gap "+
			"is closed, so the entry goes", p, gap, strings.Join(refused, "; "))
	}
	_, _ = r.fillAt(ctx, w, p, data, held)
}

// integrityCodes are the codes the download queue classifies integrity (the rows of codeRows in internal/proxy, remote-curation.md
// R-CUR-034): the kit cannot import the engine, and TestR_CUR_034_TheKitsIntegrityCodesAreTheQueues holds this list to its rows.
func integrityCodes() []string {
	return []string{
		errs.CodeUpstreamIntegrityMismatch, errs.CodeUpstreamDigestMissing, errs.CodeOCIDigestInvalid, errs.CodeOCISizeInvalid,
		errs.CodeDebUpstreamSignatureInvalid, errs.CodeAPKUpstreamSignatureInvalid, errs.CodeAPKIdentityMismatch,
		errs.CodeRPMUpstreamSignatureInvalid, errs.CodeDebIndexMismatch, errs.CodeTerraformUpstreamUnverified, errs.CodeVSXUpstreamSignatureInvalid,
		errs.CodeVSXUpstreamKeyUntrusted, errs.CodeHexUpstreamUnverified,
	}
}

// integrity reports whether the download queue classifies the refusal err integrity, as proxy.Describe does: no bound of Quader's in its
// chain (which is class bound whatever the code) and a code of the class integrity on its first Quader error.
func integrity(err error) bool {
	if _, bounded := errs.BoundOf(err); bounded {
		return false
	}
	e, ok := errs.As(err)
	return ok && slices.Contains(integrityCodes(), e.Code)
}

// changedBytes are the positions of the byte changed in a file of n bytes: its first, its middle and its last, each once.
func changedBytes(n int) []int {
	var out []int
	for _, at := range []int{0, n / 2, n - 1} {
		if len(out) == 0 || out[len(out)-1] != at {
			out = append(out, at)
		}
	}
	return out
}

// changedAt is data with its byte at changed: other bytes of the same size.
func changedAt(data []byte, at int) []byte {
	out := append([]byte(nil), data...)
	out[at] ^= 0xff
	return out
}

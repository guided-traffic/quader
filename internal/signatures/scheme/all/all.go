// Package all is the dispatch of the job signature-verify to the verifier of a signature's scheme (signatures.md R-SIG-006, R-SIG-013):
// the bounds that sit outside the libraries (an object above signatures.max_object_size is not read), the time bound of one check, the
// recovery of a panic in a library, recorded as malformed (content_unreadable), and the refusal of a result the signature's row cannot
// hold (held.go).
package all

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/panics"
	"github.com/guided-traffic/quader/internal/signatures"
	"github.com/guided-traffic/quader/internal/signatures/scheme"
	"github.com/guided-traffic/quader/internal/signatures/scheme/apkrsa"
	"github.com/guided-traffic/quader/internal/signatures/scheme/conanplugin"
	"github.com/guided-traffic/quader/internal/signatures/scheme/gemx509"
	"github.com/guided-traffic/quader/internal/signatures/scheme/notation"
	"github.com/guided-traffic/quader/internal/signatures/scheme/nugetcms"
	"github.com/guided-traffic/quader/internal/signatures/scheme/openpgp"
	"github.com/guided-traffic/quader/internal/signatures/scheme/openvsx"
	"github.com/guided-traffic/quader/internal/signatures/scheme/rawkey"
	"github.com/guided-traffic/quader/internal/signatures/scheme/sigstore"
	"github.com/guided-traffic/quader/internal/workmem"
)

// verifier is the check of one family of schemes.
type verifier func(ctx context.Context, in scheme.Input) (scheme.Output, error)

// verifierOf is the check of a scheme's family; ok is false for a scheme Quader does not read.
func verifierOf(name string) (verifier, bool) {
	switch name {
	case signatures.SchemeSigstoreBundle, signatures.SchemeCosignLegacy, signatures.SchemePEP740:
		return sigstore.Check, true
	case signatures.SchemeNotationJWS, signatures.SchemeNotationCOSE:
		return notation.Check, true
	case signatures.SchemeNuGetCMS:
		return nugetcms.Check, true
	case signatures.SchemeOpenPGP:
		return openpgp.Check, true
	case signatures.SchemeNPMRegistry, signatures.SchemePublicKey:
		return rawkey.Check, true
	case signatures.SchemeAPKRSA:
		return apkrsa.Check, true
	case signatures.SchemeGemX509:
		return gemx509.Check, true
	case signatures.SchemeOpenVSXEd25519:
		return openvsx.Check, true
	}
	return nil, false
}

// Check reads and checks one signature within timeout (signatures.check_timeout; 0 none). A scheme Quader does not read, and a role of
// attestation without a signature (scheme unknown), is unsupported (scheme_unknown), a Conan signing plugin's under its name; an object above the bound is malformed
// (limits_exceeded) without a read; a panic of a verifier is malformed (content_unreadable). An error is a check that could not run
// ([scheme.ErrTransient]); a check past its time is one too.
func Check(ctx context.Context, in scheme.Input, timeout time.Duration) (out scheme.Output, err error) {
	if in.Limits == (scheme.Limits{}) {
		in.Limits = scheme.DefaultLimits()
	}
	verify, ok := verifierOf(in.Scheme)
	if !ok && conanplugin.Reads(in) {
		verify, ok = conanplugin.Check, true
	}
	if !ok {
		return final(in, signatures.StateUnsupported, signatures.ReasonSchemeUnknown), nil
	}
	return run(ctx, in, timeout, verify)
}

// CheckUpload checks one PEP 740 attestation of an upload while the upload waits (R-SIG-081) with sigstore.CheckUpload, under the same
// bounds, time bound and recovery as [Check]: the scheme is pep740 whatever in names.
func CheckUpload(ctx context.Context, in scheme.Input, timeout time.Duration) (scheme.Output, error) {
	if in.Limits == (scheme.Limits{}) {
		in.Limits = scheme.DefaultLimits()
	}
	in.Scheme = signatures.SchemePEP740
	if in.ObjectSize == 0 {
		in.ObjectSize = int64(len(in.Raw))
	}
	return run(ctx, in, timeout, sigstore.CheckUpload)
}

// waitStep is the least time after which a check that waited for room is looked at again.
const waitStep = 10 * time.Millisecond

// run runs a verifier within the bounds of R-SIG-013, the time bound and the recovery of a panic. The time a verifier waits for room in the
// replica's memory is not the check's: the guard bounds it and answers with its own refusal.
func run(ctx context.Context, in scheme.Input, timeout time.Duration, verify verifier) (out scheme.Output, err error) {
	if in.ObjectSize > in.Limits.MaxObjectSize || int64(len(in.Raw)) > in.Limits.MaxObjectSize {
		return final(in, signatures.StateMalformed, signatures.ReasonLimitsExceeded), nil
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var up <-chan time.Time // never without a timeout
	if timeout > 0 {
		up = time.After(timeout)
	}
	start, waited := time.Now(), workmem.Waited(ctx)
	type answer struct {
		out scheme.Output
		err error
	}
	done := make(chan answer, 1)
	// The library runs on a goroutine of its own, so that the time bound can leave it; its panic is logged with its stack and is the
	// signature's malformed state (R-ARCH-028).
	var a answer
	panics.Go(observability.LoggerFrom(ctx), "a signature verifier", func() {
		a.out, a.err = verify(ctx, in)
	}, func(err error) {
		if err != nil {
			a = answer{out: final(in, signatures.StateMalformed, signatures.ReasonContentUnreadable)}
		}
		done <- a
	})
	for {
		select {
		case a := <-done:
			if a.err != nil && !errors.Is(a.err, scheme.ErrTransient) {
				a.err = fmt.Errorf("%w: %w", scheme.ErrTransient, a.err)
			}
			if a.err == nil {
				a.out = settle(in, a.out)
			}
			return a.out, a.err
		case <-up:
			own := time.Since(start) - (workmem.Waited(ctx) - waited)
			if own >= timeout {
				return scheme.Output{}, fmt.Errorf("%w: %w", scheme.ErrTransient, context.DeadlineExceeded)
			}
			up = time.After(max(timeout-own, waitStep))
		case <-ctx.Done():
			return scheme.Output{}, fmt.Errorf("%w: %w", scheme.ErrTransient, context.Cause(ctx))
		}
	}
}

// final is a result the dispatch decides without a verifier.
func final(in scheme.Input, state signatures.State, reason string) scheme.Output {
	return scheme.Output{Result: signatures.Result{State: state, Reason: reason, Role: in.Role}}
}

// settle fills what a verifier left, the role it did not correct and a state it did not set, and holds the result to what the
// signature's row takes ([held]). Every verdict of every scheme passes it.
func settle(in scheme.Input, o scheme.Output) scheme.Output {
	if o.Result.Role == "" || !signatures.RoleValid(o.Result.Role) {
		o.Result.Role = in.Role
	}
	if !o.Result.State.Valid() || o.Result.State == signatures.StatePending {
		o.Result.State, o.Result.Reason = signatures.StateMalformed, signatures.ReasonContentUnreadable
	}
	return held(o)
}

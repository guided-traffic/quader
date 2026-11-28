package cluster

import (
	"context"
	"fmt"

	"github.com/valkey-io/valkey-go"
)

// The installation mark (R-BAS-136, Q-BAS-534 to Q-BAS-536). A main installation marks its Valkey: every replica writes
// installationMark at its first connection (a step of checkAccess) and with every health probe. A Bastion reads the mark
// before it writes anything, after every primary change and with every probe, and refuses a marked Valkey for the life of
// the process: the client closes, never reconnects, and the replica counts its limits per replica, as a Bastion without
// Valkey does. The main installation never reads the mark and never refuses anything a Bastion writes.

// markRefusal is the reason text of a client that found the mark.
const markRefusal = "the Valkey carries the main installation's mark " + installationMarkKey + "; a Bastion does not use it"

// WithInstallationMark makes the client mark its Valkey as a main installation's (R-BAS-136): the main installation's
// wiring sets it.
func WithInstallationMark() ValkeyOption { return func(o *valkeyOptions) { o.markInstallation = true } }

// WithMarkRefusal makes the client read the installation mark before any write and refuse a marked Valkey (R-BAS-136):
// the Bastion's shared state sets it.
func WithMarkRefusal() ValkeyOption { return func(o *valkeyOptions) { o.refuseMarked = true } }

// Refused reports whether the client found the main installation's mark and closed for good (R-BAS-136).
func (v *Valkey) Refused() bool {
	v.mu.RLock()
	defer v.mu.RUnlock()
	return v.refused
}

// readMark reports whether the Valkey of c holds the installation mark, whatever its value: only a main installation
// writes the key. A NOPERM is returned as the configuration error it is (the Bastion's ACL rule names the key).
func (v *Valkey) readMark(c valkey.Client) (bool, error) {
	ctx, cancel := context.WithTimeout(v.ctx, v.cfg.CommandTimeout)
	defer cancel()
	err := c.Do(ctx, c.B().Get().Key(installationMarkKey).Build()).Error()
	switch {
	case valkey.IsValkeyNil(err):
		return false, nil
	case err != nil:
		return false, fmt.Errorf("the read of the installation mark %s: %w", installationMarkKey, err)
	}
	return true, nil
}

// checkMark reads the mark on the client's connection and refuses on it. It returns the error of a read that did not
// answer, for the caller to report; a refusal returns nil and leaves the client closed.
func (v *Valkey) checkMark(c valkey.Client) (refused bool, err error) {
	marked, err := v.readMark(c)
	if err != nil {
		return false, err
	}
	if marked {
		v.refuse(c)
	}
	return marked, nil
}

// refuse closes the client for the life of the process (Q-BAS-535): the connections close, the background loops stop,
// and every call answers ErrUnavailable, so the shared state runs its local forms. It logs one ERROR.
func (v *Valkey) refuse(c valkey.Client) {
	v.mu.Lock()
	first := !v.refused
	v.refused = true
	cur := v.client
	v.client = nil
	v.connectErr, v.connectCode, v.startupErr = "", ReasonNone, nil
	v.mu.Unlock()
	v.cancel()
	if c != nil && c != cur {
		c.Close()
	}
	if cur != nil {
		cur.Close()
	}
	if first {
		v.log.Error("The Valkey of this Bastion carries the main installation's mark ("+installationMarkKey+
			"): the Bastion does not use it and counts its limits per replica; give the Bastion a Valkey of its own (valkey.sentinel.addresses)",
			"reason_code", string(ReasonForeignInstallation))
	}
	v.markAnswered()
	v.reevaluate()
}

// markStep is the access check's write of the mark (checkAccess), so that a user who may not write it is refused before
// the first readiness like one who may not write the probe key.
func (v *Valkey) markStep(c valkey.Client) accessStep {
	return accessStep{
		"the write of the installation mark",
		c.B().Set().Key(installationMark.name).Value(installationMarkValue).Px(installationMark.ttl).Build(),
	}
}

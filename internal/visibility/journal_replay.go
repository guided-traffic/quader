package visibility

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The replay of the installation's visibility settings (R-AUTHZ-036, R-HA-054, Q-AUTHZ-9160). A restore to t brings them back as they
// were at t. The replay lowers the default level again and restricts again what was restricted after t; it never raises the default and
// never lifts a restriction. The settings are read in the transaction that creates or changes an object, so no cache is told.

func init() {
	journal.Register(journal.Handler{Domain: "authz", Events: []string{audit.EventSettingsVisibilityChanged}, Apply: replaySettings})
}

// narrowing is the journal entry of settings.visibility.changed: the level a lowered default came to, empty when the change did not lower
// it, and the levels the change restricted.
type narrowing struct {
	DefaultLowered   string   `json:"defaultLowered,omitempty"`
	LevelsRestricted []string `json:"levelsRestricted,omitempty"`
}

// narrowingOf returns what a change of the rules narrows; ok is false for a change that narrows nothing.
func narrowingOf(before, after Rules) (n narrowing, ok bool) {
	if Above(before.Default, after.Default) {
		n.DefaultLowered = after.Default
	}
	for _, level := range after.Restricted {
		if !before.IsRestricted(level) {
			n.LevelsRestricted = append(n.LevelsRestricted, level)
		}
	}
	return n, n.valid()
}

// valid reports whether the entry names something, and levels only.
func (n narrowing) valid() bool {
	for _, level := range n.LevelsRestricted {
		if !Valid(level) {
			return false
		}
	}
	return (n.DefaultLowered == "" && len(n.LevelsRestricted) > 0) || Valid(n.DefaultLowered)
}

// apply returns the rules with the narrowing on top. A default is never restricted (Q-AUTHZ-284): one that the entry restricts goes down
// to the next level that is not. When there is none, private is the default and is not restricted, and open is true: private is the
// most closed level, so who may choose it lets nobody read more.
func (n narrowing) apply(cur Rules) (next Rules, open bool) {
	next.Default = cur.Default
	if n.DefaultLowered != "" {
		next.Default = Lower(cur.Default, n.DefaultLowered)
	}
	next.Restricted = Normalize(append(slices.Clone(cur.Restricted), n.LevelsRestricted...))
	if next.Default = next.Highest(next.Default, false); next.Default == "" {
		next.Default = Private
		next.Restricted = slices.DeleteFunc(next.Restricted, func(level string) bool { return level == Private })
		open = true
	}
	return next, open
}

func replaySettings(ctx context.Context, tx meta.Tx, _ journal.Env, o journal.Object) (journal.Result, error) {
	var n narrowing
	if !o.Into(&n) || !n.valid() {
		return o.Malformed("defaultLowered and levelsRestricted name no level"), nil
	}
	qs, err := Queries(tx)
	if err != nil {
		return journal.Result{}, err
	}
	rows, err := qs.VisibilityDefaultLock(ctx)
	if err != nil {
		return journal.Result{}, err
	}
	if len(rows) != 1 {
		return journal.Result{}, errors.New("visibility: the settings row is missing")
	}
	cur := Rules{Default: rows[0].DefaultLevel, Restricted: Normalize(rows[0].RestrictedLevels)}
	next, open := n.apply(cur)
	r := o.Result(journal.AlreadyInEffect, "visibility")
	if open {
		r = o.Result(journal.Skipped, "visibility (private is the default level and is not restricted)")
		r.Detail = json.RawMessage(`{"notRestricted":["private"]}`)
	}
	if next.Default == cur.Default && slices.Equal(next.Restricted, cur.Restricted) {
		return r, nil
	}
	if _, err := qs.VisibilityDefaultSet(ctx, q.VisibilityDefaultSetParams{Level: next.Default, Restricted: next.Restricted}); err != nil {
		return journal.Result{}, fmt.Errorf("visibility: replay the settings: %w", err)
	}
	r.Outcome = journal.Applied
	return r, nil
}

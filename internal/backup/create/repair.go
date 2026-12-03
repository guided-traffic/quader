package create

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/guided-traffic/quader/internal/backup"
	"github.com/guided-traffic/quader/internal/backup/format"
	"github.com/guided-traffic/quader/internal/backup/target"
	"github.com/guided-traffic/quader/internal/blob/blobcrypt"
	storagekeys "github.com/guided-traffic/quader/internal/blob/keys"
)

// repairMark says why an inherited pool object is not inherited but copied again (R-BAK-032 item 8): verify found it damaged
// (mark), or a read or the scrub found a copy corrupt that it may have been taken from since the previous backup (suspect).
type repairMark struct {
	mark    *backup.PoolMark
	suspect *backup.CorruptCopy
}

// why is the mark in words, for the log and the run's warning.
func (m repairMark) why() string {
	if m.mark != nil {
		s := fmt.Sprintf("verify found it %s on %s", m.mark.Kind, m.mark.FoundAt.Format("2006-01-02 15:04:05Z07:00"))
		if m.mark.RunID != "" {
			s += " (run " + m.mark.RunID + ")"
		}
		if m.mark.Detail != "" {
			s += ": " + m.mark.Detail
		}
		return s
	}
	c := m.suspect
	return fmt.Sprintf("the %s found the copy on connection %s corrupt (%s) on %s", c.Source, c.Connection, c.Reason, c.DetectedAt.Format("2006-01-02 15:04:05Z07:00"))
}

// errSameWrite is a copy that is the very write the damaged pool object was taken from: tried after every other copy.
var errSameWrite = errors.New("the copy is the write the damaged pool object was taken from")

// poolDamage reads the marks of the target's pool and the copies found corrupt since the previous backup's snapshot, before the merge
// (R-BAK-032 item 8). Without the port, or without a previous backup to inherit from, there is nothing to read.
func (r *runState) poolDamage(ctx context.Context) error {
	r.repair = map[format.Digest]repairMark{}
	r.marked = map[string]backup.PoolMark{}
	if r.d.Damage == nil || r.prev == nil {
		return nil
	}
	marks, err := r.d.Damage.PoolMarks(ctx, r.d.Cfg.Target.Location())
	if err != nil {
		return classify(fmt.Errorf("read the marks of damaged pool objects: %w", err))
	}
	for _, m := range marks {
		r.marked[m.Name()] = m
	}
	found, err := r.d.Damage.CorruptCopiesSince(ctx, r.prev.manifest.SnapshotAt)
	if err != nil {
		return classify(fmt.Errorf("read the copies found corrupt: %w", err))
	}
	r.corrupt = make(map[string]backup.CorruptCopy, len(found))
	for _, c := range found {
		conn := c.Connection
		if !c.Encrypted {
			conn = "" // a plain pool object may come from a copy on any plain connection
		}
		r.corrupt[c.Digest.Hex()+"/"+conn] = c
	}
	return nil
}

// damageOf says whether an inherited entry's pool object is marked: by verify under its name, or by a corrupt copy it may have been
// taken from, one on its storage key's connection for an encrypted object and one on a plain connection for the plain object.
func (r *runState) damageOf(e format.BlobEntry) (repairMark, bool) {
	if m, ok := r.marked[e.PoolName()]; ok {
		return repairMark{mark: &m}, true
	}
	conn := ""
	if e.Encrypted() {
		k, ok := storagekeys.ParseID(e.Pool)
		if !ok {
			return repairMark{}, false
		}
		conn = k.Connection
	}
	if c, ok := r.corrupt[e.Digest.Hex()+"/"+conn]; ok {
		return repairMark{suspect: &c}, true
	}
	return repairMark{}, false
}

// repairOne copies a marked entry again (R-BAK-032 item 8): from every present copy in the order of R-BAK-030, the write its damaged
// object was taken from last, into the pool object that copy names, which replaces the damaged one when the names are equal. An entry
// that no copy gives, or whose write over the damaged object the target refused (an object lock), keeps its inherited object when
// only a corrupt copy made it suspect or a connection did not answer, and is listed damaged when verify found the object damaged;
// either way the run says so in its result, and verify's mark stays for the next run.
func (c *copier) repairOne(ctx context.Context, w copyWork, m repairMark) error {
	e := w.e
	avoid := c.damagedWrite(ctx, e)
	var later []backup.SourceCopy
	var refused error
	try := func(cp backup.SourceCopy, avoid string) (bool, string, error) {
		pool, mode, err := c.fromCopy(ctx, e, cp, avoid)
		if err == nil {
			return true, "", c.confirmPool(ctx, e, cp, pool, mode, pinRepair)
		}
		if errors.Is(err, errSameWrite) {
			later = append(later, cp)
			return false, "", nil
		}
		reason, next := failureReason(err)
		if !next {
			return false, "", classify(fmt.Errorf("copy %s from connection %s: %w", e.Digest.Hex(), cp.Connection, err))
		}
		c.failed(cp, e, reason, err)
		if reason == "refused" {
			refused = err
		}
		return false, reason, nil
	}
	unavailable := false
	for _, cp := range c.order(w.copies) {
		done, reason, err := try(cp, avoid)
		if done || err != nil {
			return err
		}
		unavailable = unavailable || reason == "unavailable"
	}
	for _, cp := range later {
		done, reason, err := try(cp, "")
		if done || err != nil {
			return err
		}
		unavailable = unavailable || reason == "unavailable"
	}
	why := m.why()
	if refused != nil {
		why += "; the target refused the write over it: " + refused.Error()
	}
	switch {
	case m.mark != nil && !unavailable:
		lead := "no connection holds a sound copy"
		if refused != nil {
			lead = "no copy could be written"
		}
		c.unrepaired(fmt.Sprintf("%s (%s; %s, so this backup lists the blob as damaged and the next run tries again)", e.PoolName(), why, lead))
		status := "corrupt"
		if m.mark.Kind == backup.FindingMissing {
			status = "missing"
		}
		return c.damaged(ctx, e, status)
	case unavailable:
		c.unrepaired(fmt.Sprintf("%s (%s; a connection did not answer, so this backup keeps the object and the next run tries again)", e.PoolName(), why))
	case refused != nil:
		c.unrepaired(fmt.Sprintf("%s (%s; so this backup keeps the object)", e.PoolName(), why))
	default:
		c.unrepaired(fmt.Sprintf("%s (%s; no connection holds another copy, so this backup keeps the object)", e.PoolName(), why))
	}
	c.decided(nil)
	return nil
}

// damagedWrite is the wrapped data key of the record of an entry's damaged pool object, which names the write of the connection it
// was taken from (an encrypted connection gives every write its own); empty for the plain object, or when it cannot be read.
func (c *copier) damagedWrite(ctx context.Context, e format.BlobEntry) string {
	if !e.Encrypted() {
		return ""
	}
	o, err := c.r.d.Target.Head(ctx, c.r.layout.PoolObject(e))
	if err != nil {
		if !errors.Is(err, target.ErrNotFound) {
			c.r.d.Log.Warn("the damaged pool object's record could not be read; its copies are taken in the usual order", "pool", e.PoolName(), "err", err)
		}
		return ""
	}
	return o.Metadata[blobcrypt.MetaWrap]
}

// unrepaired records an entry the run could not copy again, for its result's warning.
func (c *copier) unrepaired(line string) {
	c.r.d.Log.Warn("a pool object marked damaged could not be copied again", "object", line)
	c.mu.Lock()
	c.stats.unrepaired = append(c.stats.unrepaired, line)
	c.mu.Unlock()
}

// repairWarning is the run's warning for the marked pool objects it could not copy again (R-BAK-032 item 8): every one, with why it is
// marked and what the backup holds instead, so that an operator learns it from the result, not from a restore.
func repairWarning(lines []string) string {
	return fmt.Sprintf("%d pool objects marked damaged could not be copied again: %s (R-BAK-032)", len(lines), strings.Join(lines, "; "))
}

// clearMarks ends the marks of the pool objects this run wrote again, once its manifest names them (R-BAK-032 item 8). A failure is
// logged: the next run copies those blobs once more.
func (r *runState) clearMarks(ctx context.Context) {
	if r.d.Damage == nil || len(r.copied.rewritten) == 0 {
		return
	}
	if err := r.d.Damage.ClearPoolMarks(ctx, r.d.Cfg.Target.Location(), r.copied.rewritten); err != nil {
		r.d.Log.Warn("the marks of the pool objects written again could not be deleted; the next run copies them again", "err", err)
	}
}

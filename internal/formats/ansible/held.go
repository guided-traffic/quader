package ansible

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"sort"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/ansible/galaxydoc"
	"github.com/guided-traffic/quader/internal/formats/ansible/rows"
	"github.com/guided-traffic/quader/internal/formats/ansible/version"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
)

// The versions a remote repository holds (R-ANS-017, repositories-and-proxy.md Q-REPO-494): a version whose archive the remote cached
// stays in the version list the remote serves, and counts for the collection's highest version, also after the upstream stopped listing
// it or deleted the collection, so that an install of an exact version keeps working. The list is the stored upstream pages plus the held
// versions they do not list, read from the remote's own rows (the row a cached archive's manifest wrote, Q-ANS-76) in one indexed
// statement per document request, whose digest is part of the validator.

// maxHeld bounds the held versions one request reads; a collection a remote cached more versions of lists the newest of them.
const maxHeld = 10000

// heldOf reads the versions of a collection that a remote repository holds, newest first, and the fingerprint of what they may add to its
// documents: "" when it holds none, else the hex of their digest.
func heldOf(ctx context.Context, h formats.DataPorts, repoID int64, name string) ([]rows.VersionRow, string, error) {
	st, err := storeOf(h.FormatData(ID))
	if err != nil {
		return nil, "", err
	}
	held, _, err := st.Versions(ctx, repoID, name, maxHeld, 0)
	if err != nil || len(held) == 0 {
		return nil, "", err
	}
	sum := sha256.New()
	for _, v := range held {
		for _, s := range []string{v.Version, v.RequiresAnsible} {
			_ = binary.Write(sum, binary.BigEndian, uint64(len(s)))
			sum.Write([]byte(s))
		}
		_ = binary.Write(sum, binary.BigEndian, v.PublishedAt.UnixMicro())
	}
	return held, hex.EncodeToString(sum.Sum(nil)), nil
}

// heldEntry is the entry of the version list of a held version.
func heldEntry(v rows.VersionRow) galaxydoc.VersionEntry {
	return galaxydoc.VersionEntry{Version: v.Version, RequiresAnsible: v.RequiresAnsible, CreatedAt: v.PublishedAt, UpdatedAt: v.PublishedAt}
}

// withHeldEntries is an upstream's version list with the held versions it lacks, newest first by precedence, as the upstream orders it.
func withHeldEntries(entries []galaxydoc.VersionEntry, held []rows.VersionRow) []galaxydoc.VersionEntry {
	if len(held) == 0 {
		return entries
	}
	have := make(map[string]bool, len(entries))
	for _, e := range entries {
		have[version.Number(e.Version)] = true
	}
	out := append([]galaxydoc.VersionEntry(nil), entries...)
	added := false
	for _, v := range held {
		if have[version.Number(v.Version)] {
			continue
		}
		have[version.Number(v.Version)] = true
		out = append(out, heldEntry(v))
		added = true
	}
	if added {
		sort.SliceStable(out, func(i, j int) bool { return newer(out[i].Version, out[j].Version) })
	}
	return out
}

// newer orders two versions newest first; one that does not parse sorts last.
func newer(a, b string) bool {
	va, ea := version.Parse(a)
	vb, eb := version.Parse(b)
	switch {
	case ea == nil && eb == nil:
		return version.Compare(va, vb) > 0
	case ea == nil:
		return true
	}
	return false
}

// heldHighest is the highest held version the rules deliver, "" for none.
func heldHighest(held []rows.VersionRow, set *rules.Set, pkg string) string {
	var entries []galaxydoc.VersionEntry
	for _, v := range held {
		if set == nil || set.Decide(pkg, v.Version).Delivered {
			entries = append(entries, heldEntry(v))
		}
	}
	return highestOf(entries)
}

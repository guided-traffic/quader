package conda

import (
	"errors"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/repodata"
	"github.com/guided-traffic/quader/internal/workmem"
)

// What the format keeps parsed across requests, in the replica's reading cache ([formats.Host.Readings]): a client's install reads one
// index and then many shards and files, each of which needs it. A key holds the stored document's digest, not the repository, so the
// remotes of one upstream share a reading; a changed document is a new key, so nothing is ever stale (Q-CONDA-28080).
//
//	shard-index   *remoteIndex   a remote's stored shard index, by the subdir                                        (remote.go)
//	classic-files *listedFiles   the files of a remote's stored classic index, whole or a part, by subdir and form   (classic_files.go)
//	classic-names *listedNames   the package names of a remote's stored classic index, by its path                    (classic_names.go)
//	choice        *vchoice       a virtual repository's names of a subdir, by the digest of all it was made from     (virtual.go)
const (
	readingShardIndex   = "shard-index"
	readingClassicFiles = "classic-files"
	readingClassicNames = "classic-names"
	readingChoice       = "choice"
)

// readingKey is the key of a reading of this format.
func readingKey(kind, variant string, digest [32]byte) formats.ReadingKey {
	return formats.ReadingKey{Format: ID, Kind: kind, Variant: variant, Digest: digest}
}

// What a kept reading weighs beside its texts, estimates from the sizes of the types and the room their maps leave free.
const (
	readingBytes      = 256 // a reading's own fields
	indexNameBytes    = 128 // a name of a shard index: its place in the map with the hash
	listedNameBytes   = 16  // a name of a classic index: its place in the list
	classicNameCharge = 96  // a name of a classic index while it is read: the old and the new table of the growing set, and its place in the list
	choiceNameBytes   = 240 // a name of a choice: its places in the picks, by its shard's hash and in the sorted names
	decisionBytes     = 48  // an answer of the claims
	choosingPartBytes = 128 // a name of a member while a choice is made
	choosingNameBytes = 464 // a name of the choice while it is made: the set and the lists of names, the pick, the shard index written of them
)

// bytes is what a kept shard index holds.
func (ix *remoteIndex) bytes() int64 {
	n := readingBytes + int64(len(ix.base)+len(ix.shardsBase))
	for name := range ix.shards {
		n += indexNameBytes + int64(len(name))
	}
	return n
}

// bytes is what the kept files of a classic index hold: a file is all in its place of the list.
func (l *listedFiles) bytes() int64 { return readingBytes + listedFileBytes*int64(len(l.files)) }

// bytes is what the kept names of a classic index hold.
func (l *listedNames) bytes() int64 {
	n := readingBytes + listedNameBytes*int64(len(l.names))
	for _, name := range l.names {
		n += int64(len(name))
	}
	return n
}

// bytes is what a kept choice holds.
func (c *vchoice) bytes() int64 {
	n := readingBytes + int64(len(c.body)) + decisionBytes*int64(len(c.decisions))
	for name := range c.picks {
		n += choiceNameBytes + int64(len(name))
	}
	return n
}

// choosing is what the making of one choice holds (Q-CONDA-28090): the names of all its members, at most max of them, each charged to the
// replica's memory guard before a member's part, or the choice, grows by it.
type choosing struct {
	subdir string
	names  map[string]bool
	max    int
	work   *workmem.Meter
}

// take says that a member holds the name.
func (c *choosing) take(name string) error {
	n := choosingPartBytes + int64(len(name))
	met := c.names[name]
	if !met {
		if len(c.names) >= c.max {
			return tooManyNames(c.subdir)
		}
		n += choosingNameBytes
	}
	if err := c.work.Add(n); err != nil {
		return err
	}
	if !met {
		c.names[name] = true
	}
	return nil
}

// mergeTooLarge is why an index of several members is not made: the sentence of a build (failBuild) and of a choice.
const mergeTooLarge = "The members' indexes hold more package names or records than Quader merges into one."

// tooManyNames is the 503 of a subdir whose members together list more names than one merge takes: a fact of the virtual repository's
// members, not a failure of an upstream, and the end of the build of its classic index as well.
func tooManyNames(subdir string) error {
	return errs.E(errs.Unavailable, errs.CodeUnavailable, "The index of "+subdir+" could not be built: "+mergeTooLarge,
		errs.WithCause(repodata.ErrMergeTooLarge), errs.WithRetryAfter(buildRetry))
}

// tooManyNamesToDecide is the 503 of a subdir that holds more names than Quader decides for a caller who may read some of them
// (callerFilter): a fact of the repository, which a caller who reads all of it does not meet.
func tooManyNamesToDecide(subdir string) error {
	return errs.E(errs.Unavailable, errs.CodeUnavailable, "The index of "+subdir+
		" could not be made: the repository holds more package names there than Quader decides for one caller.", errs.WithRetryAfter(buildRetry))
}

// isMergeTooLarge reports a merge or a choice past its bound.
func isMergeTooLarge(err error) bool { return errors.Is(err, repodata.ErrMergeTooLarge) }

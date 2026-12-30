package formathost

import (
	"errors"
	"path"
	"time"

	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// What the upstream catalogue remembers of a remote's folders (remote-curation.md Q-CUR-18550): a folder of which the upstream has no index,
// or refuses every one it does not lack, for the remote's notFoundTtlSeconds. It only spares a request:
//
//	document of a folder ─▶ stored ─▶ the copy
//	                     ─▶ noted  ─▶ "not there" for a missing folder, its refusal for a refused one
//	                     ─▶ else   ─▶ the upstream ─▶ the format settles the folder (discover.Folders.Done) ─▶ NoteFolder
//
// It is no note of the shadowing check (name_indexes.go), whose notes let a first publish pass: neither reads the other's.

// FolderNotesCacheName is the registered name of the notes (R-ARCH-032).
const FolderNotesCacheName = "catalogue_folder_notes"

// folderNotesEntries bounds the notes; folderNotesTTL is the longest notFoundTtlSeconds of a remote (R-REPO-028): a note carries its own
// end, which is no later.
const (
	folderNotesEntries = 4096
	folderNotesTTL     = 24 * time.Hour
)

// FolderNotes are the replica's notes, one set for every host of the process ([Bindings.KeepFolderNotes]). A nil one keeps none.
type FolderNotes struct {
	c *cache.Cache[folderKey, folderNote]
}

// folderKey is a folder of a remote as it is configured: the remote and its config_version.
type folderKey struct {
	remote  int64
	version int64
	folder  string
}

// folderNote is the end of a note and the upstream's refusal of the folder, nil for a missing one.
type folderNote struct {
	end     time.Time
	refusal *errs.Error
}

// NewFolderNotes registers the notes on reg.
func NewFolderNotes(reg *cache.Registry) (*FolderNotes, error) {
	if reg == nil {
		return nil, errors.New("formathost: no cache registry for the notes of the upstream catalogue")
	}
	return &FolderNotes{c: cache.Register(reg, FolderNotesCacheName, cache.Options[folderKey, folderNote]{
		MaxEntries: folderNotesEntries, SafetyTTL: folderNotesTTL,
	})}, nil
}

func (n *FolderNotes) get(k folderKey) (folderNote, bool) {
	if n == nil {
		return folderNote{}, false
	}
	v, ok := n.c.Get(k)
	return v, ok && time.Now().Before(v.end)
}

func (n *FolderNotes) put(k folderKey, v folderNote) {
	if n != nil {
		n.c.Set(k, v)
	}
}

// answer is what the note says of a document of the folder. A refusal is a copy, since who passes an error on may complete it (errs.Wrap).
func (v folderNote) answer() error {
	if v.refusal == nil {
		return nil
	}
	e := *v.refusal
	return &e
}

var _ discover.Noting = (*catalogueUpstream)(nil)

func (c *catalogueUpstream) folderKey(folder string) folderKey {
	return folderKey{remote: c.pu.repo.NumericID(), version: c.pu.repo.Version, folder: folder}
}

// noteOf is the note of the folder the document at p lies in; the call remembers that it was answered by one. A call the search guard
// withholds is answered by none: it has to meet its spender's refusal, not the upstream's (Q-CUR-278).
func (c *catalogueUpstream) noteOf(p string) (folderNote, bool) {
	if c.withheld {
		return folderNote{}, false
	}
	folder := path.Dir(p)
	v, ok := c.pu.m.h.o.Bindings.FolderNotes().get(c.folderKey(folder))
	if ok {
		c.mu.Lock()
		c.answered[folder] = true
		c.mu.Unlock()
	}
	return v, ok
}

// NoteFolder implements [discover.Noting]. An answer that came out of a note renews none.
func (c *catalogueUpstream) NoteFolder(folder string, refusal error) {
	ttl := time.Duration(c.pu.rem.Settings.Cache.NotFoundTTLSeconds) * time.Second
	c.mu.Lock()
	answered := c.answered[folder]
	c.mu.Unlock()
	if c.withheld || answered || ttl <= 0 {
		return
	}
	v, log := folderNote{end: time.Now().Add(ttl)}, c.pu.m.h.o.Log.With("repository", c.pu.repo.Name.String(), "folder", folder)
	if refusal != nil {
		e, ok := errs.As(refusal)
		if !ok {
			return
		}
		held := *e
		v.refusal = &held
	}
	c.pu.m.h.o.Bindings.FolderNotes().put(c.folderKey(folder), v)
	if v.refusal != nil {
		log.Info("the upstream refuses every index of a folder; the upstream catalogue leaves the folder out", "for", ttl)
		return
	}
	log.Debug("the upstream has no index of a folder; the upstream catalogue leaves the folder out", "for", ttl)
}

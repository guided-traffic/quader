package repository

import (
	"context"
	"strings"
	"sync"
)

// MaxInFrontPairs is the most pairs an [InFront] names; InFront.More says that there are more of them.
const MaxInFrontPairs = 5

// InFrontHeader is the header of an upload's answer that carries an [InFront] (repositories-and-proxy.md Q-REPO-219780).
const InFrontHeader = "Quader-Shadows"

// InFront is what the writer of a name's first version is told where the shadowing check let the write pass on their manage while a
// remote repository serves the name (repositories-and-proxy.md R-REPO-048, Q-REPO-219780): in which virtual repositories the version
// stands in front of it. It names a virtual repository only where the writer reads it, and its remote member only where they read that
// one too. Pairs is empty where they read none of the virtual repositories: how many there are is not said.
type InFront struct {
	// Repository is the local repository that holds the version, by qualified name.
	Repository string `json:"repository"`
	// Claimed says that the repository claims the name by itself: the virtual repositories then ask no remote member for it. Without a
	// claim they serve the repository's versions first.
	Claimed bool          `json:"claimed"`
	Pairs   []InFrontPair `json:"pairs"`
	// More says that there are more such pairs than MaxInFrontPairs.
	More bool `json:"more"`
}

// InFrontPair is a virtual repository the writer reads and its remote member that serves the name, "" where they do not read that one.
type InFrontPair struct {
	Virtual string `json:"virtual"`
	Remote  string `json:"remote,omitempty"`
}

// Header is the value of InFrontHeader: a dictionary of RFC 8941, whose member in lists the virtual repositories, each with its remote
// member as the parameter remote. A qualified name holds no character a string of it escapes.
func (f InFront) Header() string {
	var b strings.Builder
	b.WriteString(`repository="` + f.Repository + `"`)
	if f.Claimed {
		b.WriteString(", claimed")
	}
	b.WriteString(", in=(")
	for i, p := range f.Pairs {
		if i > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(`"` + p.Virtual + `"`)
		if p.Remote != "" {
			b.WriteString(`;remote="` + p.Remote + `"`)
		}
	}
	b.WriteByte(')')
	if f.More {
		b.WriteString(", more")
	}
	return b.String()
}

// Sentence says it in English, with the way back.
func (f InFront) Sentence() string {
	in, from := "virtual repositories you cannot open", "a remote repository"
	if len(f.Pairs) > 0 {
		virtuals, remotes, named := []string{}, []string{}, true
		for _, p := range f.Pairs {
			virtuals = appendNew(virtuals, p.Virtual)
			remotes = appendNew(remotes, p.Remote)
			named = named && p.Remote != ""
		}
		in = strings.Join(virtuals, ", ")
		if f.More {
			in += " and more"
		}
		if named && !f.More {
			from = strings.Join(remotes, ", ")
		}
	}
	if f.Claimed {
		return "With this version the package comes from " + f.Repository + " in " + in + ", no longer from " + from +
			". To undo it, delete the version and remove the claim of its name in the repository's settings, under Names."
	}
	return "With this version the package comes from " + f.Repository + " first in " + in + ", before " + from + ". To undo it, delete the version."
}

// appendNew appends s where the list does not hold it.
func appendNew(list []string, s string) []string {
	for _, l := range list {
		if l == s {
			return list
		}
	}
	return append(list, s)
}

// inFrontKey keys the InFrontNote of a request in its context.
type inFrontKey struct{}

// InFrontNote is what the answer of an upload says beside its body: what the write, once it was committed, stands in front of.
type InFrontNote struct {
	mu sync.Mutex
	f  *InFront
}

// WithInFrontNote is ctx with the note of a request, which whoever writes its answer reads.
func WithInFrontNote(ctx context.Context) (context.Context, *InFrontNote) {
	n := &InFrontNote{}
	return context.WithValue(ctx, inFrontKey{}, n), n
}

// TellInFront puts f on the note of ctx; the first one of a request stands. Without a note it does nothing.
func TellInFront(ctx context.Context, f InFront) {
	n, ok := ctx.Value(inFrontKey{}).(*InFrontNote)
	if !ok {
		return
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.f == nil {
		n.f = &f
	}
}

// Header is the value of InFrontHeader, "" where nothing was told.
func (n *InFrontNote) Header() string {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.f == nil {
		return ""
	}
	return n.f.Header()
}

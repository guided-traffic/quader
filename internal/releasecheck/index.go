// Package releasecheck looks up the newest released version of Quader (operations-and-observability.md R-OPS-1080): it reads the public
// Helm chart repository's index and keeps the newest version with its date and the outcome of the last attempt, which the admin area
// shows beside the running version.
//
//	task release-check, daily ──┐
//	a version's first start ────┼─▶ Checker.Run ─▶ GET index.yaml ─▶ Newest ─▶ Store (system_state, read by every replica)
//	the switch turned on ───────┘
//
// The index is foreign input: its bytes and the YAML tree are bounded, two fields of the entries of one chart are read, and no address
// in it is ever followed. The request names nothing of the installation.
package releasecheck

import (
	"cmp"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/guided-traffic/quader/internal/formats/yamlscan"
)

const (
	// Chart is the chart whose versions are Quader's releases.
	Chart = "quader"
	// MaxIndexBytes is the largest index read. The published one held 1,477 entries in 0.9 MiB on 2026-12-25; every release adds about
	// 2.5 KiB, so this is some 3,000 releases more.
	MaxIndexBytes = 8 << 20
	// MaxTreeBytes bounds the YAML tree by the count of what may begin a node (yamlscan.TreeCost), before it is built: an index of
	// MaxIndexBytes in the published one's shape costs about 190 MiB by that count.
	MaxTreeBytes = 256 << 20
)

// The errors of an index that is not used.
var (
	// ErrTooLarge is an index over [MaxIndexBytes] or [MaxTreeBytes].
	ErrTooLarge = errors.New("the index is larger than Quader reads")
	// ErrUnreadable is a document that is no chart repository index, or one without a released version of [Chart].
	ErrUnreadable = errors.New("the document lists no released version")
)

// Release is a released version.
type Release struct {
	// Version is vMAJOR.MINOR.PATCH, the release tag.
	Version string
	// At is when the release was published; zero when the index names no usable time.
	At time.Time
}

// plainVersion is a canonical SemVer without pre-release and build metadata: a chart's version (Q-HA-2131), so without a v.
var plainVersion = regexp.MustCompile(`^(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})$`)

// number is a parsed plain version.
type number [3]int

func parse(s string) (number, bool) {
	m := plainVersion.FindStringSubmatch(s)
	if m == nil {
		return number{}, false
	}
	var n number
	for i := range n {
		n[i], _ = strconv.Atoi(m[i+1]) // at most nine digits
	}
	return n, true
}

func (n number) compare(o number) int {
	for i := range n {
		if c := cmp.Compare(n[i], o[i]); c != 0 {
			return c
		}
	}
	return 0
}

// Newest reads an index and answers the newest released version of [Chart]. An entry whose version is no plain x.y.z is left out: a
// pre-release is never offered, and a malformed entry does not hide the others. A key given twice counts once, an alias is not followed.
func Newest(doc []byte) (Release, error) {
	if len(doc) > MaxIndexBytes || yamlscan.TreeCost(len(doc), yamlscan.Indicators(doc)) > MaxTreeBytes {
		return Release{}, ErrTooLarge
	}
	var root yaml.Node
	if err := yaml.Unmarshal(doc, &root); err != nil {
		return Release{}, fmt.Errorf("%w: it is not YAML", ErrUnreadable)
	}
	if len(root.Content) != 1 {
		return Release{}, fmt.Errorf("%w: it is empty", ErrUnreadable)
	}
	list := member(member(root.Content[0], "entries"), Chart)
	if list == nil || list.Kind != yaml.SequenceNode {
		return Release{}, fmt.Errorf("%w: it has no entries of the chart %s", ErrUnreadable, Chart)
	}
	var (
		best  Release
		top   number
		found bool
	)
	for _, e := range list.Content {
		n, ok := parse(text(member(e, "version")))
		if !ok || (found && n.compare(top) <= 0) {
			continue
		}
		top, found = n, true
		best = Release{Version: fmt.Sprintf("v%d.%d.%d", n[0], n[1], n[2])}
		if t, err := time.Parse(time.RFC3339Nano, text(member(e, "created"))); err == nil {
			best.At = t.UTC()
		}
	}
	if !found {
		return Release{}, fmt.Errorf("%w: no entry of the chart %s has a version x.y.z", ErrUnreadable, Chart)
	}
	return best, nil
}

// member is the value of a mapping's key, nil for a node that is no mapping or has no such key.
func member(n *yaml.Node, key string) *yaml.Node {
	if n == nil || n.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if k := n.Content[i]; k.Kind == yaml.ScalarNode && k.Value == key {
			return n.Content[i+1]
		}
	}
	return nil
}

// text is a scalar's text, "" for any other node.
func text(n *yaml.Node) string {
	if n == nil || n.Kind != yaml.ScalarNode {
		return ""
	}
	return n.Value
}

// Standing says how a running version stands to the newest released one.
type Standing string

// The standings.
const (
	StandingNewest      Standing = "newest"
	StandingBehind      Standing = "behind"
	StandingAhead       Standing = "ahead"
	StandingDevelopment Standing = "development" // the running build is no release: it has no place in the order
)

// Compare says how running, the version of a binary, stands to newest, a [Release.Version].
func Compare(running, newest string) Standing {
	r, ok := parseTag(running)
	n, known := parseTag(newest)
	if !ok || !known {
		return StandingDevelopment
	}
	switch r.compare(n) {
	case 0:
		return StandingNewest
	case 1:
		return StandingAhead
	}
	return StandingBehind
}

func parseTag(s string) (number, bool) {
	if len(s) == 0 || s[0] != 'v' {
		return number{}, false
	}
	return parse(s[1:])
}

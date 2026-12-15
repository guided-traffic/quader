package formathost

import (
	"context"
	"slices"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/properties"
)

// Properties at deploy through a format's protocol (storage.md R-STOR-009): every format's upload takes the header Quader-Properties,
// and the matrix parameters of its address where the dispatcher read them (formats.Request.Matrix: /files/, and Maven's own address), in
// one place, the host's spool and commit, so a format adds nothing for them. They are read once per request, held to the rules
// of a key and a value and to the reserved namespaces (the format's own included), and `annotate` is decided on every write the
// request was allowed (the coordinates the format authorized, the package and the path), or on the repository where the format
// authorized none yet, before the first body is read: a refusal spools nothing. The properties are written to the lead file of each
// commit of the request, in its transaction. A request that stores no file ignores them.

// deployProperties returns the request's properties, read and decided at its first call; nil for a request that carries none.
func (h *Host) deployProperties(ctx context.Context, rq *formats.Request, st *requestState) (properties.Set, error) {
	st.mu.Lock()
	if st.props.done {
		defer st.mu.Unlock()
		return st.props.set, st.props.err
	}
	st.mu.Unlock()
	set, err := h.readProperties(ctx, rq, st)
	st.mu.Lock()
	defer st.mu.Unlock()
	st.props.done, st.props.set, st.props.err = true, set, err
	return set, err
}

func (h *Host) readProperties(ctx context.Context, rq *formats.Request, st *requestState) (properties.Set, error) {
	if rq.Request == nil {
		return nil, nil
	}
	set, err := properties.ParseHeader(rq.Header.Values(properties.HeaderName))
	if err != nil {
		return nil, err
	}
	if set = properties.Merge(set, rq.Matrix); len(set) == 0 {
		return nil, nil
	}
	if err := set.CheckReserved(properties.NewReserved(catalog.Default().PropertyPrefixes())); err != nil {
		return nil, err
	}
	st.mu.Lock()
	var targets []authz.Coordinate
	for _, a := range st.allowed {
		if slices.Contains(a.c.Actions, authz.Deploy) {
			c := a.c
			c.Actions = []authz.Action{authz.Annotate}
			targets = append(targets, c)
		}
	}
	st.mu.Unlock()
	if len(targets) == 0 {
		targets = []authz.Coordinate{coordinate(rq, formats.Target{Actions: []formats.Action{formats.ActionAnnotate}})}
	}
	for _, c := range targets {
		d := h.o.Decider.DecideOn(ctx, rq.Index, rq.Subject, c)
		if !d.Allowed() {
			return nil, d.Err()
		}
		st.allow(c, d)
	}
	return set, nil
}

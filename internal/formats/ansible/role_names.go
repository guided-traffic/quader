package ansible

import (
	"cmp"
	"context"
	"math/rand/v2"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/panics"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
)

// The owners and names of the roles a remote's rules allow by the upstream's number (Q-ANS-30180). In mode onlyAllowed a lookup is sent only
// for one of them. A name is learned by the number, from the facts the remote keeps of the role (ansible_roles) and, where they are missing
// or older than the metadata period, from the role's document v1/roles/<id>/, a stored document as every other, whose fill writes the facts.

// The bounds of what one lookup reads by number: the documents, and how many of them at a time.
const (
	maxRoleNamesRead = 64
	roleNamesAtOnce  = 4
)

// allowedRoles are the numbers of the roles that a rule of a remote in mode onlyAllowed allows, its other rules let through and its patterns
// admit. every says that a pattern allows roles, so that no list of numbers bounds them.
func allowedRoles(rq *formats.Request, set *rules.Set) (ids []int64, every bool) {
	names, every := set.AllowedBelow(RolePrefix)
	if every {
		return nil, true
	}
	for _, n := range names {
		id, err := strconv.ParseInt(roleIDOf(n), 10, 64)
		if err == nil && set.Package(n).Delivered && rq.Repo.Admits(n, false) {
			ids = append(ids, id)
		}
	}
	return ids, false
}

// The order in which the documents of roles without a current name are read: the role last known by the name asked for, the roles never read,
// the others.
const (
	readLastKnown = iota
	readNever
	readOutdated
)

// unreadRole is a role whose name is to be read by its number, with its place in that order.
type unreadRole struct {
	id    int64
	place int
}

// namesAllowedRole reports whether folded (roleName) is the owner and name of one of the roles. It reads at most maxRoleNamesRead documents,
// in no order among those of one place, so that a later lookup reads what this one left, and reports a name that none read so far bears as
// none of the roles'. A document that cannot be read is the error of the lookup; the role last known by the name keeps it then, as a stored
// document outlives its period while the upstream cannot be asked.
func namesAllowedRole(ctx context.Context, rq *formats.Request, ids []int64, folded string) (bool, error) {
	if len(ids) == 0 {
		return false, nil
	}
	st, err := storeOf(rq.Host.FormatData(ID))
	if err != nil {
		return false, err
	}
	settings, _ := rq.Repo.Remote()
	known, err := st.RoleNames(ctx, rq.RepoRef().ID, ids, time.Duration(settings.Cache.MetadataTTLSeconds)*time.Second)
	if err != nil {
		return false, err
	}
	var todo []unreadRole
	for _, id := range ids {
		n, found := known[id]
		named := found && roleName(n.Owner, n.Name) == folded
		switch {
		case named && n.Current:
			return true, nil
		case named:
			todo = append(todo, unreadRole{id, readLastKnown})
		case !found:
			todo = append(todo, unreadRole{id, readNever})
		case !n.Current:
			todo = append(todo, unreadRole{id, readOutdated})
		}
	}
	rand.Shuffle(len(todo), func(i, j int) { todo[i], todo[j] = todo[j], todo[i] }) //nolint:gosec // spreads the reads, not a secret
	slices.SortStableFunc(todo, func(a, b unreadRole) int { return cmp.Compare(a.place, b.place) })
	for group := range slices.Chunk(todo[:min(len(todo), maxRoleNamesRead)], roleNamesAtOnce) {
		if named, err := readRoleNames(ctx, rq, group, folded); named || err != nil {
			return named, err
		}
	}
	return false, nil
}

// readRoleNames reads the documents of the roles at once and reports whether one of them bears the name; an error is that of a document that
// could not be read, where none does. A panic of one read is contained and its error (R-ARCH-028).
func readRoleNames(ctx context.Context, rq *formats.Request, group []unreadRole, folded string) (bool, error) {
	names, fails := make([]string, len(group)), make([]error, len(group))
	log := observability.LoggerFrom(ctx)
	var wg sync.WaitGroup
	wg.Add(len(group))
	for i, r := range group {
		panics.Go(log, "a read of the role document of a lookup", func() {
			names[i], fails[i] = roleNameByID(ctx, rq, strconv.FormatInt(r.id, 10))
		}, func(err error) {
			if err != nil {
				fails[i] = err
			}
			wg.Done()
		})
	}
	wg.Wait()
	for i, r := range group {
		if names[i] == folded || fails[i] != nil && r.place == readLastKnown {
			return true, nil
		}
	}
	for _, err := range fails {
		if err != nil {
			return false, err
		}
	}
	return false, nil
}

// roleNameByID is the name (roleName) of the role with the upstream's number, from its stored document: "" for a number the upstream does not
// have, which the engine remembers as every missing document, and for a role whose owner or name no lookup can carry.
func roleNameByID(ctx context.Context, rq *formats.Request, id string) (string, error) {
	doc, err := storedDocument(ctx, rq, RoleDocumentPath(id), documentVariant)
	if e, ok := errs.As(err); ok && e.Kind == errs.NotFound && e.Code == errs.CodeNotFound {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	raw, err := doc.Bytes(ctx)
	if err != nil {
		return "", err
	}
	r, ok := roleFacts(raw)
	if !ok {
		return "", nil
	}
	return roleName(r.Owner, r.Name), nil
}

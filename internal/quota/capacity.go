package quota

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The installation's capacity guard (storage.md R-STOR-029, the plan's P7, P8 and P10 of #68). An object store reports no free space
// through the S3 API, so the capacity is the operator's statement: the smallest capacity a connection without drain states
// (R-STOR-050, R-STOR-106), none stated is no guard. Two levels in percent of it decide: from the warning level Quader warns (the log,
// the audit transition, the administrators' notice) and the background additions of a remote (mirror passes, syncs, bulk downloads)
// stop; from the refusal level every client upload and every new cache fill of a remote is refused with 507 quota_exceeded, scope
// system. A level the configuration declares (storage.capacity.*) wins and is read-only; else the administrator's (system_state,
// key storage_capacity), 80 and 95 until changed.

// ScopeSystem is the scope of the capacity guard's refusal and of its background bound; its problem member quota is "system".
const ScopeSystem Scope = "system"

// The defaults of the levels while neither the configuration nor an administrator set one.
const (
	DefaultWarnPercent  = 80
	DefaultLimitPercent = 95
)

// keyCapacity is the system_state key of the administrator's levels.
const keyCapacity = "storage_capacity"

// Levels are the capacity guard's levels in force.
type Levels struct {
	WarnPercent, LimitPercent   int
	WarnDeclared, LimitDeclared bool
}

type levelsValue struct {
	WarnPercent  int `json:"warnPercent"`
	LimitPercent int `json:"limitPercent"`
}

// levelsFrom reads the levels: a declared one, else the administrator's stored one (raw, ” when never set), else the default. A
// warning level that does not stay below the refusal level (a refusal level declared below the default warning level) is taken as
// the refusal level: the warning then comes with the refusal.
func (s *Service) levelsFrom(raw string) Levels {
	l := Levels{WarnPercent: DefaultWarnPercent, LimitPercent: DefaultLimitPercent}
	if raw != "" {
		var v levelsValue
		if json.Unmarshal([]byte(raw), &v) == nil {
			if v.WarnPercent >= 1 && v.WarnPercent <= 100 {
				l.WarnPercent = v.WarnPercent
			}
			if v.LimitPercent >= 1 && v.LimitPercent <= 100 {
				l.LimitPercent = v.LimitPercent
			}
		}
	}
	if d := s.o.DeclaredWarnPercent; d > 0 {
		l.WarnPercent, l.WarnDeclared = d, true
	}
	if d := s.o.DeclaredLimitPercent; d > 0 {
		l.LimitPercent, l.LimitDeclared = d, true
	}
	l.WarnPercent = min(l.WarnPercent, l.LimitPercent)
	return l
}

// of is a level's bytes of the capacity.
func of(capacity int64, percent int) int64 {
	return int64(float64(capacity) * float64(percent) / 100)
}

// Capacity is the guard as a reader sees it: the stated capacity, the bytes stored, the levels and the state they make.
type Capacity struct {
	// Bytes is the smallest capacity a connection without drain states on this process, 0 for none (no guard).
	Bytes int64
	// Used is the live blobs' plain bytes, the folded counter and the deltas the fold has not taken yet (the tile Stored's figure).
	Used int64
	Levels
}

// The states of the capacity guard.
const (
	CapacityNone    = "none"    // no capacity is stated: no guard
	CapacityOK      = "ok"      // below the warning level
	CapacityWarning = "warning" // at or above the warning level, below the refusal level
	CapacityLimit   = "limit"   // at or above the refusal level: uploads and new cache fills are refused
)

// State is the guard's state for these figures.
func (c Capacity) State() string {
	switch {
	case c.Bytes <= 0:
		return CapacityNone
	case c.Used >= of(c.Bytes, c.LimitPercent):
		return CapacityLimit
	case c.Used >= of(c.Bytes, c.WarnPercent):
		return CapacityWarning
	}
	return CapacityOK
}

// WarnBytes and LimitBytes are the levels in bytes; 0 without a capacity.
func (c Capacity) WarnBytes() int64  { return of(c.Bytes, c.WarnPercent) }
func (c Capacity) LimitBytes() int64 { return of(c.Bytes, c.LimitPercent) }

// Capacity reads the guard as the settings and the notice show it.
func (s *Service) Capacity(ctx context.Context) (Capacity, error) {
	if s == nil {
		return Capacity{Levels: Levels{WarnPercent: DefaultWarnPercent, LimitPercent: DefaultLimitPercent}}, nil
	}
	out := Capacity{Bytes: s.o.CapacityBytes, Levels: s.levelsFrom("")}
	if s.o.DB == nil {
		return out, nil
	}
	err := s.o.DB.Read(ctx, func(db q.DBTX) error {
		qs := q.New(db)
		rows, err := qs.SystemStateRead(ctx, keyCapacity)
		if err != nil {
			return err
		}
		if len(rows) == 1 {
			out.Levels = s.levelsFrom(rows[0])
		}
		now, err := qs.StorageStoredNow(ctx)
		out.Used = now.Bytes
		return err
	})
	return out, err
}

// SetLevels stores the administrator's levels and records storage.capacity.changed in the same transaction (settings:write). nil
// keeps a level. A declared level answers 409 managed_by_config when the body changes it; a level outside 1 to 100, or a warning level
// not below the refusal level, answers 422. Setting the levels in force changes nothing and records nothing.
func (s *Service) SetLevels(ctx context.Context, actor audit.Actor, source audit.Source, warn, limit *int) (Levels, error) {
	var out Levels
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		var err error
		out, _, err = s.SetLevelsTx(ctx, tx, actor, source, warn, limit)
		return err
	})
	return out, err
}

// SetLevelsTx is SetLevels inside the caller's transaction: PUT /api/v1/settings/storage writes the levels and the trash settings of
// one revision together (R-API-012, Q-STOR-749). changed says whether the levels in force moved.
func (s *Service) SetLevelsTx(ctx context.Context, tx meta.Tx, actor audit.Actor, source audit.Source, warn, limit *int) (Levels, bool, error) {
	qs, err := queries(tx)
	if err != nil {
		return Levels{}, false, err
	}
	rows, err := qs.SystemStateRead(ctx, keyCapacity)
	if err != nil {
		return Levels{}, false, err
	}
	cur := s.levelsFrom("")
	if len(rows) == 1 {
		cur = s.levelsFrom(rows[0])
	}
	next, err := s.nextLevels(cur, warn, limit)
	if err != nil {
		return Levels{}, false, err
	}
	if next.WarnPercent == cur.WarnPercent && next.LimitPercent == cur.LimitPercent {
		return next, false, nil
	}
	raw, err := json.Marshal(levelsValue{WarnPercent: next.WarnPercent, LimitPercent: next.LimitPercent})
	if err != nil {
		return Levels{}, false, err
	}
	if err := qs.SystemStateWrite(ctx, q.SystemStateWriteParams{Key: keyCapacity, Value: string(raw), UpdatedBy: actor.ID}); err != nil {
		return Levels{}, false, err
	}
	details, err := json.Marshal(map[string]any{
		"warnPercent":  map[string]int{"from": cur.WarnPercent, "to": next.WarnPercent},
		"limitPercent": map[string]int{"from": cur.LimitPercent, "to": next.LimitPercent},
	})
	if err != nil {
		return Levels{}, false, err
	}
	err = s.o.Audit.RecordTx(ctx, tx, audit.Event{
		Type: audit.EventStorageCapacityChanged, Outcome: audit.Success, Actor: actor, Source: source,
		Subject: audit.Subject{Kind: "system", Name: "storage"}, Details: details,
	})
	return next, err == nil, err
}

// nextLevels applies a write to the levels in force, with its checks.
func (s *Service) nextLevels(cur Levels, warn, limit *int) (Levels, error) {
	next := cur
	var fields []errs.FieldError
	set := func(p *int, declared bool, member, key string, dst *int) error {
		if p == nil {
			return nil
		}
		if declared {
			if *p == *dst {
				return nil
			}
			return errs.E(errs.Conflict, errs.CodeManagedByConfig,
				"The level "+member+" is declared in the configuration ("+key+") and is changed there.")
		}
		if *p < 1 || *p > 100 {
			fields = append(fields, errs.FieldError{
				Pointer: "/capacity/" + member, Code: "out_of_range", Detail: "A level is a whole number of percent from 1 to 100.",
			})
			return nil
		}
		*dst = *p
		return nil
	}
	if err := set(warn, cur.WarnDeclared, "warnPercent", "storage.capacity.warn_percent", &next.WarnPercent); err != nil {
		return cur, err
	}
	if err := set(limit, cur.LimitDeclared, "limitPercent", "storage.capacity.limit_percent", &next.LimitPercent); err != nil {
		return cur, err
	}
	if len(fields) == 0 && next.WarnPercent >= next.LimitPercent && (warn != nil || limit != nil) {
		fields = append(fields, errs.FieldError{
			Pointer: "/capacity/warnPercent", Code: "out_of_range",
			Detail: "The warning level must be below the refusal level (" + strconv.Itoa(next.LimitPercent) + " %).",
		})
	}
	if len(fields) > 0 {
		return cur, errs.E(errs.Invalid, errs.CodeValidation, "The request is invalid.", errs.WithFields(fields...))
	}
	return next, nil
}

// decideCapacity is the guard's arithmetic at the level of percent: reached when what is stored is at or above the level, crossed
// when a declared length would take it above. It returns the level's bytes, and 0 without a capacity.
func decideCapacity(capacity, used int64, percent int, declared int64) (limit int64, over bool) {
	if capacity <= 0 {
		return 0, false
	}
	limit = of(capacity, percent)
	if used >= limit {
		return limit, true
	}
	return limit, declared > 0 && declared > limit-used
}

// CapacityExceeded is the refusal at the refusal level: 507 quota_exceeded with no Retry-After, quota and scope "system", limitBytes
// the refusal level's bytes, usedBytes the stored bytes, and a sentence that names the level, the capacity and who can change them.
func CapacityExceeded(c Capacity, declared int64) error {
	held := fmt.Sprintf("holds %s, and from %s (%d %% of the stated capacity of %s) uploads and new cache fills are refused",
		Bytes(c.Used), Bytes(c.LimitBytes()), c.LimitPercent, Bytes(c.Bytes))
	if c.Used < c.LimitBytes() && declared > 0 {
		held += fmt.Sprintf("; the upload of %s would cross it", Bytes(declared))
	}
	return errs.E(errs.InsufficientStorage, errs.CodeQuotaExceeded,
		"The storage of the installation is full: it "+held+". An instance administrator can raise the level in the storage "+
			"settings or state a larger capacity; deleting content or running cleanup rules frees space.",
		errs.WithExtension("quota", string(ScopeSystem)), errs.WithExtension("scope", string(ScopeSystem)),
		errs.WithExtension("limitBytes", c.LimitBytes()), errs.WithExtension("usedBytes", c.Used))
}

// AdmitFill decides a remote's cache fill before its upstream is asked (R-STOR-029, P10): refused with the 507 of [CapacityExceeded]
// at the refusal level of the capacity guard only. A quota never refuses a fill (fill.go). The fill's length is unknown before the
// upstream answers, so only a guard already at its level refuses.
func (s *Service) AdmitFill(ctx context.Context) error {
	if s == nil || s.o.DB == nil || s.o.CapacityBytes <= 0 {
		return nil
	}
	var row q.CapacityAdmissionRow
	if err := s.o.DB.Read(ctx, func(db q.DBTX) error {
		var err error
		row, err = q.New(db).CapacityAdmission(ctx)
		return err
	}); err != nil {
		return err
	}
	c := Capacity{Bytes: s.o.CapacityBytes, Used: row.PhysicalUsed, Levels: s.levelsFrom(row.CapacityLevels)}
	if _, over := decideCapacity(c.Bytes, c.Used, c.LimitPercent, -1); over {
		s.rejected("capacity")
		return CapacityExceeded(c, -1)
	}
	return nil
}

func (s *Service) rejected(reason string) {
	if s.o.Rejected != nil {
		s.o.Rejected(reason)
	}
}

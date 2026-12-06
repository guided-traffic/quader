package app

import (
	"sync"

	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/properties"
	"github.com/guided-traffic/quader/internal/properties/sets"
)

// The administrator's property sets (storage.md R-STOR-021, docs/developer/properties.md): one service per process, built at its
// first use, which the management API reads and writes. A set defines no property below a reserved namespace, which the format
// catalogue names.

type propertySetsState struct {
	propertySetsOnce sync.Once
	propertySetsSvc  *sets.Service
}

// propertySets returns the process's service of the property sets, nil on a process without the database (whose operations then
// answer 503).
func (a *App) propertySets() *sets.Service {
	a.propertySetsOnce.Do(func() {
		db := a.database()
		if db == nil {
			return
		}
		a.propertySetsSvc = sets.New(sets.Options{
			DB: db, Audit: a.auditRecorder(), Log: a.log.With("component", "property-sets"),
			Reserved: func() properties.Reserved { return properties.NewReserved(catalog.Default().PropertyPrefixes()) },
		})
	})
	return a.propertySetsSvc
}

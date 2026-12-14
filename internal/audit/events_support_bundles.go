package audit

// The events of the support bundles (operations-and-observability.md R-OPS-027), written as the acting instance administrator in the
// transaction that writes, reads for download or deletes the bundle's row:
//
//   - system.support_bundle_created, system.support_bundle_downloaded, system.support_bundle_deleted: bundle_id, the bundle's ID;
//     include, the resolved parameters that say what the bundle holds.
//
// The expiry of a bundle by the task support-bundle-expiry writes no event: the task run records it (R-OPS-019).

// The names of the support bundle events, for the producer.
const (
	EventSupportBundleCreated    = "system.support_bundle_created"
	EventSupportBundleDownloaded = "system.support_bundle_downloaded"
	EventSupportBundleDeleted    = "system.support_bundle_deleted"
)

const supportBundleSchema = `{"type":"object","properties":{"bundle_id":{"type":"string"},"include":{"type":"object"}},` +
	`"required":["bundle_id","include"],"additionalProperties":false}`

func init() {
	for _, name := range []string{EventSupportBundleCreated, EventSupportBundleDownloaded, EventSupportBundleDeleted} {
		Register(EventType{Name: name, Category: CategorySystem, Mode: Transactional, Schema: supportBundleSchema})
	}
}

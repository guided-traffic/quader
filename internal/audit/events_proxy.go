package audit

// The events of the remote engine (R-REPO-047, R-REPO-041, R-REPO-029, R-OPS-016).
//
// proxy.upstream_gone is transactional: the transaction that marks the document
// writes it, so a mark and its event commit together. proxy.upstream_replaced is
// too: a format whose upstream may replace what a remote holds (a release of Hex,
// formats/hex.md Q-HEX-108, with its package and version; a file of the generic
// format, R-GENERIC-021, with both sides' validators) writes it in the fill that
// removes the held file. The other four are security
// events about a request that stored nothing, so there is no transaction to join:
// they go through the asynchronous buffer, and the log copy keeps what a full buffer
// drops (R-OPS-015). tls_untrusted and egress_denied are written at most once per
// repository and host and minute by the producer, because a broken upstream fails
// every request.
//
// artifact.cached is the webhook event of a remote cache fill (R-OPS-035). Its audit
// mode is none: it is delivered to webhook subscriptions and never stored as an audit
// row (R-OPS-014 lists it as "webhook only, no audit"). The fill transaction hands it
// to the recorder like any event, which records nothing for this mode, and the
// outbox of R-OPS-035 takes it from there when that is built.

// proxy.global_offline_changed is transactional: the transaction that turns the runtime offline switch on or off writes it
// (R-REPO-031). Its details are from, to and the reason; switching on carries the journal entry, so that a restore to an earlier
// point switches the mode on again (Q-REPO-578), and switching off carries none (an optional entry).

// Names of the proxy events, for the producers.
const (
	EventProxyUpstreamGone          = "proxy.upstream_gone"
	EventProxyUpstreamDigestChanged = "proxy.upstream_digest_changed"
	EventProxyUpstreamReplaced      = "proxy.upstream_replaced"
	EventProxyIntegrityMismatch     = "proxy.integrity_mismatch"
	EventProxyTLSUntrusted          = "proxy.tls_untrusted"
	EventProxyEgressDenied          = "proxy.egress_denied"
	EventArtifactCached             = "artifact.cached"
	EventProxyGlobalOfflineChanged  = "proxy.global_offline_changed"
)

func init() {
	Register(EventType{
		Name: EventProxyGlobalOfflineChanged, Category: CategoryConfig, Mode: Transactional, Journal: JournalRevocation, Entry: EntryOptional,
		Schema: `{"type":"object","properties":{"from":{"type":"boolean"},"to":{"type":"boolean"},"reason":{"type":"string","maxLength":500}},` +
			`"required":["from","to","reason"],"additionalProperties":false}`,
	})
	Register(EventType{
		Name: EventProxyUpstreamGone, Category: CategoryRepository, Mode: Transactional,
		Schema: `{"type":"object","properties":{` +
			`"path":{"type":"string"},"variant":{"type":"string"}},` +
			`"required":["path"],"additionalProperties":false}`,
	})
	Register(EventType{
		Name: EventProxyUpstreamDigestChanged, Category: CategoryRepository, Mode: Async,
		Schema: `{"type":"object","properties":{` +
			`"path":{"type":"string"},` +
			`"cachedSha256":{"type":"string","pattern":"^[0-9a-f]{64}$"},` +
			`"announced":{"type":"object","properties":{` +
			`"sha256":{"type":"string"},"sha512":{"type":"string"},"sha1":{"type":"string"},"md5":{"type":"string"}},"additionalProperties":false},` +
			`"fetchedSha256":{"type":"string","pattern":"^[0-9a-f]{64}$"}},` +
			`"required":["path","cachedSha256"],"additionalProperties":false}`,
	})
	Register(EventType{
		Name: EventProxyUpstreamReplaced, Category: CategoryRepository, Mode: Transactional,
		Schema: `{"type":"object","properties":{` +
			`"path":{"type":"string"},"package":{"type":"string"},"version":{"type":"string"},` +
			`"cachedSha256":{"type":"string","pattern":"^[0-9a-f]{64}$"},` +
			`"announcedSha256":{"type":"string","pattern":"^[0-9a-f]{64}$"},"target":{"type":"string"},` +
			`"cachedSize":{"type":"integer","minimum":0},"upstreamSize":{"type":"integer","minimum":0},` +
			`"cachedEtag":{"type":"string"},"upstreamEtag":{"type":"string"},` +
			`"cachedLastModified":{"type":"string"},"upstreamLastModified":{"type":"string"}},` +
			`"required":["path","cachedSha256"],"additionalProperties":false}`,
	})
	// computedSha256 is absent where a format's own reader around the body found the mismatch: the event names the path alone.
	Register(EventType{
		Name: EventProxyIntegrityMismatch, Category: CategoryRepository, Mode: Async,
		Schema: `{"type":"object","properties":{` +
			`"path":{"type":"string"},` +
			`"announced":{"type":"object","properties":{` +
			`"sha256":{"type":"string"},"sha512":{"type":"string"},"sha1":{"type":"string"},"md5":{"type":"string"}},"additionalProperties":false},` +
			`"computedSha256":{"type":"string","pattern":"^[0-9a-f]{64}$"}},` +
			`"required":["path"],"additionalProperties":false}`,
	})
	Register(EventType{
		Name: EventProxyTLSUntrusted, Category: CategoryRepository, Mode: Async,
		Schema: `{"type":"object","properties":{"host":{"type":"string"},"via":{"type":"string","enum":["outbound_proxy"]}},` +
			`"required":["host"],"additionalProperties":false}`,
	})
	Register(EventType{
		Name: EventProxyEgressDenied, Category: CategoryRepository, Mode: Async,
		Schema: `{"type":"object","properties":{` +
			`"host":{"type":"string"},"address":{"type":"string"},"rule":{"type":"string"}},` +
			`"required":["host"],"additionalProperties":false}`,
	})
	Register(EventType{
		Name: EventArtifactCached, Category: CategoryContent, Mode: None, Webhook: true,
		Schema: `{"type":"object","properties":{` +
			`"path":{"type":"string"},"name":{"type":"string"},` +
			`"sha256":{"type":"string","pattern":"^[0-9a-f]{64}$"},"size":{"type":"integer","minimum":0},` +
			`"upstreamUrl":{"type":"string"},"linkedFrom":{"type":"string"}},` +
			`"required":["path","sha256","size","upstreamUrl"],"additionalProperties":false}`,
	})
}

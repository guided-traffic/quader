package iface

import (
	"encoding/json"
	"fmt"
	"slices"
	"time"
)

// The bounds of the reporting batch's usage and status (R-BAS-016, R-LIM-045, Q-LIM-308).
const (
	// MaxUsageRows bounds the rows of one batch (Q-BAS-552): a replica sends the usage of a flush in batches of at most this many
	// rows, and what its buffer could not hold per repository and subject kind in [UsageReport.Overflow] of the first.
	MaxUsageRows = 10_000
	// MaxStatusBlocks bounds the active blocks of a status, the newest first.
	MaxStatusBlocks = 100
	// MaxStatusHandovers bounds the connections of a status's handovers: twice the connections a configuration of the main
	// installation holds (8, Q-STOR-247), so that a connection renamed there does not push a live one out of a replica's account.
	MaxStatusHandovers = 16
	// MaxHandoverConnectionBytes bounds a connection's identifier in a status, MaxHandoverReasonBytes a failure's reason.
	MaxHandoverConnectionBytes = 128
	MaxHandoverReasonBytes     = 512
)

// UsageReport is the usage member of a reporting batch (R-LIM-045): what the Bastion counted per subject, credential and
// repository in buckets of BucketSeconds. Rows and Overflow are written as [] when empty.
type UsageReport struct {
	// Stream and Sequence identify a report with rows or an overflow (Q-BAS-30161): Stream is a UUID of the start of the replica's
	// process, Sequence counts its reports from 1. A replica sends one after the other and a report it got no answer for again, unchanged;
	// the main installation takes each number of a stream once. A report with neither rows nor an overflow carries none.
	Stream        string          `json:"stream,omitempty"`
	Sequence      int64           `json:"sequence,omitempty"`
	BucketSeconds int             `json:"bucketSeconds"`
	Rows          []UsageRow      `json:"rows"`
	Overflow      []UsageOverflow `json:"overflow"`
}

// MarshalJSON writes the report with [] for empty lists: the members are always present.
func (u UsageReport) MarshalJSON() ([]byte, error) {
	type plain UsageReport
	p := plain(u)
	if p.Rows == nil {
		p.Rows = []UsageRow{}
	}
	if p.Overflow == nil {
		p.Overflow = []UsageOverflow{}
	}
	return json.Marshal(p)
}

// Empty reports whether the report counts nothing.
func (u UsageReport) Empty() bool { return len(u.Rows) == 0 && len(u.Overflow) == 0 }

// UsageRow is one subject's use of one repository through the Bastion in one bucket (R-LIM-045).
type UsageRow struct {
	BucketStart time.Time `json:"bucketStart"`
	// Subject is the subject key ([SubjectLimits.Key], or the Bastion's anonymous:<address prefix>).
	Subject string `json:"subject"`
	// Credential is the presented token's ID, empty for an anonymous caller.
	Credential string `json:"credential"`
	// Repository is the qualified name "<projectKey>/<repoKey>".
	Repository string `json:"repository"`
	// Rules are the rules of the place the subject was charged against ([SubjectLimits.Rules]; an anonymous caller's address or kind
	// rule), whose most generous figures the utilisation is read against.
	Rules            []string `json:"rules"`
	Requests         int64    `json:"requests"`
	Refused          int64    `json:"refused"`
	CachedBytes      int64    `json:"cachedBytes"`
	UncachedBytes    int64    `json:"uncachedBytes"`
	UpstreamRequests int64    `json:"upstreamRequests"`
	// Limited counts refusals per figure ([FigureNames]); WouldLimit what Audit would have refused.
	Limited    map[string]int64 `json:"limited"`
	WouldLimit map[string]int64 `json:"wouldLimit"`
}

// UsageOverflow is what a replica's buffer counted beyond the rows it holds between two flushes, per repository and subject kind
// (Q-LIM-308).
type UsageOverflow struct {
	BucketStart      time.Time `json:"bucketStart"`
	SubjectKind      string    `json:"subjectKind"`
	Repository       string    `json:"repository"`
	Subjects         int64     `json:"subjects"`
	Requests         int64     `json:"requests"`
	Refused          int64     `json:"refused"`
	CachedBytes      int64     `json:"cachedBytes"`
	UncachedBytes    int64     `json:"uncachedBytes"`
	UpstreamRequests int64     `json:"upstreamRequests"`
}

// Validate checks the bounds: a stream and a sequence where the report counts something and nowhere else, a bucket length not below 0, at most [MaxUsageRows] rows, counts not below 0, and only
// figure names as the keys of limited and wouldLimit.
func (u UsageReport) Validate() error {
	if u.BucketSeconds < 0 {
		return fmt.Errorf("bastion usage: bucketSeconds %d is negative", u.BucketSeconds)
	}
	if named := servedUUID.MatchString(u.Stream) && u.Sequence > 0; named == u.Empty() || (!named && (u.Stream != "" || u.Sequence != 0)) {
		return fmt.Errorf("bastion usage: a report with rows or an overflow, and no other, needs a lowercase UUID as its stream and a sequence from 1")
	}
	if len(u.Rows) > MaxUsageRows {
		return fmt.Errorf("bastion usage: %d rows, at most %d", len(u.Rows), MaxUsageRows)
	}
	names := FigureNames()
	for i, r := range u.Rows {
		if r.Requests < 0 || r.Refused < 0 || r.CachedBytes < 0 || r.UncachedBytes < 0 || r.UpstreamRequests < 0 {
			return fmt.Errorf("bastion usage: row %d has a negative count", i)
		}
		for _, m := range []map[string]int64{r.Limited, r.WouldLimit} {
			for k, v := range m {
				if !slices.Contains(names, k) || v < 0 {
					return fmt.Errorf("bastion usage: row %d counts %q %d", i, k, v)
				}
			}
		}
	}
	for i, o := range u.Overflow {
		if o.Subjects < 0 || o.Requests < 0 || o.Refused < 0 || o.CachedBytes < 0 || o.UncachedBytes < 0 || o.UpstreamRequests < 0 {
			return fmt.Errorf("bastion usage: overflow %d has a negative count", i)
		}
	}
	return nil
}

// ReplicaStatus is the sending replica's state (R-UI-240): its cache, its throughput, who is limited and blocked now.
// Blocks is written as [] when empty.
type ReplicaStatus struct {
	// Replica is the pod name ([HeaderReplica]) and At the time of the status.
	Replica    string           `json:"replica"`
	At         time.Time        `json:"at"`
	Cache      CacheStatus      `json:"cache"`
	Throughput ThroughputStatus `json:"throughput"`
	// Limited and Blocked are what the replica knows itself: the subjects one of its budgets refused within the last five minutes, and
	// the addresses under a block it set or met. What the replicas that share their state hold together is in SharedState.
	Limited int64         `json:"limited"`
	Blocked int64         `json:"blocked"`
	Blocks  []StatusBlock `json:"blocks"`
	// Operation is the replica's own word on its disable (R-BAS-133): the way it applies and the requests it still runs, which the
	// main installation reads as its confirmation.
	Operation Operation `json:"operation"`
	// Leaving is the replica's goodbye (R-BAS-010): its last status, sent while it stops.
	Leaving bool `json:"leaving"`
	// Configuration is the configuration the replica applies now (R-BAS-093).
	Configuration ConfigurationInForce `json:"configuration"`
	// SharedState says how the replica counts its limits and blocks (R-BAS-137).
	SharedState SharedState `json:"sharedState"`
	// Handovers are the replica's direct reads from the object store since its start, one per connection a handover named
	// (R-BAS-075), ordered by connection; empty while it read none.
	Handovers []HandoverState `json:"handovers"`
}

// HandoverState is what a replica met reading the handovers of one connection of the main installation's object store since its
// start (R-BAS-075): the time of the last read whose bytes were committed, and the last handover that did not end so. A state has
// at least one of the two.
type HandoverState struct {
	// Connection is the connection's identifier as the handover named it (R-STOR-050).
	Connection string `json:"connection"`
	// LastRead is the end of the last read from the store whose bytes were committed (the outcome read); null for none.
	LastRead *time.Time `json:"lastRead"`
	// Failure is the last handover of the connection that did not end in a read; null for none.
	Failure *HandoverFailure `json:"failure"`
}

// HandoverFailure is a handover that did not end in a read (R-BAS-075): its outcome, when, the status the store answered where
// that status was the failure, and the replica's reason, which names neither the link nor a key.
type HandoverFailure struct {
	Outcome HandoverOutcome `json:"outcome"`
	At      time.Time       `json:"at"`
	// Status is the store's HTTP status where the store answered with one other than 200 (a 403, a 5xx, a redirect); null where it
	// did not answer (a connect, name or TLS error, a timeout) or its answer failed otherwise.
	Status *int   `json:"status"`
	Reason string `json:"reason"`
}

// HandoverOutcome is the outcome of a handover that did not end in a read, the label outcome of quader_bastion_handovers_total.
type HandoverOutcome string

// The outcomes of a [HandoverFailure].
const (
	// HandoverFallback: it failed before the first byte, and the forward without the offer brought the bytes.
	HandoverFallback HandoverOutcome = "fallback"
	// HandoverContinued: the read broke off after its first byte, and the fill continued from the main installation.
	HandoverContinued HandoverOutcome = "continued"
	// HandoverRefused: the bytes failed their verification, and the fill was refused.
	HandoverRefused HandoverOutcome = "refused"
)

// HandoverOutcomes are the words of [HandoverOutcome].
func HandoverOutcomes() []HandoverOutcome {
	return []HandoverOutcome{HandoverFallback, HandoverContinued, HandoverRefused}
}

// ConfigurationInForce names the configuration a replica applies now: Revision is the registration's revision it was sent with, 0 for
// the built-in one a replica runs on until its first handshake.
type ConfigurationInForce struct {
	Revision int64 `json:"revision"`
}

// SharedState is how a replica counts its limits and blocks (R-BAS-137): State is one of [SharingStates], Replicas the Bastion's
// bastion.replicas, the divisor of each figure while the replica counts alone.
type SharedState struct {
	State    Sharing `json:"state"`
	Replicas int     `json:"replicas"`
	// MinReplicas is the Bastion's bastion.min_replicas, the fewest replicas its deployment runs; null where it is not known.
	MinReplicas *int `json:"minReplicas"`
	// Blocked and Limited are what the replicas that share the state hold together (R-BAS-037): the distinct addresses under a block or
	// a sign-in timeout, and the distinct callers refused within the last five minutes. null is "not counted", never 0; both are null
	// in every state but shared.
	Blocked *int64 `json:"blocked"`
	Limited *int64 `json:"limited"`
}

// validate checks what a replica's state says of the deployment.
func (s SharedState) validate() error {
	if !slices.Contains(SharingStates(), s.State) {
		return fmt.Errorf("bastion status: sharedState.state %q", s.State)
	}
	if s.Replicas < 1 {
		return fmt.Errorf("bastion status: sharedState.replicas %d, at least 1", s.Replicas)
	}
	if m := s.MinReplicas; m != nil && (*m < 1 || *m > s.Replicas) {
		return fmt.Errorf("bastion status: sharedState.minReplicas %d, 1 to the %d replicas", *m, s.Replicas)
	}
	for _, c := range []struct {
		name string
		n    *int64
	}{{"blocked", s.Blocked}, {"limited", s.Limited}} {
		switch {
		case c.n == nil:
		case s.State != SharingShared:
			return fmt.Errorf("bastion status: sharedState.%s is a number in the state %s", c.name, s.State)
		case *c.n < 0:
			return fmt.Errorf("bastion status: sharedState.%s %d is negative", c.name, *c.n)
		}
	}
	return nil
}

// Sharing is the word of [SharedState.State], the label state of quader_bastion_shared_state (R-BAS-136).
type Sharing string

// The words of [Sharing].
const (
	// SharingShared: through the Bastion's Valkey, with every replica.
	SharingShared Sharing = "shared"
	// SharingPerReplica: without Valkey, each replica at the figures ÷ replicas.
	SharingPerReplica Sharing = "per_replica"
	// SharingUnavailable: Valkey is configured and cannot be used now; per replica until it can.
	SharingUnavailable Sharing = "unavailable"
	// SharingRefused: the configured Valkey carries the main installation's mark; per replica for the life of the process.
	SharingRefused Sharing = "refused"
)

// SharingStates are the words of [Sharing].
func SharingStates() []Sharing {
	return []Sharing{SharingShared, SharingPerReplica, SharingUnavailable, SharingRefused}
}

// Operation is what a replica applies of its registration's disable (R-BAS-133): Disabled is the way of the configuration it applies,
// null while it works; Running the requests of its callers it has in flight, a download that has started included.
type Operation struct {
	Disabled *DisableMode `json:"disabled"`
	Running  int64        `json:"running"`
}

// MarshalJSON writes the status with [] for no block and no handover: the members are always present.
func (s ReplicaStatus) MarshalJSON() ([]byte, error) {
	type plain ReplicaStatus
	p := plain(s)
	if p.Blocks == nil {
		p.Blocks = []StatusBlock{}
	}
	if p.Handovers == nil {
		p.Handovers = []HandoverState{}
	}
	return json.Marshal(p)
}

// CacheStatus is a replica's cache (R-BAS-031, R-BAS-098).
type CacheStatus struct {
	// Shared says whose cache Bytes, CapacityBytes and ProtectedBytes describe (Q-BAS-480): true for the Bastion's bucket, which
	// every replica shares and reports alike (the bucket backend), false for the replica's own volume (the volume backend).
	Shared         bool  `json:"shared"`
	Bytes          int64 `json:"bytes"`
	CapacityBytes  int64 `json:"capacityBytes"`
	Hits           int64 `json:"hits"`
	Misses         int64 `json:"misses"`
	Evictions      int64 `json:"evictions"`
	ProtectedBytes int64 `json:"protectedBytes"`
}

// ThroughputStatus is a replica's throughput (R-BAS-097): whether the cap holds a read back now, and the rate per class.
type ThroughputStatus struct {
	Limited               bool              `json:"limited"`
	BytesPerSecondByClass ThroughputClasses `json:"bytesPerSecondByClass"`
	// ShareBytesPerSecond is what the replica holds its reads to now: the deployment's share of the registration's maximum, divided by
	// the replicas while this one counts alone; null for unlimited.
	ShareBytesPerSecond *int64 `json:"shareBytesPerSecond"`
}

// ThroughputClasses are a figure per class of the throughput (R-BAS-097).
type ThroughputClasses struct {
	Anonymous int64 `json:"anonymous"`
	SignedIn  int64 `json:"signedIn"`
	Catalogue int64 `json:"catalogue"`
}

// blockReasons is the closed list of a block's reasons (Q-BAS-474), the words the Bastion's guard and budgets write.
func blockReasons() []string { return []string{"refusals", "failed_auth", "refused_requests"} }

// StatusBlock is one active block of an address (R-BAS-037): the prefix, its end and why, a word of the closed list.
type StatusBlock struct {
	Address string    `json:"address"`
	Until   time.Time `json:"until"`
	Reason  string    `json:"reason"`
}

// Validate checks the bounds: at most [MaxStatusBlocks] blocks, each with a canonical prefix and a reason of the closed list, counts not
// below 0, an operation whose way is null, soft or hard, the handovers ([validHandovers]), and, where the status names its replica, a shared state of
// [SharingStates] with at least one replica. A batch without a replica's state (no replica named) carries none.
func (s ReplicaStatus) Validate() error {
	if s.Replica != "" {
		if err := s.SharedState.validate(); err != nil {
			return err
		}
	}
	if s.Configuration.Revision < 0 {
		return fmt.Errorf("bastion status: configuration.revision %d is negative", s.Configuration.Revision)
	}
	if b := s.Throughput.ShareBytesPerSecond; b != nil && *b < 1 {
		return fmt.Errorf("bastion status: throughput.shareBytesPerSecond %d, at least 1", *b)
	}
	if d := s.Operation.Disabled; d != nil && !d.Valid() {
		return fmt.Errorf("bastion status: operation.disabled %q", *d)
	}
	if s.Operation.Running < 0 {
		return fmt.Errorf("bastion status: operation.running %d is negative", s.Operation.Running)
	}
	if len(s.Blocks) > MaxStatusBlocks {
		return fmt.Errorf("bastion status: %d blocks, at most %d", len(s.Blocks), MaxStatusBlocks)
	}
	if err := validHandovers(s.Handovers); err != nil {
		return err
	}
	for _, b := range s.Blocks {
		if !canonicalPrefix(b.Address) {
			return fmt.Errorf("bastion status: the block's address %q is no canonical prefix", b.Address)
		}
		if !slices.Contains(blockReasons(), b.Reason) {
			return fmt.Errorf("bastion status: the reason of the block of %s is none of the closed list", b.Address)
		}
	}
	c := s.Cache
	if s.Limited < 0 || s.Blocked < 0 || c.Bytes < 0 || c.CapacityBytes < 0 || c.Hits < 0 || c.Misses < 0 || c.Evictions < 0 || c.ProtectedBytes < 0 {
		return fmt.Errorf("bastion status: a negative count")
	}
	return nil
}

// validHandovers checks a status's handovers: at most [MaxStatusHandovers], each connection named once with at most
// [MaxHandoverConnectionBytes] bytes, a read or a failure, and a failure with an outcome of [HandoverOutcomes], a status from 100 to
// 599 or none, and a reason of at most [MaxHandoverReasonBytes] bytes.
func validHandovers(hs []HandoverState) error {
	if len(hs) > MaxStatusHandovers {
		return fmt.Errorf("bastion status: %d handovers, at most %d", len(hs), MaxStatusHandovers)
	}
	seen := make(map[string]bool, len(hs))
	for _, h := range hs {
		switch {
		case h.Connection == "" || len(h.Connection) > MaxHandoverConnectionBytes:
			return fmt.Errorf("bastion status: a handover's connection of %d bytes", len(h.Connection))
		case seen[h.Connection]:
			return fmt.Errorf("bastion status: the connection %q twice", h.Connection)
		case h.LastRead == nil && h.Failure == nil:
			return fmt.Errorf("bastion status: the connection %q has neither a read nor a failure", h.Connection)
		}
		seen[h.Connection] = true
		if err := validFailure(h.Connection, h.Failure); err != nil {
			return err
		}
	}
	return nil
}

// validFailure checks one connection's failure, none included.
func validFailure(connection string, f *HandoverFailure) error {
	switch {
	case f == nil:
		return nil
	case !slices.Contains(HandoverOutcomes(), f.Outcome):
		return fmt.Errorf("bastion status: the connection %q's outcome %q", connection, f.Outcome)
	case f.Status != nil && (*f.Status < 100 || *f.Status > 599):
		return fmt.Errorf("bastion status: the connection %q's status %d", connection, *f.Status)
	case len(f.Reason) > MaxHandoverReasonBytes:
		return fmt.Errorf("bastion status: the connection %q's reason of %d bytes", connection, len(f.Reason))
	}
	return nil
}

package config

import "time"

// RPM is the rpm section (formats/rpm.md R-RPM-012, R-RPM-021): the timing of the index builds of the RPM format.
type RPM struct {
	IndexDelay           time.Duration `yaml:"index_delay" default:"2s" validate:"min=1s,max=60s" doc:"Time a change of a metadata root waits before the build of its metadata starts, so a burst of uploads is one build (R-RPM-012). The delay bound of an upload to its published metadata is this value plus 5 s (jobs.poll_interval more while Valkey is unavailable)."`
	MetadataKeep         time.Duration `yaml:"metadata_keep" default:"1h" validate:"min=10m,max=168h" doc:"How long a superseded generation's metadata files stay, and a root a change of the folder depth left, so that a client that read an older repomd.xml still fetches what it names (R-RPM-012); the three newest generations stay whatever their age."`
	VirtualIndexInterval time.Duration `yaml:"virtual_index_interval" default:"60s" validate:"min=10s,max=1h" doc:"Least time between two builds of a virtual RPM repository that the periodic task rpm-index-refresh starts to look at its remote members' metadata (R-RPM-021); a local member's new metadata, a remote member's changed repomd.xml and a change of the repository build without this delay."`
	IndexWaitMax         time.Duration `yaml:"index_wait_max" default:"30s" validate:"min=1s,max=120s" doc:"The longest wait of an index state read with waitFor on an RPM repository (R-RPM-012, R-API-090); a longer request answers with the state it has reached. The wait ends at nine tenths of api.handler_timeout at the latest, so the read answers before that bound cuts it off."`
}

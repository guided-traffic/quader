package config

import "time"

// Apk is the apk section (formats/alpine.md R-APK-009): the timing of the index builds of the Alpine (apk) format.
type Apk struct {
	IndexDelay   time.Duration `yaml:"index_delay" default:"2s" validate:"min=1s,max=60s" doc:"Time a change of an architecture directory waits before the build of its two indexes starts, so a burst of uploads is one build (R-APK-009). The delay bound of an upload to its published indexes is this value plus 5 s (jobs.poll_interval more while Valkey is unavailable)."`
	IndexWaitMax time.Duration `yaml:"index_wait_max" default:"30s" validate:"min=1s,max=120s" doc:"The longest wait of an index state read with waitFor on an apk repository (R-APK-009, R-API-090); a longer request answers with the state it has reached. The wait ends at nine tenths of api.handler_timeout at the latest, so the read answers before that bound cuts it off."`
}

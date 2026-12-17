package config

import "time"

// Conda is the conda section (formats/conda.md R-CONDA-018): the timing of the built classic index of a virtual Conda repository and of a
// remote with delivery rules. The per-repository settings of the format are in the repository document, not here.
type Conda struct {
	VirtualIndexInterval time.Duration `yaml:"virtual_index_interval" default:"60s" validate:"min=10s,max=1h" doc:"Least time between two builds of the classic index (repodata.json) of one subdir of a virtual Conda repository or of a remote with delivery rules (R-CONDA-018); the old build is served until the next one is stored."`
}

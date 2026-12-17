package conda

import "github.com/guided-traffic/quader/internal/formats"

// Signatures implements formats.Format: conda's ecosystem signs no file Quader could check (R-CONDA-024, Q-CONDA-20), so nothing is
// detected or judged; Quader's receipt attestation of each stored file is R-SIG-044's row, which comes with package CONDA-11. The row of
// signatures.md R-SIG-002 says so.
func (f *Format) Signatures() formats.SignatureAdapter {
	return formats.NoSignatures(
		"no channel in use publishes signatures of its files: CEP-27's attestations are named by a record and served beside a file, and "+
			"conda and mamba check none (formats/conda.md R-CONDA-024, Q-CONDA-20)",
		"nothing until R-SIG-044's row of formats/conda.md R-CONDA-024 (package CONDA-11)")
}

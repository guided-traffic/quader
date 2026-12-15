package config

// HuggingFace is the huggingface section (formats/huggingface.md R-HF-033): when a Hugging Face client reads a file by Xet. The
// per-repository settings of the format (huggingface.downloadFiles) are in the repository document, not here.
type HuggingFace struct {
	XetReadThreshold ByteSize `yaml:"xet_read_threshold" default:"50GB" validate:"min=1MiB,max=50GB" doc:"Size above which the HEAD and the GET of a Hugging Face file carry the Xet signals (X-Xet-Hash, Link rel=xet-auth), so that hf with hf_xet reads it by Xet; a file at or below it is read by plain HTTP (R-HF-008, R-HF-033). The default is huggingface_hub's own limit of a plain-HTTP download, 50,000,000,000 bytes."`
}

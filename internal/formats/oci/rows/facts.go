package rows

import "encoding/json"

// The facts of an image (formats/oci.md R-OCI-039, R-OCI-040): what an image manifest names, kept in its order, and what the bounded
// reader of the format read of its configuration. Both are stored with the manifest's row (oci_manifests.blobs and config_facts) and
// read by the version page; they are derived from the bytes of the manifest and of the config blob and change with nothing else.

// BlobPath is the item path of a blob of an image name, "<name>/_blobs/sha256:<hex>" (R-OCI-007).
func BlobPath(name, digest string) string { return name + "/_blobs/" + digest }

// BlobDescriptor is a blob an image manifest names: its config or a layer.
type BlobDescriptor struct {
	Digest    string `json:"digest"`
	MediaType string `json:"mediaType"`
	Size      int64  `json:"size"`
	// Path is the file the layer's annotations name (formats/oci.md R-OCI-049), at most MaxLayerPath bytes; PathCut says it was cut there.
	Path    string `json:"path,omitempty"`
	PathCut bool   `json:"pathCut,omitempty"`
}

// MaxLayerPath bounds the path a layer's annotations name (formats/oci.md R-OCI-049, Q-OCI-302).
const MaxLayerPath = 512

// MaxLayers bounds the layers a row keeps; an image with more says how many are left out. A runtime stacks at most a few hundred
// layers, so the bound is never met by an image that runs.
const MaxLayers = 1000

// ImageBlobs are the config and the layers of an image manifest in the manifest's order.
type ImageBlobs struct {
	Config *BlobDescriptor  `json:"config,omitempty"`
	Layers []BlobDescriptor `json:"layers"`
	// More counts the layers beyond MaxLayers that are not kept.
	More int `json:"more,omitempty"`
}

// The kinds of a configuration a reader can read.
const (
	// ConfigImage is an image's configuration (the OCI image configuration and Docker's container image).
	ConfigImage = "image"
	// ConfigChart is a Helm chart's configuration: its Chart.yaml as JSON (formats/oci.md R-OCI-042).
	ConfigChart = "chart"
	// ConfigModel is a model's configuration, of one of the packagings of formats/oci.md R-OCI-047 (R-OCI-048).
	ConfigModel = "model"
	// ConfigWasm is a WebAssembly module's configuration of the CNCF layout (formats/oci.md R-OCI-054).
	ConfigWasm = "wasm"
)

// The reasons a configuration was not read.
const (
	// UnreadableTooLarge: the blob is larger than the bound of the reader.
	UnreadableTooLarge = "too-large"
	// UnreadableInvalid: the blob is no JSON object of the configuration's shape, or one that two readers could read differently (a key
	// twice, two keys that only differ in case, a byte that is not UTF-8).
	UnreadableInvalid = "invalid"
)

// ConfigFacts is what the reader read of a manifest's configuration. Kind says which reader; Unreadable why it read nothing. Image is
// set for an image's configuration, Chart for a Helm chart's (formats/oci.md R-OCI-042), Model for a model's (R-OCI-048), Wasm for a
// WebAssembly module's (R-OCI-054).
type ConfigFacts struct {
	Kind       string       `json:"kind"`
	Unreadable string       `json:"unreadable,omitempty"`
	Image      *ImageConfig `json:"image,omitempty"`
	Chart      *ChartConfig `json:"chart,omitempty"`
	Model      *ModelConfig `json:"model,omitempty"`
	Wasm       *WasmConfig  `json:"wasm,omitempty"`
}

// WasmConfig is what the CNCF layout's config says of a WebAssembly module (formats/oci.md R-OCI-054): when it was built and by whom, its
// os (wasip1, wasip2), and for a component (Component: its config names a world or an interface, Q-OCI-327) the world it targets, its
// exports and its imports. Every string is the config's text, at most 1 KiB; each list at most 256 items.
type WasmConfig struct {
	Created      string   `json:"created,omitempty"`
	Author       string   `json:"author,omitempty"`
	Architecture string   `json:"architecture,omitempty"`
	OS           string   `json:"os,omitempty"`
	Component    bool     `json:"component,omitempty"`
	Target       string   `json:"target,omitempty"`
	Exports      []string `json:"exports,omitempty"`
	Imports      []string `json:"imports,omitempty"`
	Omitted      *Omitted `json:"omitted,omitempty"`
}

// ModelConfig is what a model's config says of the model (formats/oci.md R-OCI-048, Q-OCI-301), each fact where its packaging names it.
// Every string is the config's text, at most 256 bytes; a list at most 16 items.
type ModelConfig struct {
	// Packaging is the packaging whose config it is: docker, modelpack or kitops (R-OCI-047).
	Packaging    string             `json:"packaging"`
	Parameters   string             `json:"parameters,omitempty"`
	Quantization string             `json:"quantization,omitempty"`
	Format       string             `json:"format,omitempty"`
	Architecture string             `json:"architecture,omitempty"`
	ContextSize  int64              `json:"contextSize,omitempty"`
	Precision    string             `json:"precision,omitempty"`
	Capabilities *ModelCapabilities `json:"capabilities,omitempty"`
	Name         string             `json:"name,omitempty"`
	Family       string             `json:"family,omitempty"`
	Version      string             `json:"version,omitempty"`
	Vendor       string             `json:"vendor,omitempty"`
	Created      string             `json:"created,omitempty"`
	Description  string             `json:"description,omitempty"`
	Licenses     []string           `json:"licenses,omitempty"`
	DocURL       string             `json:"docUrl,omitempty"`
	SourceURL    string             `json:"sourceUrl,omitempty"`
	// Files are the paths a KitOps config (the Kitfile) names for its layers, by the layer's digest (R-OCI-049); at most MaxModelFiles.
	Files   []ModelFile `json:"files,omitempty"`
	Omitted *Omitted    `json:"omitted,omitempty"`
}

// ModelCapabilities are what a ModelPack config says the model takes and gives. ToolUsage and Reasoning are nil where it says nothing.
type ModelCapabilities struct {
	InputTypes  []string `json:"inputTypes,omitempty"`
	OutputTypes []string `json:"outputTypes,omitempty"`
	ToolUsage   *bool    `json:"toolUsage,omitempty"`
	Reasoning   *bool    `json:"reasoning,omitempty"`
	Languages   []string `json:"languages,omitempty"`
}

// ModelFile is the path a config names for the layer of the digest; Cut says it was longer than MaxLayerPath.
type ModelFile struct {
	Digest string `json:"digest"`
	Path   string `json:"path"`
	Cut    bool   `json:"cut,omitempty"`
}

// MaxModelFiles bounds the files a model's config names that a row keeps; a layer past it is named by its role (R-OCI-049).
const MaxModelFiles = 256

// ChartConfig is what a Helm chart's Chart.yaml says, as `helm show chart` shows it. Every string is the chart's text, bounded.
type ChartConfig struct {
	APIVersion   string            `json:"apiVersion,omitempty"`
	Name         string            `json:"name,omitempty"`
	Version      string            `json:"version,omitempty"`
	AppVersion   string            `json:"appVersion,omitempty"`
	Description  string            `json:"description,omitempty"`
	Type         string            `json:"type,omitempty"`
	KubeVersion  string            `json:"kubeVersion,omitempty"`
	Home         string            `json:"home,omitempty"`
	Icon         string            `json:"icon,omitempty"`
	Deprecated   bool              `json:"deprecated,omitempty"`
	Keywords     []string          `json:"keywords,omitempty"`
	Sources      []string          `json:"sources,omitempty"`
	Maintainers  []ChartMaintainer `json:"maintainers,omitempty"`
	Dependencies []ChartDependency `json:"dependencies,omitempty"`
	// Annotations are sorted by key.
	Annotations []Var    `json:"annotations,omitempty"`
	Omitted     *Omitted `json:"omitted,omitempty"`
}

// ChartMaintainer is a maintainer of a chart.
type ChartMaintainer struct {
	Name  string `json:"name,omitempty"`
	Email string `json:"email,omitempty"`
	URL   string `json:"url,omitempty"`
}

// ChartDependency is a chart a chart depends on: its name, its version range and the repository it comes from.
type ChartDependency struct {
	Name       string `json:"name,omitempty"`
	Version    string `json:"version,omitempty"`
	Repository string `json:"repository,omitempty"`
	Condition  string `json:"condition,omitempty"`
	Alias      string `json:"alias,omitempty"`
}

// ImageConfig is what an image's configuration tells about how it runs and how it was built, as `docker inspect` and `docker history`
// show it. Every string is the configuration's text, bounded; nothing is interpreted beyond its type.
type ImageConfig struct {
	Created      string `json:"created,omitempty"`
	Author       string `json:"author,omitempty"`
	OS           string `json:"os,omitempty"`
	OSVersion    string `json:"osVersion,omitempty"`
	Architecture string `json:"architecture,omitempty"`
	Variant      string `json:"variant,omitempty"`

	User       string   `json:"user,omitempty"`
	WorkingDir string   `json:"workingDir,omitempty"`
	StopSignal string   `json:"stopSignal,omitempty"`
	Entrypoint []string `json:"entrypoint,omitempty"`
	Cmd        []string `json:"cmd,omitempty"`
	Shell      []string `json:"shell,omitempty"`
	OnBuild    []string `json:"onBuild,omitempty"`
	// ExposedPorts and Volumes are the keys of the configuration's objects, sorted.
	ExposedPorts []string     `json:"exposedPorts,omitempty"`
	Volumes      []string     `json:"volumes,omitempty"`
	Healthcheck  *Healthcheck `json:"healthcheck,omitempty"`
	// Env is the environment in the configuration's order, each entry split at its first "=".
	Env []Var `json:"env,omitempty"`
	// Labels are sorted by key.
	Labels []Var `json:"labels,omitempty"`
	// History is the build history, oldest first, as the configuration lists it.
	History []HistoryEntry `json:"history,omitempty"`

	// Omitted counts what a bound left out.
	Omitted *Omitted `json:"omitted,omitempty"`
}

// Var is an environment entry or a label. Cut says the value was longer than the reader keeps and ends where the bound did.
type Var struct {
	Name  string `json:"name"`
	Value string `json:"value"`
	Cut   bool   `json:"cut,omitempty"`
}

// Healthcheck is the configuration's check of a running container; the durations are nanoseconds, as the configuration states them.
type Healthcheck struct {
	Test        []string `json:"test,omitempty"`
	Interval    int64    `json:"interval,omitempty"`
	Timeout     int64    `json:"timeout,omitempty"`
	StartPeriod int64    `json:"startPeriod,omitempty"`
	Retries     int64    `json:"retries,omitempty"`
}

// HistoryEntry is one step of the build. EmptyLayer says the step added no layer (ENV, CMD, LABEL).
type HistoryEntry struct {
	Created    string `json:"created,omitempty"`
	CreatedBy  string `json:"createdBy,omitempty"`
	Comment    string `json:"comment,omitempty"`
	Author     string `json:"author,omitempty"`
	EmptyLayer bool   `json:"emptyLayer,omitempty"`
	Cut        bool   `json:"cut,omitempty"`
}

// Omitted counts the entries a bound of the reader left out of each list, and whether a single string was cut.
type Omitted struct {
	Env     int  `json:"env,omitempty"`
	Labels  int  `json:"labels,omitempty"`
	History int  `json:"history,omitempty"`
	Other   int  `json:"other,omitempty"`
	Cut     bool `json:"cut,omitempty"`
}

// TagFacts is a tag's manifest with what the version page shows of it beyond TagView (R-OCI-039 to R-OCI-041): its annotations and,
// for an image manifest, its blobs and its configuration; an index adds the same of its children the repository holds, in platform
// order, no more than asked for: a summary the first platform alone (Q-OCI-86080).
type TagFacts struct {
	VersionID int64
	// RepoID is the repository that holds the tag.
	RepoID   int64
	Image    ManifestFacts
	Children []ManifestFacts
}

// ManifestFacts are the facts of one manifest row. Blobs, ConfigFacts and ChartFiles are nil when they were not asked for or are not
// known.
type ManifestFacts struct {
	// Platform is the platform the index names the child with; "" for the tag's own manifest.
	Platform string
	Digest   [32]byte
	// MediaType and ArtifactType are the manifest's media type and its artifact type (its own, else its config's), which name its kind.
	MediaType    string
	ArtifactType string
	// ConfigMediaType is the media type of an image manifest's config, "" for an index; with ArtifactType it names a model (R-OCI-047).
	ConfigMediaType string
	// Image is whether the manifest is an image the image scanning scans, as recorded at its commit (oci_manifests.image): such a
	// manifest is no model, whatever it calls itself (R-OCI-047).
	Image        bool
	Annotations  json.RawMessage
	ConfigDigest *[32]byte
	Blobs        json.RawMessage
	ConfigFacts  json.RawMessage
	// ChartFiles is the JSON of a Helm chart's README and values read once from its content layer (chartarchive.Docs, Q-OCI-348); nil
	// while they are not read, and when they were not asked for.
	ChartFiles json.RawMessage
	// ConfigStored is whether the repository holds the configuration's blob, asked only while the configuration is not read: a stored
	// one waits for the job that reads it, one that is not stored is read once a client pulls the image through the repository.
	ConfigStored bool
	// ChartDeprecated is whether the manifest is a Helm chart's whose Chart.yaml says `deprecated: true`, read with every summary: one bit
	// of the configuration that marks the version in every list (R-API-085). Always false for an index's child.
	ChartDeprecated bool
}

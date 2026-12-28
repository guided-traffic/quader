package formats

// Reference is what a text names that another format's document writes for an artifact of this format (a Helm chart's image): the
// registry, the package, and the version or the digest its clients would fetch.
type Reference struct {
	// Host is the registry's host in lower case, with its port when it is not that of HTTPS: the host the format's clients ask, their own
	// default included (OCI: "docker.io" for an image without a host).
	Host string
	// Name is the package's normalized name in that registry.
	Name string
	// Version is the version the text names, or the one the clients take when it names neither a version nor a digest (OCI: "latest"); ""
	// for a text that names a digest alone.
	Version string
	// Digest is "sha256:<hex>" when the text pins the content, "" otherwise. The clients fetch by it, whatever Version says.
	Digest string
}

// ReferenceReader is the optional interface of a [Format] whose artifacts other formats' documents name by a text of its own grammar
// (formats/helm.md R-HELM-022: the images a chart's annotation names, ADR-938): the core resolves such a text to a version the
// installation holds, and the format alone knows how its clients read it.
//
// Both methods are constants of the format: they read nothing but their arguments and make no request.
type ReferenceReader interface {
	// ReadReference reads the text as the format's clients do; ok is false for a text they would refuse.
	ReadReference(text string) (r Reference, ok bool)
	// ReferencedAt returns the name the referenced package has in a remote repository with the upstream URL; ok is false when the upstream
	// is another registry, or a part of the registry (a namespace prefix) that does not hold the package. A package of the same name in
	// another registry is another package.
	ReferencedAt(upstreamURL string, r Reference) (name string, ok bool)
}

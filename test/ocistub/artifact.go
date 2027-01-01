package ocistub

// Artifacts beside the generated corpus: an OCI manifest of one config and its layers, each of a media type the test names, the shape
// in which a publisher ships a file through a registry (the image scanning's database, vulnerability-scanning.md R-VULN-044, is one
// layer of application/vnd.aquasec.trivy.db.layer.v1.tar+gzip; a Helm chart is its content layer and its provenance layer). A test adds
// one to a stub that serves nothing else with Empty and PutArtifact or PutLayers; the counts, the modes and the failures apply to it as
// to the corpus.

// Empty is a corpus without repositories: a stub that serves only what a test adds to it starts without the cost of Default.
func Empty() *Corpus { return newCorpus() }

// PutArtifact adds name:tag as an OCI image manifest of the config and the one layer, and returns the digests of the manifest and the
// layer. Adding the same tag again moves it to the new manifest; the earlier manifest and its blobs stay, served by their digests.
func (s *Server) PutArtifact(name, tag, configType string, config []byte, layerType string, layer []byte) (manifest, layerDigest string) {
	manifest, layers := s.PutLayers(name, tag, configType, config, Layer{MediaType: layerType, Data: layer})
	return manifest, layers[0]
}

// Layer is one layer of [Server.PutLayers]: its media type, its bytes, the annotations of its descriptor (cosign's older layout keeps
// a signature there) and its urls (a foreign layer's).
type Layer struct {
	MediaType   string
	Data        []byte
	Annotations map[string]string
	URLs        []string
}

// PutReferrer adds a referrer of the manifest subject of name: an OCI image manifest of the artifact type, the empty config and the layers,
// whose subject is that manifest. It joins the subject's referrers, and the subject's referrers tag sha256-<hex> moves to the index of
// them, as a registry without the referrers API keeps the tag schema's fallback. It returns the digests of the manifest and of each layer;
// a subject the stub does not hold is a mistake of the test and panics.
func (s *Server) PutReferrer(name, subject, artifactType string, layers ...Layer) (manifest string, layerDigests []string) {
	return s.putReferrer(name, subject, artifactType, MediaOCIEmpty, []byte("{}"), layers)
}

// PutImageReferrer is PutReferrer for a referrer that is an image: under an image's config, with the artifact type of a tool.
func (s *Server) PutImageReferrer(name, subject, artifactType string, config []byte, layers ...Layer) (manifest string, layerDigests []string) {
	return s.putReferrer(name, subject, artifactType, "application/vnd.oci.image.config.v1+json", config, layers)
}

func (s *Server) putReferrer(name, subject, artifactType, configType string, config []byte, layers []Layer) (manifest string, layerDigests []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, sub := s.c.repos[name], s.c.manifests[subject]
	if r == nil || sub == nil || !r.members[subject] {
		panic("ocistub: PutReferrer of " + subject + ", which " + name + " does not hold")
	}
	descs := make([]Descriptor, 0, len(layers))
	for _, l := range layers {
		d := s.c.addBlob(r, l.Data)
		layerDigests = append(layerDigests, d)
		descs = append(descs, Descriptor{MediaType: l.MediaType, Digest: d, Size: int64(len(l.Data)), Annotations: l.Annotations})
	}
	o := s.c.addManifest(r, MediaOCIManifest, imageManifest{
		SchemaVersion: 2, MediaType: MediaOCIManifest, ArtifactType: artifactType,
		Config: Descriptor{MediaType: configType, Digest: s.c.addBlob(r, config), Size: int64(len(config))},
		Layers: descs, Subject: ptr(sub.descriptor()),
	})
	r.referrers[subject] = append(r.referrers[subject], o.digest)
	fallback := s.c.referrersIndex(r, subject, "")
	s.c.manifests[fallback.digest] = fallback
	r.members[fallback.digest] = true
	r.tags[FallbackTag(subject)] = fallback.digest
	return o.digest, layerDigests
}

// PutLayers adds name:tag as an OCI image manifest of the config and the layers in their order, and returns the digests of the manifest
// and of each layer. A tag added again moves as with PutArtifact.
func (s *Server) PutLayers(name, tag, configType string, config []byte, layers ...Layer) (manifest string, layerDigests []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.c.repos[name]
	if r == nil {
		r = newRepoDef()
		s.c.repos[name] = r
	}
	cd := s.c.addBlob(r, config)
	descs := make([]Descriptor, 0, len(layers))
	for _, l := range layers {
		d := s.c.addBlob(r, l.Data)
		layerDigests = append(layerDigests, d)
		descs = append(descs, Descriptor{MediaType: l.MediaType, Digest: d, Size: int64(len(l.Data)), Annotations: l.Annotations, URLs: l.URLs})
	}
	o := s.c.addManifest(r, MediaOCIManifest, map[string]any{
		"schemaVersion": 2, "mediaType": MediaOCIManifest,
		"config": Descriptor{MediaType: configType, Digest: cd, Size: int64(len(config))},
		"layers": descs,
	})
	r.tags[tag] = o.digest
	return o.digest, layerDigests
}

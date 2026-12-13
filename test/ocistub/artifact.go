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

// Layer is one layer of [Server.PutLayers]: its media type, its bytes and the annotations of its descriptor (cosign's older layout keeps
// a signature there).
type Layer struct {
	MediaType   string
	Data        []byte
	Annotations map[string]string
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
		descs = append(descs, Descriptor{MediaType: l.MediaType, Digest: d, Size: int64(len(l.Data)), Annotations: l.Annotations})
	}
	o := s.c.addManifest(r, MediaOCIManifest, map[string]any{
		"schemaVersion": 2, "mediaType": MediaOCIManifest,
		"config": Descriptor{MediaType: configType, Digest: cd, Size: int64(len(config))},
		"layers": descs,
	})
	r.tags[tag] = o.digest
	return o.digest, layerDigests
}

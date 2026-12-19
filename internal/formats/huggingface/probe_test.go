package huggingface

import (
	"context"
	"net/http"
	"reflect"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// remoteHost is a kit host of a remote repository over the fixture's Hub m.
func remoteHost(m *formattest.MemRemote, o formattest.HostOptions) *formattest.Host {
	return remoteHostOf(Format{}, m, o)
}

// remoteHostOf is remoteHost of the format f.
func remoteHostOf(f Format, m *formattest.MemRemote, o formattest.HostOptions) *formattest.Host {
	o.Class, o.RemoteURL, o.Remote = formats.Remote, hubURL, m
	if o.Data == nil {
		o.Data = &memStore{}
	}
	return formattest.NewHost(f, o)
}

// TestR_REPO_065_WhatAProbeOfHuggingFaceIs: a GET or HEAD of a model info, of the default revision or of a named one, tells the host of
// a probe whose files are the files of the resolved commit that downloadFiles names (config.json and tokenizer.json of the fixture); a HEAD of a file tells a probe of that one file; each
// with the commit's model card last (Q-HF-47); the tree, the refs, paths-info and a GET of a file tell none, and neither does a model info
// whose downloadFiles name nothing (R-HF-012). A repository whose downloadFiles names the weights probes those. The twins of a dataset
// (R-HF-044): its info tells a probe of the card alone, whatever downloadFiles names, and a HEAD of its file that file and the card. Unit
// tier, milliseconds; the fixture's files of a few dozen bytes.
func TestR_REPO_065_WhatAProbeOfHuggingFaceIs(t *testing.T) {
	cfg := func(c string) *formats.Probe {
		return &formats.Probe{Name: testModel, Version: c, Files: []formats.Path{
			{Path: FilePath(testModel, c, "config.json")}, {Path: FilePath(testModel, c, "tokenizer.json")}, {Path: FilePath(testModel, c, CardFile)},
		}}
	}
	gguf := &formats.Probe{Name: testModel, Version: refusedCommit, Files: []formats.Path{
		{Path: FilePath(testModel, refusedCommit, "model.gguf")}, {Path: FilePath(testModel, refusedCommit, CardFile)},
	}}
	file := testModel + "/resolve/" + refusedCommit + "/"
	card := func(c string) *formats.Probe {
		return &formats.Probe{Name: testDataset, Version: c, Files: []formats.Path{{Path: FilePath(testDataset, c, CardFile)}}}
	}
	parquet := &formats.Probe{Name: testDataset, Version: refusedCommit, Files: []formats.Path{
		{Path: FilePath(testDataset, refusedCommit, "data/train.parquet")}, {Path: FilePath(testDataset, refusedCommit, CardFile)},
	}}
	dataset, datasetFile := "api/datasets/"+testModel, testDataset+"/resolve/"+refusedCommit+"/"
	for _, tc := range []struct {
		method, path, settings string
		want                   *formats.Probe
	}{
		{http.MethodGet, "api/models/" + testModel, "", cfg(refusedCommit)},
		{http.MethodHead, "api/models/" + testModel, "", cfg(refusedCommit)},
		{http.MethodGet, "api/models/" + testModel + "/revision/main", "", cfg(refusedCommit)},
		{http.MethodGet, "api/models/" + testModel + "/revision/v1.0", "", cfg(keptCommit)},
		{http.MethodGet, "api/models/" + testModel + "/revision/" + keptCommit, "", cfg(keptCommit)},
		{http.MethodGet, "api/models/" + testModel, `{"huggingface":{"downloadFiles":["*.gguf"]}}`, gguf},
		{http.MethodGet, "api/models/" + testModel, `{"huggingface":{"downloadFiles":[]}}`, nil},
		{http.MethodGet, "api/models/" + testModel + "/tree/main", "", nil},
		{http.MethodGet, "api/models/" + testModel + "/refs", "", nil},
		{http.MethodPost, "api/models/" + testModel + "/paths-info/main", "", nil},
		{http.MethodGet, file + "config.json", "", nil},
		{http.MethodHead, file + "model.gguf", "", gguf},
		{http.MethodGet, dataset, "", card(refusedCommit)},
		{http.MethodHead, dataset, "", card(refusedCommit)},
		{http.MethodGet, dataset + "/revision/v1.0", "", card(keptCommit)},
		{http.MethodHead, dataset + "/revision/" + keptCommit, "", card(keptCommit)},
		{http.MethodGet, dataset, `{"huggingface":{"downloadFiles":["**"]}}`, card(refusedCommit)},
		{http.MethodGet, dataset, `{"huggingface":{"downloadFiles":[]}}`, card(refusedCommit)},
		{http.MethodGet, dataset + "/tree/main", "", nil},
		{http.MethodGet, dataset + "/refs", "", nil},
		{http.MethodGet, datasetFile + "data/train.parquet", "", nil},
		{http.MethodHead, datasetFile + "data/train.parquet", "", parquet},
	} {
		m := upstream()
		h := remoteHost(m, formattest.HostOptions{})
		bind(h)
		if tc.settings != "" {
			h.Repo().Config = []byte(tc.settings)
		}
		resp, err := h.Serve(context.Background(), tc.method, tc.path, nil, false)
		if err != nil {
			t.Fatal(err)
		}
		got := m.ProbesSeen()
		switch {
		case tc.want == nil && len(got) != 0:
			t.Errorf("%s %s %s (%d) is no probe and told the host of %+v", tc.method, tc.path, tc.settings, resp.Code, got)
		case tc.want != nil && (resp.Code != http.StatusOK || len(got) != 1 || !reflect.DeepEqual(got[0], *tc.want)):
			t.Errorf("%s %s %s: %d %s, probes %+v, want %+v", tc.method, tc.path, tc.settings, resp.Code, resp.Body.String(), got, *tc.want)
		}
	}

	// A dataset whose commit holds no card is no probe of its info: nothing of it is downloaded ahead.
	m := upstream()
	m.Docs[ListingPath(testDataset, refusedCommit)] = listingDoc(datasetFiles(refusedCommit)[1:])
	h := remoteHost(m, formattest.HostOptions{})
	bind(h)
	resp, err := h.Serve(context.Background(), http.MethodGet, dataset, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if got := m.ProbesSeen(); resp.Code != http.StatusOK || len(got) != 0 {
		t.Errorf("the info of a dataset without a card: %d, probes %+v", resp.Code, got)
	}
}

// TestR_REPO_065_WhatAProbeOfHuggingFaceIsThroughAVirtualRepository: through a virtual repository over a local and a remote member, a
// model's or a dataset's info and a HEAD of a file the remote member serves are probes, told to the host with the request of that remote
// member and with the files of a request to the remote itself; a model the local member holds, a tree and a model no member holds are
// none (R-HF-035, R-HF-046, R-REPO-065). Unit tier, milliseconds; the fixture's files of a few dozen bytes.
func TestR_REPO_065_WhatAProbeOfHuggingFaceIsThroughAVirtualRepository(t *testing.T) {
	cfg := &formats.Probe{Name: testModel, Version: keptCommit, Files: []formats.Path{
		{Path: FilePath(testModel, keptCommit, "config.json")},
		{Path: FilePath(testModel, keptCommit, "tokenizer.json")},
		{Path: FilePath(testModel, keptCommit, CardFile)},
	}}
	gguf := &formats.Probe{Name: testModel, Version: keptCommit, Files: []formats.Path{
		{Path: FilePath(testModel, keptCommit, "model.gguf")}, {Path: FilePath(testModel, keptCommit, CardFile)},
	}}
	card := &formats.Probe{Name: testDataset, Version: keptCommit, Files: []formats.Path{{Path: FilePath(testDataset, keptCommit, CardFile)}}}
	parquet := &formats.Probe{Name: testDataset, Version: keptCommit, Files: []formats.Path{
		{Path: FilePath(testDataset, keptCommit, "data/train.parquet")}, {Path: FilePath(testDataset, keptCommit, CardFile)},
	}}
	h, hub := virtualHost(t, virtualResolver{})
	createThrough(t, h, otherModel)
	for _, tc := range []struct {
		method, path string
		want         *formats.Probe
	}{
		{http.MethodGet, "api/models/" + testModel + "/revision/" + keptCommit, cfg},
		{http.MethodHead, testModel + "/resolve/" + keptCommit + "/model.gguf", gguf},
		{http.MethodGet, "api/datasets/" + testModel + "/revision/" + keptCommit, card},
		{http.MethodHead, testDataset + "/resolve/" + keptCommit + "/data/train.parquet", parquet},
		{http.MethodGet, "api/models/" + otherModel, nil},
		{http.MethodGet, "api/models/" + testModel + "/tree/main", nil},
		{http.MethodGet, "api/models/acme/nowhere", nil},
	} {
		hub.Probes, hub.ProbedOn = nil, nil
		resp, err := h.Serve(context.Background(), tc.method, tc.path, nil, false)
		if err != nil {
			t.Fatal(err)
		}
		got, on := hub.ProbesSeen(), hub.ProbedOnSeen()
		switch {
		case tc.want == nil && len(got) != 0:
			t.Errorf("%s %s (%d) is no probe and told the host of %+v", tc.method, tc.path, resp.Code, got)
		case tc.want != nil && (resp.Code != http.StatusOK || len(got) != 1 || !reflect.DeepEqual(got[0], *tc.want)):
			t.Errorf("%s %s: %d %s, probes %+v, want %+v", tc.method, tc.path, resp.Code, resp.Body.String(), got, *tc.want)
		case tc.want != nil && (on[0].Name != vRemote().Name || on[0].Class != formats.Remote):
			t.Errorf("%s %s was told on %+v, want the remote member it/hf-hub", tc.method, tc.path, on[0])
		}
	}
}

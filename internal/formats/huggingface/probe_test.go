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
// a probe whose files are the files of the resolved commit that downloadFiles names; a HEAD of a file tells a probe of that one file; each
// with the commit's model card last (Q-HF-47); the tree, the refs, paths-info and a GET of a file tell none, and neither does a model info
// whose downloadFiles name nothing (R-HF-012). A repository whose downloadFiles names the weights probes those. Unit tier, milliseconds;
// the fixture's files of a few dozen bytes.
func TestR_REPO_065_WhatAProbeOfHuggingFaceIs(t *testing.T) {
	cfg := func(c string) *formats.Probe {
		return &formats.Probe{Name: testModel, Version: c, Files: []formats.Path{
			{Path: FilePath(testModel, c, "config.json")}, {Path: FilePath(testModel, c, CardFile)},
		}}
	}
	gguf := &formats.Probe{Name: testModel, Version: refusedCommit, Files: []formats.Path{
		{Path: FilePath(testModel, refusedCommit, "model.gguf")}, {Path: FilePath(testModel, refusedCommit, CardFile)},
	}}
	file := testModel + "/resolve/" + refusedCommit + "/"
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
}

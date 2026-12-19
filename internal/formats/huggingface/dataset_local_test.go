package huggingface

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// datasetHost is a local repository of the format f that holds the fixture's model acme/tiny of two commits, with upload sessions of
// 1 KiB parts, upload grants, the fixture's Xet tokens and a Xet threshold of one byte, so that every LFS file names its Xet signals.
func datasetHost(t *testing.T) (*formattest.Host, *memUploads) {
	t.Helper()
	f := New()
	up := newMemUploads(1024, 64<<10)
	h := formattest.NewHost(f, formattest.HostOptions{
		Class: formats.Local, Data: &memStore{}, Uploads: up, UploadGrants: testUploadGrants{exp: time.Now().Add(time.Hour)},
		Resolver: proceedResolver{}, XetTokens: fixedXetTokens{},
	})
	if err := seedLocal(testModel, keptCommit, refusedCommit)(h); err != nil {
		t.Fatal(err)
	}
	bindThreshold(f, h, 1)
	return h, up
}

// TestR_HF_045_CreateRepoAndDeleteRepoByType: create_repo with the type dataset creates datasets/acme/tiny beside the model acme/tiny
// and answers its URL below datasets/, which huggingface_hub parses as a dataset's; its info has no modelId and its main an empty first
// commit; a second create answers 409 naming the dataset, validate-yaml of its card no errors (Q-HF-81), the types space and kernel 400; the longest dataset ID fits the package
// columns (202 bytes); delete_repo with the type dataset removes the dataset and leaves the model, and the reverse (R-HF-045, R-HF-022).
// Unit tier, milliseconds; no files.
func TestR_HF_045_CreateRepoAndDeleteRepoByType(t *testing.T) {
	h, _ := datasetHost(t)
	repoURL := formattest.DefaultBaseURL + "/api/huggingface/" + h.Ref().Name.Project + "/" + h.Ref().Name.Key + "/"
	resp := send(t, h, http.MethodPost, "api/repos/create", `{"name":"tiny","organization":"acme","type":"dataset"}`)
	if resp.Code != http.StatusOK || resp.Body.String() != `{"url":"`+repoURL+`datasets/acme/tiny"}` {
		t.Fatalf("create of the dataset: %d %s", resp.Code, resp.Body.String())
	}
	var info struct {
		ID, SHA  string
		ModelID  *string `json:"modelId"`
		Siblings []json.RawMessage
	}
	resp = get(t, h, http.MethodGet, "api/datasets/"+testModel)
	if err := json.Unmarshal(resp.Body.Bytes(), &info); resp.Code != http.StatusOK || err != nil || info.ID != testModel || info.ModelID != nil ||
		!IsCommit(info.SHA) || len(info.Siblings) != 0 {
		t.Errorf("the new dataset's info: %d %s", resp.Code, resp.Body.String())
	}
	if resp := get(t, h, http.MethodGet, "api/models/"+testModel+"/revision/"+refusedCommit); resp.Code != http.StatusOK {
		t.Errorf("the model beside the dataset: %d %s", resp.Code, resp.Body.String())
	}
	resp = send(t, h, http.MethodPost, "api/repos/create", `{"name":"tiny","organization":"acme","type":"dataset"}`)
	if resp.Code != http.StatusConflict || !strings.Contains(resp.Body.String(), `The dataset \"acme/tiny\" exists already.`) ||
		!strings.Contains(resp.Body.String(), `"url":"`+repoURL+`datasets/acme/tiny"`) {
		t.Errorf("the dataset created again: %d %s, want 409 with its url", resp.Code, resp.Body.String())
	}
	if resp := send(t, h, http.MethodPost, "api/validate-yaml", `{"content":"---\nlicense: mit\n---\n","repoType":"dataset"}`); resp.Code != http.StatusOK ||
		resp.Body.String() != `{"errors":[],"warnings":[]}` {
		t.Errorf("validate-yaml of a dataset's card: %d %s", resp.Code, resp.Body.String())
	}
	for _, typ := range []string{"space", "kernel", "Dataset"} {
		if resp := send(t, h, http.MethodPost, "api/repos/create", `{"name":"x","organization":"acme","type":"`+typ+`"}`); resp.Code != http.StatusBadRequest {
			t.Errorf("create of the type %s: %d %s, want 400", typ, resp.Code, resp.Body.String())
		}
	}
	long := strings.Repeat("o", MaxSegmentBytes)
	if MaxPackageBytes != 202 || len(typeDataset.pkg(long+"/"+long)) != MaxPackageBytes {
		t.Errorf("the package columns hold %d bytes, the longest dataset's package name %d", MaxPackageBytes, len(typeDataset.pkg(long+"/"+long)))
	}
	if resp := send(t, h, http.MethodPost, "api/repos/create", `{"name":"`+long+`","organization":"`+long+`","type":"dataset"}`); resp.Code != http.StatusOK {
		t.Errorf("create of the longest dataset ID: %d %s", resp.Code, resp.Body.String())
	}

	if resp := send(t, h, http.MethodDelete, "api/repos/delete", `{"name":"tiny","organization":"acme","type":"dataset"}`); resp.Code != http.StatusOK {
		t.Fatalf("delete of the dataset: %d %s", resp.Code, resp.Body.String())
	}
	if resp := get(t, h, http.MethodGet, "api/datasets/"+testModel); resp.Code != http.StatusNotFound || resp.Header().Get(headerErrorCode) != codeRepoNotFound {
		t.Errorf("the deleted dataset's info: %d %v", resp.Code, resp.Header())
	}
	if resp := get(t, h, http.MethodGet, "api/models/"+testModel); resp.Code != http.StatusOK {
		t.Errorf("the model after its dataset's delete: %d %s", resp.Code, resp.Body.String())
	}
	resp = send(t, h, http.MethodDelete, "api/repos/delete", `{"name":"tiny","organization":"acme","type":"dataset"}`)
	if resp.Code != http.StatusNotFound || resp.Header().Get(headerErrorCode) != codeRepoNotFound {
		t.Errorf("delete of the deleted dataset: %d %s", resp.Code, resp.Body.String())
	}
	if resp := send(t, h, http.MethodPost, "api/repos/create", `{"name":"tiny","organization":"acme","type":"dataset"}`); resp.Code != http.StatusOK {
		t.Fatalf("create of the dataset again: %d %s", resp.Code, resp.Body.String())
	}
	if resp := send(t, h, http.MethodDelete, "api/repos/delete", `{"name":"tiny","organization":"acme"}`); resp.Code != http.StatusOK {
		t.Fatalf("delete of the model: %d %s", resp.Code, resp.Body.String())
	}
	if resp := get(t, h, http.MethodGet, "api/datasets/"+testModel+"/refs"); resp.Code != http.StatusOK {
		t.Errorf("the dataset after its model's delete: %d %s", resp.Code, resp.Body.String())
	}
}

// TestR_HF_045_ADatasetsWritesAnswerWithItsAddresses: every address a write of a dataset answers is the dataset's: the commit's
// commitUrl below datasets/, the LFS batch's object, part and verify URLs below datasets/{id}.git/, the Xet write token's casUrl below
// api/xet/write/datasets/, and of the file it committed the HEAD's Link to the dataset's Xet read token, whose casUrl is below
// api/xet/read/datasets/; the dataset's refs name no convert and refs/convert/parquet is no revision of it (R-HF-045, Q-HF-142). Unit
// tier, milliseconds; a file of 64 bytes.
func TestR_HF_045_ADatasetsWritesAnswerWithItsAddresses(t *testing.T) {
	h, _ := datasetHost(t)
	repoURL := formattest.DefaultBaseURL + "/api/huggingface/" + h.Ref().Name.Project + "/" + h.Ref().Name.Key + "/"
	if resp := send(t, h, http.MethodPost, "api/repos/create", `{"name":"tiny","organization":"acme","type":"dataset"}`); resp.Code != http.StatusOK {
		t.Fatalf("create: %d %s", resp.Code, resp.Body.String())
	}
	data := []byte(strings.Repeat("r", 64))
	oid, _ := lfsObjectOfBytes(data)
	objects := repoURL + testDataset + gitSuffix + "/" + lfsObjects + "/" + oid + "/64"
	resp := send(t, h, http.MethodPost, testDataset+gitSuffix+"/"+lfsObjects+"/"+lfsBatch,
		`{"operation":"upload","hash_algo":"sha256","objects":[{"oid":"`+oid+`","size":64},{"oid":"`+oid+`","size":2500}]}`)
	var batch batchAnswer
	if err := json.Unmarshal(resp.Body.Bytes(), &batch); resp.Code != http.StatusOK || err != nil || len(batch.Objects) != 2 {
		t.Fatalf("the dataset's batch: %d %s", resp.Code, resp.Body.String())
	}
	basic, multi := batch.Objects[0].Actions, batch.Objects[1].Actions
	if basic == nil || basic.Upload.Href != objects+grantQuery || basic.Verify.Href != objects+"/verify" {
		t.Errorf("the basic object's URLs: %+v", batch.Objects[0])
	}
	if multi == nil || multi.Upload.Href != repoURL+testDataset+".git/info/lfs/objects/"+oid+"/2500"+grantQuery ||
		multi.Upload.Header["00003"] != repoURL+testDataset+".git/info/lfs/objects/"+oid+"/2500/3"+grantQuery {
		t.Errorf("the multipart object's URLs: %+v", batch.Objects[1])
	}
	if resp := send(t, h, http.MethodPut, strings.TrimPrefix(objects, repoURL), string(data)); resp.Code != http.StatusOK {
		t.Fatalf("the object: %d %s", resp.Code, resp.Body.String())
	}
	resp = send(t, h, http.MethodPost, "api/datasets/"+testModel+"/commit/main", ndjson(headerLine(""), fileLine("README.md", "# tickets"),
		`{"key":"lfsFile","value":{"path":"data/train.parquet","algo":"sha256","oid":"`+oid+`","size":64}}`))
	var commit commitAnswer
	if err := json.Unmarshal(resp.Body.Bytes(), &commit); resp.Code != http.StatusOK || err != nil ||
		commit.CommitURL != repoURL+testDataset+"/commit/"+commit.CommitOID {
		t.Fatalf("the dataset's commit: %d %s", resp.Code, resp.Body.String())
	}
	if resp := get(t, h, http.MethodGet, testDataset+"/resolve/"+commit.CommitOID+"/data/train.parquet"); resp.Code != http.StatusOK || resp.Body.String() != string(data) {
		t.Errorf("the committed file by its commit: %d %q", resp.Code, resp.Body.String())
	}

	resp = get(t, h, http.MethodGet, "api/datasets/"+testModel+"/xet-write-token/main")
	var tok xetTokenAnswer
	if err := json.Unmarshal(resp.Body.Bytes(), &tok); resp.Code != http.StatusOK || err != nil ||
		!strings.HasPrefix(tok.CasURL, repoURL+xetWritePath+"/"+testDataset+"/") || len(strings.TrimPrefix(tok.CasURL, repoURL+xetWritePath+"/"+testDataset+"/")) != 64 {
		t.Errorf("the dataset's Xet write token: %d %s", resp.Code, resp.Body.String())
	}
	resp = get(t, h, http.MethodHead, testDataset+"/resolve/main/data/train.parquet")
	readToken := repoURL + "api/datasets/" + testModel + "/xet-read-token/" + commit.CommitOID
	if resp.Code != http.StatusOK || resp.Header().Get(headerXetHash) != oid || resp.Header().Get("Link") != "<"+readToken+`>; rel="xet-auth"` {
		t.Errorf("HEAD of the dataset's file above the threshold: %d %v", resp.Code, resp.Header())
	}
	resp = get(t, h, http.MethodGet, strings.TrimPrefix(readToken, repoURL))
	if err := json.Unmarshal(resp.Body.Bytes(), &tok); resp.Code != http.StatusOK || err != nil ||
		tok.CasURL != repoURL+xetReadPath+"/"+testDataset+"/"+commit.CommitOID {
		t.Errorf("the dataset's Xet read token: %d %s", resp.Code, resp.Body.String())
	}
	resp = get(t, h, http.MethodGet, strings.TrimPrefix(tok.CasURL, repoURL)+"/v1/reconstructions/"+oid)
	if resp.Code != http.StatusOK || !strings.Contains(resp.Body.String(), `"url":"`+tok.CasURL+"/xorbs/"+oid+"/0") {
		t.Errorf("the dataset's file's reconstruction: %d %s", resp.Code, resp.Body.String())
	}

	if resp := get(t, h, http.MethodGet, "api/datasets/"+testModel+"/refs"); resp.Code != http.StatusOK ||
		!strings.HasSuffix(resp.Body.String(), `"converts":[]}`) {
		t.Errorf("the dataset's refs: %d %s", resp.Code, resp.Body.String())
	}
	resp = get(t, h, http.MethodGet, "api/datasets/"+testModel+"/revision/refs%2Fconvert%2Fparquet")
	if resp.Code != http.StatusNotFound || resp.Header().Get(headerErrorCode) != codeRevisionNotFound {
		t.Errorf("refs/convert/parquet of a local dataset: %d %v", resp.Code, resp.Header())
	}
}

// TestR_HF_045_WhatAModelHoldsOpensNoDatasetOfItsID: an LFS object the caller uploaded for the model is neither verified nor committed
// for the dataset of its ID, nor is a file the model stores; a Xet upload's session drawn for the model is unknown below the dataset's
// casUrl; and the reverse, the dataset's upload opens nothing of the model (R-HF-045, Q-HF-102, Q-HF-109, Q-HF-65). Unit tier,
// milliseconds; an object of 5 bytes.
func TestR_HF_045_WhatAModelHoldsOpensNoDatasetOfItsID(t *testing.T) {
	h, _ := datasetHost(t)
	if resp := send(t, h, http.MethodPost, "api/repos/create", `{"name":"tiny","organization":"acme","type":"dataset"}`); resp.Code != http.StatusOK {
		t.Fatalf("create: %d %s", resp.Code, resp.Body.String())
	}
	held := []byte("held!")
	oid, modelObject := lfsObjectOfBytes(held)
	if resp := send(t, h, http.MethodPut, modelObject, string(held)); resp.Code != http.StatusOK {
		t.Fatalf("the model's object: %d %s", resp.Code, resp.Body.String())
	}
	datasetObject := datasetPrefix + modelObject
	verify := `{"oid":"` + oid + `","size":5}`
	if resp := send(t, h, http.MethodPost, datasetObject+"/verify", verify); resp.Code != http.StatusNotFound {
		t.Errorf("the dataset's verify of the model's object: %d %s, want 404", resp.Code, resp.Body.String())
	}
	if resp := send(t, h, http.MethodPost, modelObject+"/verify", verify); resp.Code != http.StatusOK {
		t.Errorf("the model's verify of its object: %d %s", resp.Code, resp.Body.String())
	}
	lfsLine := func(sum string, size int) string {
		return `{"key":"lfsFile","value":{"path":"data/x.bin","algo":"sha256","oid":"` + sum + `","size":` + strconv.Itoa(size) + `}}`
	}
	for name, line := range map[string]string{
		"the object uploaded for the model": lfsLine(oid, len(held)),
		"a file the model stores":           lfsLine(lfsSHA256Kept, 26),
	} {
		resp := send(t, h, http.MethodPost, "api/datasets/"+testModel+"/commit/main", ndjson(headerLine(""), line))
		if resp.Code != http.StatusBadRequest || !strings.Contains(resp.Body.String(), "data/x.bin") {
			t.Errorf("a dataset's commit of %s: %d %s, want 400", name, resp.Code, resp.Body.String())
		}
	}

	modelSession := xetSessionOf(t, h)
	xorb := "/v1/xorbs/default/" + exampleSHA256
	if resp := send(t, h, http.MethodPost, xetWritePath+"/"+testDataset+"/"+modelSession+xorb, "x"); resp.Code != http.StatusNotFound {
		t.Errorf("the model's Xet session below the dataset's casUrl: %d %s, want 404", resp.Code, resp.Body.String())
	}
	resp := get(t, h, http.MethodGet, "api/datasets/"+testModel+"/xet-write-token/main")
	var tok xetTokenAnswer
	if err := json.Unmarshal(resp.Body.Bytes(), &tok); resp.Code != http.StatusOK || err != nil {
		t.Fatalf("the dataset's Xet write token: %d %s", resp.Code, resp.Body.String())
	}
	datasetSession := tok.CasURL[strings.LastIndex(tok.CasURL, "/")+1:]
	if resp := send(t, h, http.MethodPost, xetWritePath+"/"+testModel+"/"+datasetSession+xorb, "x"); resp.Code != http.StatusNotFound {
		t.Errorf("the dataset's Xet session below the model's casUrl: %d %s, want 404", resp.Code, resp.Body.String())
	}
}

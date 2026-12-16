package tools

import (
	_ "embed" // the generated views and forms
	"encoding/json"
	"fmt"
)

// uiJSON is the UI half of the registry, written by ./uigen from the route table of R-UI-003 and the forms' markers; a test fails
// when it is not what the generator writes now (R-AGENT-010).
//
//go:embed ui.json
var uiJSON []byte

// UIView is a route of the UI: its parameters, its query, what it shows and the requirements that specify it.
type UIView struct {
	Route        string   `json:"route"`
	Params       []string `json:"params"`
	Query        []string `json:"query,omitempty"`
	Shows        string   `json:"shows"`
	Requirements string   `json:"requirements"`
}

// UIForm is an operation a form or a dialog of the UI submits, with the files that name it.
type UIForm struct {
	ID      string   `json:"id"`
	Sources []string `json:"sources"`
}

type uiIndex struct {
	viewList []UIView
	views    map[string]UIView
	formList []UIForm
	forms    map[string]UIForm
}

func loadUI() (*uiIndex, error) {
	var raw struct {
		Views []UIView `json:"views"`
		Forms []UIForm `json:"forms"`
	}
	if err := json.Unmarshal(uiJSON, &raw); err != nil {
		return nil, fmt.Errorf("tools: ui.json: %w", err)
	}
	u := &uiIndex{viewList: raw.Views, views: map[string]UIView{}, formList: raw.Forms, forms: map[string]UIForm{}}
	for _, v := range raw.Views {
		u.views[v.Route] = v
	}
	for _, f := range raw.Forms {
		u.forms[f.ID] = f
	}
	return u, nil
}

// Views are the registry's views, by route; Forms its forms, by id. Both are empty for a registry built with [New].
func (r *Registry) Views() []UIView {
	if r.ui == nil {
		return nil
	}
	return r.ui.viewList
}

// Forms are the registry's forms, by id.
func (r *Registry) Forms() []UIForm {
	if r.ui == nil {
		return nil
	}
	return r.ui.formList
}

// Operations are the API's operations below /api/v1/ by operationId, and the ids of the read operations; an error where the
// registry holds no API document or it cannot be read.
func (r *Registry) Operations() (all map[string]*Operation, reads []string, err error) {
	idx, err := r.index()
	if err != nil {
		return nil, nil, err
	}
	return idx.ops, idx.readIDs, nil
}

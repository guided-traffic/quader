package tools

import (
	"fmt"
	"strings"
)

// catalogHits bounds each list of a query's answer.
const catalogHits = 15

// Catalog is ui_catalog's answer, as JSON: every view's route without arguments; the views, forms and read operations whose words
// match a query; one entry in full for a view, a form or an operation.
func (r *Registry) Catalog(args map[string]any) string {
	if r.ui == nil {
		return "Error: this registry holds no views"
	}
	idx, err := r.index()
	if err != nil {
		return "Error: " + err.Error()
	}
	switch {
	case args["view"] != nil:
		route, _ := args["view"].(string)
		v, ok := r.ui.views[route]
		if !ok {
			return fmt.Sprintf("Error: no view has the route %q", route)
		}
		return marshal(v)
	case args["form"] != nil:
		id, _ := args["form"].(string)
		o := idx.ops[id]
		if _, ok := r.ui.forms[id]; !ok || o == nil {
			return fmt.Sprintf("Error: no form is named %q", id)
		}
		out := map[string]any{"form": id, "submits": o.Method + " " + o.Path, "summary": o.Summary, "input": o.Input}
		if len(o.Secrets) > 0 {
			out["secretFields"] = o.Secrets
		}
		return marshal(out)
	case args["operation"] != nil:
		id, _ := args["operation"].(string)
		o := idx.reads[id]
		if o == nil {
			return fmt.Sprintf("Error: no read operation is named %q", id)
		}
		return marshal(map[string]any{"operation": id, "path": o.Path, "summary": o.Summary, "params": o.Params})
	case args["query"] != nil:
		q, _ := args["query"].(string)
		return marshal(r.search(idx, q))
	}
	routes := make([]string, len(r.ui.viewList))
	for i, v := range r.ui.viewList {
		routes[i] = v.Route
	}
	return marshal(map[string]any{
		"views": routes, "forms": len(r.ui.formList), "readOperations": len(idx.readIDs),
		"next": "ask with query for forms and read operations, with view, form or operation for one in full",
	})
}

// search lists the entries whose text holds every word of q, ignoring case.
func (r *Registry) search(idx *apiIndex, q string) map[string]any {
	words := strings.Fields(strings.ToLower(q))
	match := func(parts ...string) bool {
		hay := strings.ToLower(strings.Join(parts, " "))
		for _, w := range words {
			if !strings.Contains(hay, w) {
				return false
			}
		}
		return true
	}
	views := []map[string]string{}
	for _, v := range r.ui.viewList {
		if len(views) < catalogHits && match(v.Route, v.Shows) {
			views = append(views, map[string]string{"route": v.Route, "shows": v.Shows})
		}
	}
	forms := []map[string]string{}
	for _, f := range r.ui.formList {
		o := idx.ops[f.ID]
		if o == nil || len(forms) >= catalogHits {
			continue
		}
		if match(f.ID, o.Summary, o.Path) {
			forms = append(forms, map[string]string{"form": f.ID, "summary": o.Summary, "submits": o.Method + " " + o.Path})
		}
	}
	reads := []map[string]string{}
	for _, id := range idx.readIDs {
		o := idx.reads[id]
		if len(reads) < catalogHits && match(id, o.Summary, o.Path) {
			reads = append(reads, map[string]string{"operation": id, "summary": o.Summary, "path": o.Path})
		}
	}
	return map[string]any{"views": views, "forms": forms, "readOperations": reads}
}

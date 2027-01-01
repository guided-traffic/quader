package ansiblestub

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// The v1 role API as the virtual repository of another Quader answers it (Mode.MemberTag): a role's id is the text "<member tag>-<number>",
// every address is absolute on the Galaxy host, a version's download_url among them, the archive is served there without a redirect, a
// role names no GitHub repository, and there is neither a role document nor a content document.

// numericRole is a role's address in a document of the public Galaxy.
var numericRole = regexp.MustCompile(`"/api/v1/roles/([0-9]+)/`)

// serveVirtualRoles answers a request below /api/v1/.
func (s *Server) serveVirtualRoles(w http.ResponseWriter, r *http.Request, m Mode) {
	roles := "https://" + r.Host + "/api/v1/roles/"
	segs := splitPath(strings.TrimPrefix(r.URL.Path, "/api/v1/"))
	role := func(served string) *roleDef {
		number, tagged := strings.CutPrefix(served, m.MemberTag+"-")
		id, err := strconv.Atoi(number)
		if !tagged || err != nil {
			return nil
		}
		return s.findRole(id)
	}
	var doc map[string]any
	switch {
	case len(segs) == 1 && segs[0] == "roles":
		doc = virtualRoles(roleLookup(s.roleList(), r.URL.Query()), m.MemberTag)
	case len(segs) == 2 && segs[0] == "search" && segs[1] == "roles":
		doc = virtualRoles(roleSearch(s.roleList(), r.URL.Query()), m.MemberTag)
	case len(segs) == 3 && segs[0] == "roles" && segs[2] == "versions":
		if found := role(segs[1]); found != nil {
			doc = s.virtualRoleVersions(roles+"archives/"+segs[1]+"/", found, r.URL.Query())
		}
	case len(segs) == 4 && segs[0] == "roles" && segs[1] == "archives":
		tag, ok := strings.CutSuffix(segs[3], ".tar.gz")
		if found := role(segs[2]); ok && found != nil && s.hasRoleTag(found.user, found.repo, tag) {
			s.writeRoleArchive(w, r, found.user, found.repo, tag)
			return
		}
	}
	body, err := json.Marshal(doc)
	if doc == nil || err != nil {
		writeDoc(w, r, m, http.StatusNotFound, roleNotFound())
		return
	}
	writeDoc(w, r, m, http.StatusOK, json.RawMessage(numericRole.ReplaceAll(body, []byte(`"`+roles+m.MemberTag+`-$1/`))))
}

// virtualRoles gives the roles of a lookup or a search their text ids and takes their GitHub repository out.
func virtualRoles(page map[string]any, tag string) map[string]any {
	results, _ := page["results"].([]any)
	for _, r := range results {
		if role, ok := r.(map[string]any); ok {
			number, _ := role["id"].(int)
			role["id"] = tag + "-" + strconv.Itoa(number)
			delete(role, "github_user")
			delete(role, "github_repo")
		}
	}
	return page
}

// virtualRoleVersions is the version list of a role whose archives are below archives.
func (s *Server) virtualRoleVersions(archives string, role *roleDef, q url.Values) map[string]any {
	page := s.roleVersions("", role, q)
	results, _ := page["results"].([]any)
	for _, r := range results {
		if version, ok := r.(map[string]any); ok {
			name, _ := version["name"].(string)
			version["download_url"] = archives + name + ".tar.gz"
		}
	}
	return page
}

// writeRoleArchive serves the bytes of a role's archive.
func (s *Server) writeRoleArchive(w http.ResponseWriter, r *http.Request, user, repo, tag string) {
	data, err := s.archives.role(user, repo, tag)
	if err != nil {
		writeText(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/x-gzip")
	http.ServeContent(w, r, "", corpusStart, bytes.NewReader(data))
}

resource "quader_project_member" "web_leads" {
  project   = quader_project.web.key
  principal = "group:web-leads"
  role      = "owner"
}

resource "quader_project_member" "alice" {
  project   = quader_project.web.key
  principal = "user:alice"
  role      = "developer"
}

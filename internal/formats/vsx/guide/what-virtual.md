A virtual repository puts local and remote VS Code extension repositories behind one gallery URL: an editor finds your team's extensions beside those of open-vsx.org, with one setup.

- An extension has the versions of every member that holds it, each from the first member in their order, the local members before the remote ones. A name a local member holds is claimed: no remote is asked for it, so a public extension of the same name cannot reach your editors.
- A search shows the local members' extensions first, then the remote members'.
- Each member keeps its own rules: a remote's delivery rules and its minimum release age decide what it contributes, and a readme is shown to those who may read that member's wiki. Your own extensions are never held back by an age.
- Reading needs read on this repository and on its members: a member you may not read is left out.
- A publish goes to the deployment target, a local repository, with every check of that repository, and needs deploy there.{{if .PublishTarget}} For you that is `{{.PublishTarget}}`.{{end}} Without a deployment target it is answered with `405`.

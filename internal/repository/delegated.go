package repository

import (
	"encoding/json"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/signatures/gateset"
)

// The upstream rules of a write of a remote repository (R-REPO-033, R-AUTHZ-026).
//
// Every writer (Q-REPO-503): a stored sealed credential stays only while everything that decides where it goes stays. A
// write that changes the url, adds a host that receives credentials, turns forwardAuthOnRedirect on or changes
// ansible.authUrl (Q-REPO-504) gives the value again or removes it; {"set": true} is refused. The keys of remote.sources
// follow the url as well, because the upstream's answers name what they fetch (Q-REPO-740), the hosts each can reach
// (Q-TF-120) and its allow-list, which may get narrower and not wider (Q-TF-22300). A mounted reference stays bound to its
// domain (Q-REPO-493). The writes of the product in the project upstream keep their own rule of the hosts (Q-REPO-377,
// writeAddress).
//
// An Owner (Q-REPO-127, Q-REPO-128) configures the upstream of its project's remote repositories, but three things are
// not its to send to a host it picks: the secrets of the installation (the files of config_as_code.secrets_dir a
// secretRef names), a credential an administrator of quader stored for the repository, and the outbound path an
// administrator chose:
//
//   - a secret it gives is a value; a secretRef is refused, except the reference the repository holds, sent back
//     unchanged, and that reference does not follow a change of where the credential goes either;
//   - outboundProxy.mode direct or named (with its name), a sourceNetwork and privateAddresses true (formats/generic.md R-GENERIC-033) are an
//     administrator's: a project administrator sets the defaults, or keeps the stored values while the url and the
//     extra hosts stay;
//   - a clientCertificate (R-REPO-034) is the installation's credential: an Owner names none, and keeps the one an administrator
//     chose while the hosts the credentials go to stay (Q-REPO-586);
//   - the mirror mode is an administrator's: an Owner keeps remote.mode
//     and remote.mirror as stored, changes paused, or turns the mode back to
//     pullThrough (Q-REPO-142, validate_mirror.go); while the stored mode is mirror and
//     the write keeps it, the include and exclude patterns, the url and the extra hosts
//     stay as stored as well, because they decide what the mirror stores and from where
//     (Q-REPO-193); the format's own mirror member (oci.mirror) stays as stored in either
//     mode (Q-OCI-22, Q-REPO-295).
//
// The unsaved upstream test has the rules of a create, but for the last of them: it stores nothing, so it runs with the format's mirror member
// and the directories of an apk remote that the form holds (Q-APK-108080).

// remoteWriteRules applies the rules to the document of a write. cur is the stored document of an update, nil on a
// create and for an unsaved test.
func remoteWriteRules(v *validation, c Caller, cur, nd *Document) {
	if nd.Class != Remote || (!c.Restricted && (cur == nil || c.product.on)) {
		return
	}
	next, err := parseStoredRemote(nd.Remote)
	if err != nil {
		return // the section did not validate, and v says why
	}
	var stored *RemoteSettings
	var m credentialMoves // a create has nothing stored to keep
	if cur != nil {
		stored, _ = parseStoredRemote(cur.Remote) // nil where the section does not load: movesOf then asks for everything again
		m = movesOf(stored, *next, ansibleAuthURL(cur) != ansibleAuthURL(nd))
	}
	if !c.Restricted {
		checkKeptCredential(v, nd.pending, m)
		return
	}
	checkDelegatedRemote(v, stored, next, nd.pending, m)
	checkDelegatedMirror(v, stored, next)
	if !nd.probeOnly {
		checkDelegatedFormatMirror(v, cur, nd)
	}
	if cur != nil {
		checkDelegatedMirrorScope(v, stored, next)
	}
}

// credentialMoves says, per credential, what of a write sends it to a host it did not go to, lets another upstream direct
// it or lets it read more; "" for a credential that stays: the upstream's own (password and sensitive headers), and the SSH, the
// S3 and the service account's key of remote.sources.
type credentialMoves struct{ upstream, ssh, s3, gcs string }

// movesOf compares the stored settings with the next ones. A stored section that does not load (nil) compares with nothing, so every
// kept credential is asked for again.
func movesOf(stored *RemoteSettings, next RemoteSettings, realmChanged bool) credentialMoves {
	if stored == nil {
		const why = "the stored settings of the remote, which do not load"
		return credentialMoves{upstream: why, ssh: why, s3: why, gcs: why}
	}
	if next.URL != stored.URL {
		return credentialMoves{upstream: "url", ssh: "url", s3: "url", gcs: "url"}
	}
	send := newHost("an extra host with sendCredentials", stored.ExtraHosts, next.ExtraHosts, func(h ExtraHost) bool { return h.SendCredentials })
	m := credentialMoves{
		upstream: send,
		ssh:      newKnownHost(*stored, next),
		s3:       send,
		gcs:      newHost("an extra host that can be Google's storage", stored.ExtraHosts, next.ExtraHosts, reachesGoogleStorage),
	}
	switch {
	case m.upstream != "":
	case next.ForwardAuthOnRedirect && !stored.ForwardAuthOnRedirect:
		m.upstream = "forwardAuthOnRedirect"
	case realmChanged:
		m.upstream = "ansible.authUrl"
	}
	if m.s3 == "" {
		m.s3 = newHost("an extra host that can be Amazon S3", stored.ExtraHosts, next.ExtraHosts, reachesS3)
	}
	m.widerLists(stored.Sources, next.Sources)
	return m
}

// widerLists adds to m the keys of remote.sources whose allow-list names more than the stored one (Q-TF-22300).
func (m *credentialMoves) widerLists(stored, next *RemoteSources) {
	if stored == nil || next == nil {
		return
	}
	for _, l := range []struct {
		move         *string
		name         string
		stored, next []string
	}{
		{&m.ssh, "remote.sources.ssh.allowedRepositories", stored.SSH.AllowedRepositories, next.SSH.AllowedRepositories},
		{&m.s3, "remote.sources.s3.allowedBuckets", stored.S3.AllowedBuckets, next.S3.AllowedBuckets},
		{&m.gcs, "remote.sources.gcs.allowedBuckets", stored.GCS.AllowedBuckets, next.GCS.AllowedBuckets},
	} {
		if w := widened(l.stored, l.next); *l.move == "" && w != "" {
			*l.move = "a wider " + l.name + ", " + w
		}
	}
}

func (m credentialMoves) of(field string) string {
	switch field {
	case FieldSourcesSSHKey:
		return m.ssh
	case FieldSourcesS3Secret:
		return m.s3
	case FieldSourcesGCSKey:
		return m.gcs
	}
	return m.upstream
}

// refuse adds the refusal of a kept credential whose places changed, naming what changed.
func (m credentialMoves) refuse(v *validation, p pendingSecret) {
	v.named(errs.CodeSecretValueRequired, p.at(), errs.ReasonValueNeeded,
		"the write changes where the stored credential goes ("+m.of(p.field)+"): give the value again, or remove it")
}

// checkKeptCredential refuses a kept sealed value ({"set": true}) when the write moves where it goes (Q-REPO-503).
func checkKeptCredential(v *validation, pending []pendingSecret, m credentialMoves) {
	for _, p := range pending {
		if p.op == secretKeep && m.of(p.field) != "" {
			m.refuse(v, p)
		}
	}
}

// newKnownHost names the first host next pins that stored does not, to which the stored SSH key would go; "" for none.
func newKnownHost(stored, next RemoteSettings) string {
	if next.Sources == nil {
		return ""
	}
	var had []string
	if stored.Sources != nil {
		had = knownHostNames(stored.Sources.SSH.KnownHosts)
	}
	for _, h := range knownHostNames(next.Sources.SSH.KnownHosts) {
		if !slices.Contains(had, h) {
			return "a host of remote.sources.ssh.knownHosts, " + h
		}
	}
	return ""
}

// newHost names, after what, the first extra host of next that counts and that stored does not hold as one that counts; "" for none.
// The patterns are compared by their text, so a narrower pattern beside a wider stored one is new: the careful side.
func newHost(what string, stored, next []ExtraHost, counts func(ExtraHost) bool) string {
	for _, h := range next {
		if counts(h) && !slices.ContainsFunc(stored, func(o ExtraHost) bool { return o.Pattern == h.Pattern && counts(o) }) {
			return what + ", " + h.Pattern
		}
	}
	return ""
}

// checkDelegatedRemote adds the violations of an Owner's remote section to v. stored is the section the repository
// holds (nil for none), next the validated section, pending its secret fields and moves whether the write changes
// where the stored credential goes.
func checkDelegatedRemote(v *validation, stored, next *RemoteSettings, pending []pendingSecret, m credentialMoves) {
	moves := m.upstream != ""
	for _, p := range pending {
		switch {
		case p.op == secretReference && !holdsReference(stored, p.ref):
			v.named(errs.CodeSecretValueRequired, p.at()+"/secretRef", errs.ReasonValueNeeded,
				"an Owner gives the secret as a value: a secretRef names a secret of the installation, and only the reference the repository holds may be sent back unchanged")
		case p.op != secretSeal && m.of(p.field) != "":
			m.refuse(v, p)
		}
	}
	pathMoves := stored == nil || pathHostsWiden(*stored, *next)
	if m := next.OutboundProxy.Mode; m != ProxyDefault && (pathMoves || stored.OutboundProxy.Mode != m || !sameProxyName(stored.OutboundProxy, next.OutboundProxy)) {
		v.named(errs.CodeOutboundPathRestricted, "/remote/outboundProxy/mode", errs.ReasonAdminOnly,
			"a repository of a project takes the installation's outbound proxy (mode default); a mode or a named proxy an administrator of Quader set stays only while url and extraHosts stay")
	}
	if cc := next.ClientCertificate; cc != nil && (moves || stored == nil || stored.ClientCertificate == nil || *stored.ClientCertificate != *cc) {
		v.named(errs.CodeOutboundPathRestricted, "/remote/clientCertificate", errs.ReasonAdminOnly,
			"a repository of a project presents no client certificate (null): a certificate is the installation's credential; one an administrator of Quader chose stays only while the hosts its credentials go to stay (Q-REPO-586)")
	}
	if sn := next.SourceNetwork; sn != nil && (pathMoves || stored.SourceNetwork == nil || *stored.SourceNetwork != *sn) {
		v.named(errs.CodeOutboundPathRestricted, "/remote/sourceNetwork", errs.ReasonAdminOnly,
			"a repository of a project takes no source network of its own (null); one an administrator of Quader set stays only while url and extraHosts stay")
	}
	if on := next.PrivateAddresses; on != nil && *on && (pathMoves || stored.PrivateAddresses == nil || !*stored.PrivateAddresses) {
		v.named(errs.CodeOutboundPathRestricted, "/remote/privateAddresses", errs.ReasonAdminOnly,
			"a repository of a project reaches no private address (false); true, set by an administrator of Quader, stays only while url and extraHosts stay")
	}
}

// holdsReference reports whether the stored section names ref as its password.
func holdsReference(stored *RemoteSettings, ref SecretRef) bool {
	return stored != nil && stored.Password != nil && stored.Password.Ref != nil && *stored.Password.Ref == ref
}

// ansibleAuthURL is the member ansible.authUrl of a document, "" for none (R-ANS-019): the realm the stored refresh token
// is sent to. Any change of it, a new, a moved or a removed endpoint, changes where the credential goes (Q-REPO-504).
func ansibleAuthURL(d *Document) string {
	if d == nil || len(d.Ansible) == 0 {
		return ""
	}
	var m struct {
		AuthURL string `json:"authUrl"`
	}
	_ = json.Unmarshal(d.Ansible, &m) //nolint:errcheck // a member that does not read was refused by its validation
	return m.AuthURL
}

// pathHostsWiden reports whether next reaches a host through the outbound path that
// stored does not: another url or an extra host stored does not name.
func pathHostsWiden(stored, next RemoteSettings) bool {
	if next.URL != stored.URL {
		return true
	}
	return slices.ContainsFunc(next.ExtraHosts, func(h ExtraHost) bool {
		return !slices.ContainsFunc(stored.ExtraHosts, func(o ExtraHost) bool { return o.Pattern == h.Pattern })
	})
}

// An Owner may not weaken the scanning (R-VULN-002, Q-VULN-69). The role owner lets it change a repository of its project, but a
// download block lifts by a triage decision (vulnerabilities:triage) or a configuration of the whole installation
// (repositories:write-config); a write that switched the member off or turned a block off would lift the blocks of the
// repository without either. vuln_weaken.go says what weakens.

// restrictedVulnerabilities refuses (403 vulnerability_weakening_refused) the write of a restricted caller that weakens the
// member `vulnerabilities`, unless the writer holds vulnerabilities:triage. cur is the stored document; nd names its project and
// its key, which the cause of a refusal carries.
func restrictedVulnerabilities(c Caller, cur, nd *Document) error {
	if !c.Restricted || c.MayWeakenVulnerabilities {
		return nil
	}
	if weak := weakenedVulnerabilities(cur, nd); len(weak) > 0 {
		return errs.E(errs.Forbidden, errs.CodeVulnerabilityWeakeningRefused,
			"The write weakens vulnerabilities."+strings.Join(weak, ", vulnerabilities.")+
				": that needs repositories:write-config or vulnerabilities:triage, which the role owner does not carry.", nd.refusedFor(permissionWriteConfig))
	}
	if weakenedDistribution(cur, nd) {
		return errs.E(errs.Forbidden, errs.CodeVulnerabilityWeakeningRefused,
			"The write takes the repository out of the advisories rpm.distribution matched it against: "+
				"that needs repositories:write-config or vulnerabilities:triage, which the role owner does not carry.", nd.refusedFor(permissionWriteConfig))
	}
	if weakenedMalware(cur, nd) {
		return errs.E(errs.Forbidden, errs.CodeMalwareWeakeningRefused,
			"The write switches malware.onlyChecked off: that needs repositories:write-config or vulnerabilities:triage, which the role owner does not carry.",
			nd.refusedFor(permissionWriteConfig))
	}
	if weakenedSignatures(cur, nd) {
		return errs.E(errs.Forbidden, errs.CodeSignatureWeakeningRefused,
			"The write weakens the repository's gate of signatures (signatures.onlyVerified switched off or more trust anchors accepted): "+
				"that needs repositories:write-config or vulnerabilities:triage, which the role owner does not carry.", nd.refusedFor(permissionWriteConfig))
	}
	return nil
}

// weakenedSignatures reports whether a write weakens the gate of signatures (R-SIG-061, the table of its order): the gate switched off, a
// list of anchors replaced by any anchor, a reference added. An Owner may narrow it and may not weaken it, as the malware setting
// (Q-MAL-31); a create is compared with the defaults and never weakens.
func weakenedSignatures(cur, nd *Document) bool {
	return gateset.Order(signatureGateOf(cur.Signatures), signatureGateOf(nd.Signatures)) == gateset.Weakens
}

// weakenedMalware reports whether a write switches the member malware.onlyChecked off (R-MAL-020, Q-MAL-31): a weakening as
// R-VULN-002 defines one, which a project Owner may not make. An absent member is off.
func weakenedMalware(cur, nd *Document) bool {
	return malwareOnlyChecked(cur.Malware) && !malwareOnlyChecked(nd.Malware)
}

// sameProxyName reports whether two outbound proxy settings name the same proxy, or none.
func sameProxyName(a, b OutboundProxy) bool {
	return (a.Name == nil) == (b.Name == nil) && (a.Name == nil || *a.Name == *b.Name)
}

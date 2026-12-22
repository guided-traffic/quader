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
// Every writer (Q-REPO-503): a stored sealed credential stays only while the places it goes to stay. A write that
// changes the url, adds a host that receives credentials, turns forwardAuthOnRedirect on or changes ansible.authUrl
// (Q-REPO-504) gives the value again or removes it; {"set": true} is refused. A mounted reference stays bound to its
// domain (Q-REPO-493). The writes of the product in the project upstream keep their own rule of the hosts (Q-REPO-377).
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
// The unsaved upstream test has the rules of a create.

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
	if cur != nil {
		// A stored section that does not load holds nothing to keep: the write is
		// checked like a create.
		stored, _ = parseStoredRemote(cur.Remote)
	}
	m := credentialMoves{
		upstream: stored != nil && (credentialHostsWiden(*stored, *next) || ansibleAuthURL(cur) != ansibleAuthURL(nd)),
		ssh:      stored != nil && knownHostsWiden(*stored, *next),
		s3:       stored != nil && sendHostsWiden(*stored, *next),
	}
	if !c.Restricted {
		checkKeptCredential(v, nd.pending, m)
		return
	}
	checkDelegatedRemote(v, stored, next, nd.pending, m)
	checkDelegatedMirror(v, stored, next)
	checkDelegatedFormatMirror(v, cur, nd)
	if cur != nil {
		checkDelegatedMirrorScope(v, stored, next)
	}
}

// credentialMovesDetail is the refusal of a kept credential whose places changed.
const credentialMovesDetail = "the write changes where the stored credential goes (url, an extra host with sendCredentials, " +
	"forwardAuthOnRedirect, ansible.authUrl, a host of remote.sources.ssh.knownHosts): give the value again, or remove it"

// credentialMoves says which credentials a write sends to a host they did not go to: the upstream's (password and sensitive headers),
// the SSH key of remote.sources (the hosts of its known hosts) and the S3 key (the extra hosts with sendCredentials). The service
// account's tokens go to Google's hosts alone and never move.
type credentialMoves struct{ upstream, ssh, s3 bool }

func (m credentialMoves) of(field string) bool {
	switch field {
	case FieldSourcesSSHKey:
		return m.ssh
	case FieldSourcesS3Secret:
		return m.s3
	case FieldSourcesGCSKey:
		return false
	}
	return m.upstream
}

// checkKeptCredential refuses a kept sealed value ({"set": true}) when the write moves where it goes (Q-REPO-503).
func checkKeptCredential(v *validation, pending []pendingSecret, m credentialMoves) {
	for _, p := range pending {
		if p.op == secretKeep && m.of(p.field) {
			v.named(errs.CodeSecretValueRequired, p.at(), errs.ReasonValueNeeded, credentialMovesDetail)
		}
	}
}

// knownHostsWiden reports whether next pins a host stored does not, to which the stored SSH key would go.
func knownHostsWiden(stored, next RemoteSettings) bool {
	if next.Sources == nil || next.Sources.SSH.KnownHosts == "" {
		return false
	}
	had := map[string]bool{}
	if stored.Sources != nil {
		for _, h := range knownHostNames(stored.Sources.SSH.KnownHosts) {
			had[h] = true
		}
	}
	for _, h := range knownHostNames(next.Sources.SSH.KnownHosts) {
		if !had[h] {
			return true
		}
	}
	return false
}

// sendHostsWiden reports whether next has an extra host with sendCredentials that stored has not.
func sendHostsWiden(stored, next RemoteSettings) bool {
	return slices.ContainsFunc(next.ExtraHosts, func(h ExtraHost) bool {
		return h.SendCredentials && !slices.ContainsFunc(stored.ExtraHosts, func(o ExtraHost) bool { return o.SendCredentials && o.Pattern == h.Pattern })
	})
}

// checkDelegatedRemote adds the violations of an Owner's remote section to v. stored is the section the repository
// holds (nil for none), next the validated section, pending its secret fields and moves whether the write changes
// where the stored credential goes.
func checkDelegatedRemote(v *validation, stored, next *RemoteSettings, pending []pendingSecret, m credentialMoves) {
	moves := m.upstream
	for _, p := range pending {
		switch {
		case p.op == secretReference && !holdsReference(stored, p.ref):
			v.named(errs.CodeSecretValueRequired, p.at()+"/secretRef", errs.ReasonValueNeeded,
				"an Owner gives the secret as a value: a secretRef names a secret of the installation, and only the reference the repository holds may be sent back unchanged")
		case p.op != secretSeal && m.of(p.field):
			v.named(errs.CodeSecretValueRequired, p.at(), errs.ReasonValueNeeded, credentialMovesDetail)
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

// credentialHostsWiden reports whether next sends the credentials to a host stored
// does not: another url, a sendCredentials pattern stored has not, or redirects
// that now carry them (R-REPO-033, R-REPO-039).
func credentialHostsWiden(stored, next RemoteSettings) bool {
	if next.URL != stored.URL || (next.ForwardAuthOnRedirect && !stored.ForwardAuthOnRedirect) {
		return true
	}
	return slices.ContainsFunc(next.ExtraHosts, func(h ExtraHost) bool {
		return h.SendCredentials && !slices.Contains(stored.ExtraHosts, h)
	})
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
// member `vulnerabilities`, unless the writer holds vulnerabilities:triage. cur is the stored document.
func restrictedVulnerabilities(c Caller, cur, nd *Document) error {
	if !c.Restricted || c.MayWeakenVulnerabilities {
		return nil
	}
	if weak := weakenedVulnerabilities(cur, nd); len(weak) > 0 {
		return errs.E(errs.Forbidden, errs.CodeVulnerabilityWeakeningRefused,
			"The write weakens vulnerabilities."+strings.Join(weak, ", vulnerabilities.")+
				": that needs repositories:write-config or vulnerabilities:triage, which the role owner does not carry.")
	}
	if weakenedMalware(cur, nd) {
		return errs.E(errs.Forbidden, errs.CodeMalwareWeakeningRefused,
			"The write switches malware.onlyChecked off: that needs repositories:write-config or vulnerabilities:triage, which the role owner does not carry.")
	}
	if weakenedSignatures(cur, nd) {
		return errs.E(errs.Forbidden, errs.CodeSignatureWeakeningRefused,
			"The write weakens the repository's gate of signatures (signatures.onlyVerified switched off or more trust anchors accepted): "+
				"that needs repositories:write-config or vulnerabilities:triage, which the role owner does not carry.")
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

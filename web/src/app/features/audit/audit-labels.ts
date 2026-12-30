import { REGISTERED_AUDIT_ACTIONS } from './audit-actions.fixture';

/** The translated label of an audit event name (R-UI-037); an unknown name is shown as it is. */
export function auditActionLabel(action: string): string {
  switch (action) {
    case 'ansible.hub.exchange_failed':
      return $localize`:@@audit.action.ansible.hub.exchange_failed:Ansible Hub token exchange failed`;
    case 'ansible.import_task.failed':
      return $localize`:@@audit.action.ansible.import_task.failed:Ansible collection import failed`;
    case 'ansible.signature.added':
      return $localize`:@@audit.action.ansible.signature.added:Ansible collection signature added`;
    case 'ansible.signature.removed':
      return $localize`:@@audit.action.ansible.signature.removed:Ansible collection signature removed`;
    case 'ansible.tombstone.cleared':
      return $localize`:@@audit.action.ansible.tombstone.cleared:Ansible tombstone cleared`;
    case 'ansible.version.deleted':
      return $localize`:@@audit.action.ansible.version.deleted:Ansible collection version deleted`;
    case 'artifact.cached':
      return $localize`:@@audit.action.artifact.cached:File cached from the upstream`;
    case 'artifact.copied':
      return $localize`:@@audit.action.artifact.copied:File copied`;
    case 'artifact.delete_stopped':
      return $localize`:@@audit.action.artifact.delete_stopped:Large delete stopped`;
    case 'artifact.deleted':
      return $localize`:@@audit.action.artifact.deleted:File or folder deleted`;
    case 'artifact.deployed':
      return $localize`:@@audit.action.artifact.deployed:File deployed`;
    case 'artifact.downloaded':
      return $localize`:@@audit.action.artifact.downloaded:File downloaded`;
    case 'artifact.moved':
      return $localize`:@@audit.action.artifact.moved:File moved`;
    case 'artifact.properties_changed':
      return $localize`:@@audit.action.artifact.properties_changed:Properties changed`;
    case 'artifact.purged':
      return $localize`:@@audit.action.artifact.purged:File removed from the trash can for good`;
    case 'artifact.restored':
      return $localize`:@@audit.action.artifact.restored:File restored from the trash can`;
    case 'audit.exported':
      return $localize`:@@audit.action.audit.exported:Audit log exported`;
    case 'audit.read':
      return $localize`:@@audit.action.audit.read:Audit log read`;
    case 'auth.breakglass.locked':
      return $localize`:@@audit.action.auth.breakglass.locked:Local administrator locked`;
    case 'auth.breakglass.login':
      return $localize`:@@audit.action.auth.breakglass.login:Local administrator sign-in`;
    case 'auth.breakglass.unlocked':
      return $localize`:@@audit.action.auth.breakglass.unlocked:Local administrator unlocked`;
    case 'auth.credential.rejected':
      return $localize`:@@audit.action.auth.credential.rejected:Credential rejected`;
    case 'auth.csrf_failed':
      return $localize`:@@audit.action.auth.csrf_failed:Request refused by the forgery protection`;
    case 'auth.login.failed':
      return $localize`:@@audit.action.auth.login.failed:Sign-in failed`;
    case 'auth.login.succeeded':
      return $localize`:@@audit.action.auth.login.succeeded:Signed in`;
    case 'auth.logout':
      return $localize`:@@audit.action.auth.logout:Signed out`;
    case 'auth.registry_token.denied':
      return $localize`:@@audit.action.auth.registry_token.denied:Registry token refused`;
    case 'auth.session.ended':
      return $localize`:@@audit.action.auth.session.ended:Session ended`;
    case 'authz.denied':
      return $localize`:@@audit.action.authz.denied:Request denied`;
    case 'authz.ownership.added':
      return $localize`:@@audit.action.authz.ownership.added:Package owner added`;
    case 'authz.ownership.claimed':
      return $localize`:@@audit.action.authz.ownership.claimed:Package name claimed`;
    case 'authz.ownership.released':
      return $localize`:@@audit.action.authz.ownership.released:Package name released`;
    case 'authz.ownership.removed':
      return $localize`:@@audit.action.authz.ownership.removed:Package owner removed`;
    case 'authz.policy.created':
      return $localize`:@@audit.action.authz.policy.created:Permission policy created`;
    case 'authz.policy.deleted':
      return $localize`:@@audit.action.authz.policy.deleted:Permission policy deleted`;
    case 'authz.policy.updated':
      return $localize`:@@audit.action.authz.policy.updated:Permission policy changed`;
    case 'authz.project.avatar_removed':
      return $localize`:@@audit.action.authz.project.avatar_removed:Project icon removed`;
    case 'authz.project.avatar_set':
      return $localize`:@@audit.action.authz.project.avatar_set:Project icon set`;
    case 'authz.project.created':
      return $localize`:@@audit.action.authz.project.created:Project created`;
    case 'authz.project.deleted':
      return $localize`:@@audit.action.authz.project.deleted:Project deleted`;
    case 'authz.project.member_added':
      return $localize`:@@audit.action.authz.project.member_added:Project member added`;
    case 'authz.project.member_changed':
      return $localize`:@@audit.action.authz.project.member_changed:Project member's role changed`;
    case 'authz.project.member_removed':
      return $localize`:@@audit.action.authz.project.member_removed:Project member removed`;
    case 'authz.project.visibility_changed':
      return $localize`:@@audit.action.authz.project.visibility_changed:Project visibility changed`;
    case 'authz.project.updated':
      return $localize`:@@audit.action.authz.project.updated:Project changed`;
    case 'authz.read.allowed':
      return $localize`:@@audit.action.authz.read.allowed:Read allowed`;
    case 'authz.role.bound':
      return $localize`:@@audit.action.authz.role.bound:System role granted`;
    case 'authz.role.unbound':
      return $localize`:@@audit.action.authz.role.unbound:System role withdrawn`;
    case 'authz.settings.changed':
      return $localize`:@@audit.action.authz.settings.changed:Access setting of a repository changed`;
    case 'authz.write.allowed':
      return $localize`:@@audit.action.authz.write.allowed:Write allowed`;
    case 'bastion.contact':
      return $localize`:@@audit.action.bastion.contact:Bastion replica reported a change`;
    case 'bastion.created':
      return $localize`:@@audit.action.bastion.created:Bastion registered`;
    case 'bastion.data_key.handed':
      return $localize`:@@audit.action.bastion.data_key.handed:Data key of a file handed to a Bastion`;
    case 'bastion.configuration.changed':
      return $localize`:@@audit.action.bastion.configuration.changed:Bastion's configuration changed`;
    case 'bastion.deleted':
      return $localize`:@@audit.action.bastion.deleted:Bastion deleted`;
    case 'bastion.deployments.changed':
      return $localize`:@@audit.action.bastion.deployments.changed:Another deployment of a Bastion made contact`;
    case 'bastion.disabled':
      return $localize`:@@audit.action.bastion.disabled:Bastion disabled`;
    case 'bastion.downloads.dropped':
      return $localize`:@@audit.action.bastion.downloads.dropped:Bastion lost download records`;
    case 'bastion.enabled':
      return $localize`:@@audit.action.bastion.enabled:Bastion enabled`;
    case 'bastion.handover.disabled':
      return $localize`:@@audit.action.bastion.handover.disabled:Direct reads of a Bastion from the object store switched off`;
    case 'bastion.handover.enabled':
      return $localize`:@@audit.action.bastion.handover.enabled:Direct reads of a Bastion from the object store switched on`;
    case 'bastion.project.allowed':
      return $localize`:@@audit.action.bastion.project.allowed:Project allowed for a Bastion`;
    case 'bastion.project.removed':
      return $localize`:@@audit.action.bastion.project.removed:Project taken off a Bastion`;
    case 'bastion.sign.closed':
      return $localize`:@@audit.action.bastion.sign.closed:Sign on a Bastion closed`;
    case 'bastion.sign.continued':
      return $localize`:@@audit.action.bastion.sign.continued:Sign on a Bastion goes on`;
    case 'bastion.sign.opened':
      return $localize`:@@audit.action.bastion.sign.opened:Sign on a Bastion opened`;
    case 'bastion.updated':
      return $localize`:@@audit.action.bastion.updated:Bastion changed`;
    case 'ci_account.connected':
      return $localize`:@@audit.action.ci_account.connected:Account at a CI provider connected`;
    case 'ci_account.disconnected':
      return $localize`:@@audit.action.ci_account.disconnected:Account at a CI provider disconnected`;
    case 'ci_account.provider_revocation':
      return $localize`:@@audit.action.ci_account.provider_revocation:Access revoked at a CI provider`;
    case 'ci_account.used':
      return $localize`:@@audit.action.ci_account.used:Account at a CI provider used`;
    case 'cli_login.approved':
      return $localize`:@@audit.action.cli_login.approved:Command-line login approved`;
    case 'cli_login.denied':
      return $localize`:@@audit.action.cli_login.denied:Command-line login denied`;
    case 'cli_login.poll_refused':
      return $localize`:@@audit.action.cli_login.poll_refused:Command-line login refused to another network`;
    case 'ci.delegation.created':
      return $localize`:@@audit.action.ci.delegation.created:CI mapping delegation created`;
    case 'ci.delegation.deleted':
      return $localize`:@@audit.action.ci.delegation.deleted:CI mapping delegation deleted`;
    case 'ci.delegation.updated':
      return $localize`:@@audit.action.ci.delegation.updated:CI mapping delegation changed`;
    case 'ci.exchange.denied':
      return $localize`:@@audit.action.ci.exchange.denied:CI token exchange refused`;
    case 'ci.exchange.repeated':
      return $localize`:@@audit.action.ci.exchange.repeated:CI token exchange repeated`;
    case 'ci.exchange.replayed':
      return $localize`:@@audit.action.ci.exchange.replayed:Reused CI job token refused`;
    case 'ci.exchange.succeeded':
      return $localize`:@@audit.action.ci.exchange.succeeded:CI token issued`;
    case 'ci.issuer.created':
      return $localize`:@@audit.action.ci.issuer.created:CI issuer created`;
    case 'ci.issuer.deleted':
      return $localize`:@@audit.action.ci.issuer.deleted:CI issuer deleted`;
    case 'ci.issuer.disabled':
      return $localize`:@@audit.action.ci.issuer.disabled:CI issuer disabled`;
    case 'ci.issuer.enabled':
      return $localize`:@@audit.action.ci.issuer.enabled:CI issuer enabled`;
    case 'ci.issuer.updated':
      return $localize`:@@audit.action.ci.issuer.updated:CI issuer changed`;
    case 'ci.keys.refresh_failed':
      return $localize`:@@audit.action.ci.keys.refresh_failed:CI signing keys not refreshed`;
    case 'ci.keys.refreshed':
      return $localize`:@@audit.action.ci.keys.refreshed:CI signing keys refreshed`;
    case 'ci.mapping.created':
      return $localize`:@@audit.action.ci.mapping.created:CI mapping created`;
    case 'ci.mapping.deleted':
      return $localize`:@@audit.action.ci.mapping.deleted:CI mapping deleted`;
    case 'ci.mapping.disabled':
      return $localize`:@@audit.action.ci.mapping.disabled:CI mapping disabled`;
    case 'ci.mapping.enabled':
      return $localize`:@@audit.action.ci.mapping.enabled:CI mapping enabled`;
    case 'ci.mapping.updated':
      return $localize`:@@audit.action.ci.mapping.updated:CI mapping changed`;
    case 'ci.package_ownership.claimed':
      return $localize`:@@audit.action.ci.package_ownership.claimed:Package name claimed by a CI job`;
    case 'ci.package_ownership.conflict':
      return $localize`:@@audit.action.ci.package_ownership.conflict:CI job refused: the package has another owner`;
    case 'ci.token.revoked':
      return $localize`:@@audit.action.ci.token.revoked:CI token revoked`;
    case 'cleanup.exception.removed':
      return $localize`:@@audit.action.cleanup.exception.removed:Exception of a cleanup rule removed`;
    case 'cleanup.marks.executed':
      return $localize`:@@audit.action.cleanup.marks.executed:Deletion of versions marked by a cleanup rule started`;
    case 'cleanup.rule.changed':
      return $localize`:@@audit.action.cleanup.rule.changed:Cleanup rule changed`;
    case 'cleanup.rule.created':
      return $localize`:@@audit.action.cleanup.rule.created:Cleanup rule created`;
    case 'cleanup.rule.deleted':
      return $localize`:@@audit.action.cleanup.rule.deleted:Cleanup rule deleted`;
    case 'cleanup.rules.disabled':
      return $localize`:@@audit.action.cleanup.rules.disabled:Every cleanup rule disabled`;
    case 'cleanup.run.finished':
      return $localize`:@@audit.action.cleanup.run.finished:Cleanup run finished`;
    case 'cleanup.run.started':
      return $localize`:@@audit.action.cleanup.run.started:Cleanup run started`;
    case 'cleanup.run.stopped':
      return $localize`:@@audit.action.cleanup.run.stopped:Cleanup run stopped`;
    case 'cleanup.version.kept':
      return $localize`:@@audit.action.cleanup.version.kept:Version kept against a cleanup rule`;
    case 'cleanup.version.marked':
      return $localize`:@@audit.action.cleanup.version.marked:Versions marked for deletion by a cleanup rule`;
    case 'deb.coordinates.changed':
      return $localize`:@@audit.action.deb.coordinates.changed:Debian package coordinates changed`;
    case 'deb.package.deleted':
      return $localize`:@@audit.action.deb.package.deleted:Debian package deleted`;
    case 'repository.signing_key.created':
      return $localize`:@@audit.action.repository.signing_key.created:Repository signing key created`;
    case 'repository.signing_key.promoted':
      return $localize`:@@audit.action.repository.signing_key.promoted:Repository signing key promoted to primary`;
    case 'repository.signing_key.reinstated':
      return $localize`:@@audit.action.repository.signing_key.reinstated:Repository signing key reinstated`;
    case 'repository.signing_key.retired':
      return $localize`:@@audit.action.repository.signing_key.retired:Repository signing key retired`;
    case 'deb.upstream_signature_invalid':
      return $localize`:@@audit.action.deb.upstream_signature_invalid:Invalid signature of a Debian upstream`;
    case 'endpoint.access.changed':
      return $localize`:@@audit.action.endpoint.access.changed:Access of the default endpoint changed`;
    case 'endpoint.exposure.created':
      return $localize`:@@audit.action.endpoint.exposure.created:Exposure rule created`;
    case 'endpoint.exposure.deleted':
      return $localize`:@@audit.action.endpoint.exposure.deleted:Exposure rule deleted`;
    case 'endpoint.exposure.updated':
      return $localize`:@@audit.action.endpoint.exposure.updated:Exposure rule changed`;
    case 'endpoint.host_roots.changed':
      return $localize`:@@audit.action.endpoint.host_roots.changed:Hosts bound to repositories changed`;
    case 'file.link.created':
      return $localize`:@@audit.action.file.link.created:Link to a file created`;
    case 'file.link.revoked':
      return $localize`:@@audit.action.file.link.revoked:Link to a file revoked`;
    case 'group.created':
      return $localize`:@@audit.action.group.created:Group created`;
    case 'group.deleted':
      return $localize`:@@audit.action.group.deleted:Group deleted`;
    case 'group.external_changed':
      return $localize`:@@audit.action.group.external_changed:Group's switch Members are external changed`;
    case 'group.members.changed':
      return $localize`:@@audit.action.group.members.changed:Group members changed`;
    case 'group.updated':
      return $localize`:@@audit.action.group.updated:Group changed`;
    case 'limits.assignment.created':
      return $localize`:@@audit.action.limits.assignment.created:Download limit rule created`;
    case 'limits.assignment.deleted':
      return $localize`:@@audit.action.limits.assignment.deleted:Download limit rule deleted`;
    case 'limits.assignment.updated':
      return $localize`:@@audit.action.limits.assignment.updated:Download limit rule changed`;
    case 'limits.block.lifted':
      return $localize`:@@audit.action.limits.block.lifted:Download block lifted`;
    case 'limits.block.started':
      return $localize`:@@audit.action.limits.block.started:Caller blocked after refused requests`;
    case 'limits.ceiling.changed':
      return $localize`:@@audit.action.limits.ceiling.changed:Repository ceiling changed`;
    case 'limits.mode.changed':
      return $localize`:@@audit.action.limits.mode.changed:Download limits switched between Audit and Enforce`;
    case 'limits.profile.created':
      return $localize`:@@audit.action.limits.profile.created:Limit profile created`;
    case 'limits.profile.deleted':
      return $localize`:@@audit.action.limits.profile.deleted:Limit profile deleted`;
    case 'limits.profile.updated':
      return $localize`:@@audit.action.limits.profile.updated:Limit profile changed`;
    case 'limits.project_maximum.changed':
      return $localize`:@@audit.action.limits.project_maximum.changed:Project maximum for download limits changed`;
    case 'limits.settings.changed':
      return $localize`:@@audit.action.limits.settings.changed:Download limit settings changed`;
    case 'limits.usage.set_aside':
      return $localize`:@@audit.action.limits.usage.set_aside:Usage row discarded, the database refused it`;
    case 'malware.cleared':
      return $localize`:@@audit.action.malware.cleared:Malware find cleared by a rescan`;
    case 'malware.database.failed':
      return $localize`:@@audit.action.malware.database.failed:Malware signature update failed`;
    case 'malware.database.imported':
      return $localize`:@@audit.action.malware.database.imported:Malware signatures imported`;
    case 'malware.download_blocked':
      return $localize`:@@audit.action.malware.download_blocked:Download blocked by the malware scan`;
    case 'malware.found':
      return $localize`:@@audit.action.malware.found:Malware found in a file`;
    case 'malware.release.granted':
      return $localize`:@@audit.action.malware.release.granted:File released despite the malware scan`;
    case 'malware.release.withdrawn':
      return $localize`:@@audit.action.malware.release.withdrawn:File's release despite the malware scan withdrawn`;
    case 'malware.settings.changed':
      return $localize`:@@audit.action.malware.settings.changed:Malware scan setting changed`;
    case 'mirror.bound_reached':
      return $localize`:@@audit.action.mirror.bound_reached:Mirror reached its limit`;
    case 'mirror.pass_completed':
      return $localize`:@@audit.action.mirror.pass_completed:Mirror pass ended`;
    case 'mirror.pass_failed':
      return $localize`:@@audit.action.mirror.pass_failed:Mirror pass failed`;
    case 'mirror.pass_requested':
      return $localize`:@@audit.action.mirror.pass_requested:Mirror pass requested`;
    case 'mirror.rate_limited':
      return $localize`:@@audit.action.mirror.rate_limited:Mirror rate-limited by the upstream`;
    case 'npm.deprecate':
      return $localize`:@@audit.action.npm.deprecate:npm deprecation changed`;
    case 'npm.dist_tag.delete':
      return $localize`:@@audit.action.npm.dist_tag.delete:npm dist-tag removed`;
    case 'npm.dist_tag.set':
      return $localize`:@@audit.action.npm.dist_tag.set:npm dist-tag set`;
    case 'npm.publish':
      return $localize`:@@audit.action.npm.publish:npm package published`;
    case 'npm.publish.manifest_mismatch':
      return $localize`:@@audit.action.npm.publish.manifest_mismatch:npm publish refused: the manifest does not match`;
    case 'npm.remote.version_removed':
      return $localize`:@@audit.action.npm.remote.version_removed:npm version removed upstream`;
    case 'npm.trusted_publishing.exchange':
      return $localize`:@@audit.action.npm.trusted_publishing.exchange:npm trusted publishing token exchange`;
    case 'npm.unpublish':
      return $localize`:@@audit.action.npm.unpublish:npm version unpublished`;
    case 'npm.version.restored':
      return $localize`:@@audit.action.npm.version.restored:npm version restored from the trash can`;
    case 'oci.manifest.deleted':
      return $localize`:@@audit.action.oci.manifest.deleted:Image manifest deleted`;
    case 'oci.settings.changed':
      return $localize`:@@audit.action.oci.settings.changed:Retention of untagged images changed`;
    case 'ollama.manifest.deleted':
      return $localize`:@@audit.action.ollama.manifest.deleted:Ollama model manifest deleted`;
    case 'package.deleted':
      return $localize`:@@audit.action.package.deleted:Package version deleted`;
    case 'package.metadata_changed':
      return $localize`:@@audit.action.package.metadata_changed:Package metadata changed`;
    case 'package.published':
      return $localize`:@@audit.action.package.published:Package version published`;
    case 'proxy.egress_denied':
      return $localize`:@@audit.action.proxy.egress_denied:Upstream address blocked by the egress rules`;
    case 'proxy.global_offline_changed':
      return $localize`:@@audit.action.proxy.global_offline_changed:Global offline mode changed`;
    case 'proxy.integrity_mismatch':
      return $localize`:@@audit.action.proxy.integrity_mismatch:Upstream file failed its integrity check`;
    case 'proxy.tls_untrusted':
      return $localize`:@@audit.action.proxy.tls_untrusted:Upstream certificate not trusted`;
    case 'proxy.upstream_digest_changed':
      return $localize`:@@audit.action.proxy.upstream_digest_changed:Upstream changed a cached file's digest`;
    case 'proxy.upstream_replaced':
      return $localize`:@@audit.action.proxy.upstream_replaced:Upstream replaced a stored file`;
    case 'proxy.upstream_gone':
      return $localize`:@@audit.action.proxy.upstream_gone:Upstream no longer has a file`;
    case 'remote.delivery.refused':
      return $localize`:@@audit.action.remote.delivery.refused:Download refused by a rule of a remote repository`;
    case 'remote.download.cancelled':
      return $localize`:@@audit.action.remote.download.cancelled:Download into the cache cancelled`;
    case 'remote.download.retried':
      return $localize`:@@audit.action.remote.download.retried:Download into the cache started again`;
    case 'remote.download.started':
      return $localize`:@@audit.action.remote.download.started:Download into the cache started`;
    case 'remote.examination.discarded':
      return $localize`:@@audit.action.remote.examination.discarded:Version fetched for examination discarded`;
    case 'remote.request.allowed':
      return $localize`:@@audit.action.remote.request.allowed:Request for a package allowed`;
    case 'remote.request.created':
      return $localize`:@@audit.action.remote.request.created:Package requested in a remote repository`;
    case 'remote.request.declined':
      return $localize`:@@audit.action.remote.request.declined:Request for a package declined`;
    case 'remote.request.withdrawn':
      return $localize`:@@audit.action.remote.request.withdrawn:Request for a package withdrawn`;
    case 'remote.sync.created':
      return $localize`:@@audit.action.remote.sync.created:Download kept in sync set up`;
    case 'remote.sync.deleted':
      return $localize`:@@audit.action.remote.sync.deleted:Download kept in sync removed`;
    case 'remote.sync.paused':
      return $localize`:@@audit.action.remote.sync.paused:Download kept in sync paused`;
    case 'remote.sync.resumed':
      return $localize`:@@audit.action.remote.sync.resumed:Download kept in sync resumed`;
    case 'remote.sync.updated':
      return $localize`:@@audit.action.remote.sync.updated:Bounds of a download kept in sync changed`;
    case 'remote.rule.created':
      return $localize`:@@audit.action.remote.rule.created:Delivery rule of a remote repository added`;
    case 'remote.rule.deleted':
      return $localize`:@@audit.action.remote.rule.deleted:Delivery rule of a remote repository removed`;
    case 'remote.rule.updated':
      return $localize`:@@audit.action.remote.rule.updated:Delivery rule of a remote repository changed`;
    case 'client_certificate.created':
      return $localize`:@@audit.action.client_certificate.created:Client certificate stored`;
    case 'client_certificate.deleted':
      return $localize`:@@audit.action.client_certificate.deleted:Client certificate deleted`;
    case 'outbound_proxy.created':
      return $localize`:@@audit.action.outbound_proxy.created:Outbound proxy created`;
    case 'outbound_proxy.deleted':
      return $localize`:@@audit.action.outbound_proxy.deleted:Outbound proxy deleted`;
    case 'outbound_proxy.updated':
      return $localize`:@@audit.action.outbound_proxy.updated:Outbound proxy changed`;
    case 'property_set.created':
      return $localize`:@@audit.action.property_set.created:Property set created`;
    case 'property_set.deleted':
      return $localize`:@@audit.action.property_set.deleted:Property set deleted`;
    case 'property_set.repositories_changed':
      return $localize`:@@audit.action.property_set.repositories_changed:Repositories of a property set changed`;
    case 'property_set.updated':
      return $localize`:@@audit.action.property_set.updated:Property set changed`;
    case 'repository.avatar_removed':
      return $localize`:@@audit.action.repository.avatar_removed:Repository icon removed`;
    case 'repository.avatar_set':
      return $localize`:@@audit.action.repository.avatar_set:Repository icon set`;
    case 'repository.bastion.added':
      return $localize`:@@audit.action.repository.bastion.added:Repository distributed through a Bastion`;
    case 'repository.bastion.removed':
      return $localize`:@@audit.action.repository.bastion.removed:Repository no longer distributed through a Bastion`;
    case 'repository.cache_invalidated':
      return $localize`:@@audit.action.repository.cache_invalidated:Repository cache invalidated`;
    case 'repository.cache_deleted':
      return $localize`:@@audit.action.repository.cache_deleted:Repository cache deleted`;
    case 'repository.claims_changed':
      return $localize`:@@audit.action.repository.claims_changed:Repository's package claims changed`;
    case 'repository.created':
      return $localize`:@@audit.action.repository.created:Repository created`;
    case 'repository.deleted':
      return $localize`:@@audit.action.repository.deleted:Repository deleted`;
    case 'repository.disabled':
      return $localize`:@@audit.action.repository.disabled:Repository disabled`;
    case 'repository.moved':
      return $localize`:@@audit.action.repository.moved:Repository moved to another project`;
    case 'repository.moved_in':
      return $localize`:@@audit.action.repository.moved_in:Repository moved into this project`;
    case 'repository.narrowed':
      return $localize`:@@audit.action.repository.narrowed:Repository settings narrowed`;
    case 'repository.remote_package_shadowed':
      return $localize`:@@audit.action.repository.remote_package_shadowed:Local package shadows a remote one`;
    case 'repository.updated':
      return $localize`:@@audit.action.repository.updated:Repository changed`;
    case 'repository.upstream_account.credential_changed':
      return $localize`:@@audit.action.repository.upstream_account.credential_changed:Upstream account's credential changed`;
    case 'repository.upstream_terms.accepted':
      return $localize`:@@audit.action.repository.upstream_terms.accepted:Provider's terms accepted for a remote repository`;
    case 'serviceaccount.created':
      return $localize`:@@audit.action.serviceaccount.created:Service account created`;
    case 'serviceaccount.deleted':
      return $localize`:@@audit.action.serviceaccount.deleted:Service account deleted`;
    case 'serviceaccount.disabled':
      return $localize`:@@audit.action.serviceaccount.disabled:Service account disabled`;
    case 'serviceaccount.updated':
      return $localize`:@@audit.action.serviceaccount.updated:Service account changed`;
    case 'terraform.signing_key.created':
      return $localize`:@@audit.action.terraform.signing_key.created:Terraform signing key created`;
    case 'terraform.signing_key.promoted':
      return $localize`:@@audit.action.terraform.signing_key.promoted:Terraform signing key promoted to primary`;
    case 'terraform.signing_key.retired':
      return $localize`:@@audit.action.terraform.signing_key.retired:Terraform signing key retired`;
    case 'technicaltoken.created':
      return $localize`:@@audit.action.technicaltoken.created:Technical token created`;
    case 'technicaltoken.updated':
      return $localize`:@@audit.action.technicaltoken.updated:Technical token changed`;
    case 'technicaltoken.deleted':
      return $localize`:@@audit.action.technicaltoken.deleted:Technical token deleted`;
    case 'settings.visibility.changed':
      return $localize`:@@audit.action.settings.visibility.changed:Default visibility changed`;
    case 'settings.registry_presets.changed':
      return $localize`:@@audit.action.settings.registry_presets.changed:Registries of this installation changed`;
    case 'settings.auth.changed':
      return $localize`:@@audit.action.settings.auth.changed:Authentication settings changed`;
    case 'settings.agent.changed':
      return $localize`:@@audit.action.settings.agent.changed:Assistant settings changed`;
    case 'signature.anchor.created':
      return $localize`:@@audit.action.signature.anchor.created:Trust anchor added`;
    case 'signature.anchor.removed':
      return $localize`:@@audit.action.signature.anchor.removed:Trust anchor removed`;
    case 'signature.anchor.updated':
      return $localize`:@@audit.action.signature.anchor.updated:Trust anchor changed`;
    case 'signature.attestation_refused':
      return $localize`:@@audit.action.signature.attestation_refused:Upload refused: an attestation failed its check`;
    case 'signature.download_by_writer':
      return $localize`:@@audit.action.signature.download_by_writer:Download by a writer: no verified signature`;
    case 'signature.download_refused':
      return $localize`:@@audit.action.signature.download_refused:Download refused: no verified signature`;
    case 'signature.invalid':
      return $localize`:@@audit.action.signature.invalid:Invalid signature found`;
    case 'signature.release.granted':
      return $localize`:@@audit.action.signature.release.granted:Artifact released for a repository's signature check`;
    case 'signature.release.withdrawn':
      return $localize`:@@audit.action.signature.release.withdrawn:Release for a repository's signature check withdrawn`;
    case 'signature.settings.changed':
      return $localize`:@@audit.action.signature.settings.changed:Project trust anchor setting changed`;
    case 'signature.signer.blocked':
      return $localize`:@@audit.action.signature.signer.blocked:Signer blocked`;
    case 'signature.signer.unblocked':
      return $localize`:@@audit.action.signature.signer.unblocked:Signer unblocked`;
    case 'signature.trust_root.failed':
      return $localize`:@@audit.action.signature.trust_root.failed:Public Sigstore root update failed`;
    case 'signature.trust_root.updated':
      return $localize`:@@audit.action.signature.trust_root.updated:Public Sigstore root updated`;
    case 'signing.failed':
      return $localize`:@@audit.action.signing.failed:Signing failed`;
    case 'signing.identity.installed':
      return $localize`:@@audit.action.signing.identity.installed:Signing identity installed`;
    case 'signing.identity.key_created':
      return $localize`:@@audit.action.signing.identity.key_created:Signing key created`;
    case 'signing.identity.refused':
      return $localize`:@@audit.action.signing.identity.refused:Signing identity of the Helm configuration refused`;
    case 'signing.identity.removed':
      return $localize`:@@audit.action.signing.identity.removed:Signing identity removed`;
    case 'signing.identity.retired':
      return $localize`:@@audit.action.signing.identity.retired:Signing identity retired`;
    case 'signing.identity.switched':
      return $localize`:@@audit.action.signing.identity.switched:Signing identity switched`;
    case 'storage.blob.rechecked':
      return $localize`:@@audit.action.storage.blob.rechecked:Stored content checked again`;
    case 'storage.finding.acknowledged':
      return $localize`:@@audit.action.storage.finding.acknowledged:Damaged copy acknowledged`;
    case 'storage.download_links.changed':
      return $localize`:@@audit.action.storage.download_links.changed:Download link setting changed`;
    case 'storage.quota.changed':
      return $localize`:@@audit.action.storage.quota.changed:Storage quota of a project changed`;
    case 'storage.quota.reached':
      return $localize`:@@audit.action.storage.quota.reached:Storage quota reached`;
    case 'storage.quota.cleared':
      return $localize`:@@audit.action.storage.quota.cleared:Storage quota no longer reached`;
    case 'storage.capacity.changed':
      return $localize`:@@audit.action.storage.capacity.changed:Levels of the storage capacity changed`;
    case 'storage.capacity.warning':
      return $localize`:@@audit.action.storage.capacity.warning:Storage nearly full`;
    case 'storage.trash.changed':
      return $localize`:@@audit.action.storage.trash.changed:Trash can settings changed`;
    case 'storage.capacity.limit_reached':
      return $localize`:@@audit.action.storage.capacity.limit_reached:Storage full, uploads refused`;
    case 'storage.capacity.cleared':
      return $localize`:@@audit.action.storage.capacity.cleared:Storage no longer nearly full`;
    case 'system.backup.completed':
      return $localize`:@@audit.action.system.backup.completed:Backup completed`;
    case 'system.backup.deleted':
      return $localize`:@@audit.action.system.backup.deleted:Backup deleted`;
    case 'system.backup.failed':
      return $localize`:@@audit.action.system.backup.failed:Backup failed`;
    case 'system.backup.target_adopted':
      return $localize`:@@audit.action.system.backup.target_adopted:Backup target taken over`;
    case 'system.banner_changed':
      return $localize`:@@audit.action.system.banner_changed:Banner changed`;
    case 'system.caches_flushed':
      return $localize`:@@audit.action.system.caches_flushed:Caches of the installation flushed`;
    case 'system.time_format_changed':
      return $localize`:@@audit.action.system.time_format_changed:Default time format changed`;
    case 'system.theme_changed':
      return $localize`:@@audit.action.system.theme_changed:Default theme changed`;
    case 'system.release_check_changed':
      return $localize`:@@audit.action.system.release_check_changed:Check for newer versions turned on or off`;
    case 'system.upstream_contact_changed':
      return $localize`:@@audit.action.system.upstream_contact_changed:Contact address for public registries changed`;
    case 'system.deletions_paused':
      return $localize`:@@audit.action.system.deletions_paused:Deletions paused`;
    case 'system.deletions_resumed':
      return $localize`:@@audit.action.system.deletions_resumed:Deletions resumed`;
    case 'system.job.cancelled':
      return $localize`:@@audit.action.system.job.cancelled:Job cancelled`;
    case 'system.log_levels_changed':
      return $localize`:@@audit.action.system.log_levels_changed:Temporary log levels changed`;
    case 'system.worker_slots_changed':
      return $localize`:@@audit.action.system.worker_slots_changed:Work at once on each worker changed`;
    case 'system.maintenance_mode_changed':
      return $localize`:@@audit.action.system.maintenance_mode_changed:Maintenance mode changed`;
    case 'system.restore.journal_replayed':
      return $localize`:@@audit.action.system.restore.journal_replayed:Revocation journal replayed after a restore`;
    case 'system.restored':
      return $localize`:@@audit.action.system.restored:Installation restored`;
    case 'system.storage.blob_damaged':
      return $localize`:@@audit.action.system.storage.blob_damaged:Stored content found damaged`;
    case 'system.storage.connection_added':
      return $localize`:@@audit.action.system.storage.connection_added:Object-store connection seen for the first time`;
    case 'system.storage.connection_drained':
      return $localize`:@@audit.action.system.storage.connection_drained:Object-store connection drained`;
    case 'system.storage.connection_forgotten':
      return $localize`:@@audit.action.system.storage.connection_forgotten:Object-store connection forgotten`;
    case 'system.storage.key_generation_added':
      return $localize`:@@audit.action.system.storage.key_generation_added:New generation of a storage key drawn`;
    case 'system.storage.keys_destroyed':
      return $localize`:@@audit.action.system.storage.keys_destroyed:Storage keys of a retired connection destroyed`;
    case 'system.storage.keys_exported':
      return $localize`:@@audit.action.system.storage.keys_exported:Storage keys exported`;
    case 'system.storage.keys_imported':
      return $localize`:@@audit.action.system.storage.keys_imported:Storage keys imported`;
    case 'system.storage.versions_restored':
      return $localize`:@@audit.action.system.storage.versions_restored:Deleted storage objects restored`;
    case 'system.support_bundle_created':
      return $localize`:@@audit.action.system.support_bundle_created:Support bundle created`;
    case 'system.support_bundle_downloaded':
      return $localize`:@@audit.action.system.support_bundle_downloaded:Support bundle downloaded`;
    case 'system.support_bundle_deleted':
      return $localize`:@@audit.action.system.support_bundle_deleted:Support bundle deleted`;
    case 'system.task_triggered':
      return $localize`:@@audit.action.system.task_triggered:Maintenance task started`;
    case 'token.created':
      return $localize`:@@audit.action.token.created:Token created`;
    case 'token.expiring':
      return $localize`:@@audit.action.token.expiring:Token about to expire`;
    case 'token.rejected':
      return $localize`:@@audit.action.token.rejected:Token rejected`;
    case 'token.revoked':
      return $localize`:@@audit.action.token.revoked:Token revoked`;
    case 'token.rotated':
      return $localize`:@@audit.action.token.rotated:Token rotated`;
    case 'user.avatar.removed':
      return $localize`:@@audit.action.user.avatar.removed:Avatar removed`;
    case 'user.avatar.set':
      return $localize`:@@audit.action.user.avatar.set:Avatar set`;
    case 'user.created':
      return $localize`:@@audit.action.user.created:User created`;
    case 'user.deleted':
      return $localize`:@@audit.action.user.deleted:User deleted`;
    case 'user.external_changed':
      return $localize`:@@audit.action.user.external_changed:User's external flag changed`;
    case 'user.disabled':
      return $localize`:@@audit.action.user.disabled:User disabled`;
    case 'user.dormancy_warning':
      return $localize`:@@audit.action.user.dormancy_warning:User close to dormancy`;
    case 'user.enabled':
      return $localize`:@@audit.action.user.enabled:User enabled`;
    case 'user.groups.claim_missing':
      return $localize`:@@audit.action.user.groups.claim_missing:Group claim missing at sign-in`;
    case 'user.groups.claim_returned':
      return $localize`:@@audit.action.user.groups.claim_returned:Group claim back at sign-in`;
    case 'user.groups.result_skipped':
      return $localize`:@@audit.action.user.groups.result_skipped:Invalid group name skipped at sign-in`;
    case 'user.groups.synced':
      return $localize`:@@audit.action.user.groups.synced:Group memberships synchronised`;
    case 'user.rename_conflict':
      return $localize`:@@audit.action.user.rename_conflict:User rename conflict`;
    case 'user.renamed':
      return $localize`:@@audit.action.user.renamed:User renamed`;
    case 'user.updated':
      return $localize`:@@audit.action.user.updated:User changed`;
    case 'vulnerability.advisory.kind_changed':
      return $localize`:@@audit.action.vulnerability.advisory.kind_changed:Advisory kind changed`;
    case 'vulnerability.claimed_name_match':
      return $localize`:@@audit.action.vulnerability.claimed_name_match:Advisory matches a claimed package name`;
    case 'vulnerability.download_blocked':
      return $localize`:@@audit.action.vulnerability.download_blocked:Download blocked by a finding`;
    case 'vulnerability.finding.reopened':
      return $localize`:@@audit.action.vulnerability.finding.reopened:Finding reopened`;
    case 'vulnerability.finding.status_changed':
      return $localize`:@@audit.action.vulnerability.finding.status_changed:Finding status changed`;
    case 'vulnerability.source.failed':
      return $localize`:@@audit.action.vulnerability.source.failed:Advisory sync failed`;
    case 'vulnerability.source.imported':
      return $localize`:@@audit.action.vulnerability.source.imported:Advisory data imported`;
    default:
      return action;
  }
}

/** One suggestion of the action filter: a prefix (`token.*`) without a name, or an event type with its name. */
export interface ActionSuggestion {
  readonly value: string;
  readonly label: string | null;
}

/**
 * What the action filter suggests (R-UI-037): every prefix of the registry's event types at every level (`ci.*`, `ci.issuer.*`),
 * which the API matches as a prefix, then every type with its name. Both come from the audit registry (audit-actions.fixture.ts,
 * written by a Go test from internal/audit), so a new event type is suggested without a change here.
 */
export function actionSuggestions(types: readonly string[] = REGISTERED_AUDIT_ACTIONS): readonly ActionSuggestion[] {
  const prefixes = new Set<string>();
  for (const type of types) {
    const parts = type.split('.');
    for (let i = 1; i < parts.length; i++) prefixes.add(`${parts.slice(0, i).join('.')}.*`);
  }
  return [
    ...[...prefixes].sort().map((value) => ({ value, label: null })),
    ...types.map((value) => ({ value, label: auditActionLabel(value) })),
  ];
}

export function categoryLabel(category: string): string {
  switch (category) {
    case 'auth':
      return $localize`:@@audit.category.auth:Authentication`;
    case 'token':
      return $localize`:@@audit.category.token:Tokens`;
    case 'identity':
      return $localize`:@@audit.category.identity:Identities`;
    case 'authz':
      return $localize`:@@audit.category.authz:Authorization`;
    case 'repository':
      return $localize`:@@audit.category.repository:Repositories`;
    case 'content':
      return $localize`:@@audit.category.content:Content`;
    case 'system':
      return $localize`:@@audit.category.system:System`;
    case 'config':
      return $localize`:@@audit.category.config:Configuration`;
    case 'webhook':
      return $localize`:@@audit.category.webhook:Webhooks`;
    default:
      return category;
  }
}

export function outcomeLabel(outcome: string): string {
  switch (outcome) {
    case 'success':
      return $localize`:@@audit.outcome.success:Success`;
    case 'failure':
      return $localize`:@@audit.outcome.failure:Failure`;
    case 'denied':
      return $localize`:@@audit.outcome.denied:Denied`;
    case 'warning':
      return $localize`:@@audit.outcome.warning:Warning`;
    default:
      return outcome;
  }
}

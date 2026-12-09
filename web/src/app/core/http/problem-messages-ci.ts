/**
 * Translated messages of the problem codes of the GitLab CI federation (R-UI-042, R-UI-045, R-CI-002,
 * R-CI-010 to R-CI-014). `describeProblem` consults this table after the access table. The 422 codes
 * arrive as the `code` of the problem (an issuer's validation) or as `errors[].code` with the pointer
 * of the member (a mapping's save-time rules); both read from this one table. Returns null for a code
 * this table does not know. `action_not_allowed` and `repository_outside_project`
 * are in the access table.
 */
export function describeCiProblem(code: string | null): string | null {
  switch (code) {
    case 'discovery_unreachable':
      return $localize`:@@problem.ci.discovery-unreachable:The issuer's discovery document or key set could not be fetched. Check the issuer URL, that the server can reach it, and the outbound proxy setting.`;
    case 'issuer_mismatch':
      return $localize`:@@problem.ci.issuer-mismatch:The discovery document names a different issuer than the one entered. The issuer URL must match the document exactly.`;
    case 'no_usable_keys':
      return $localize`:@@problem.ci.no-usable-keys:The issuer publishes no signing key that Quader can use. Keys that are too weak or of an unknown type are ignored.`;
    case 'algorithms_not_offered':
      return $localize`:@@problem.ci.algorithms-not-offered:The issuer does not offer any of the allowed signing algorithms.`;
    case 'audience_required':
      return $localize`:@@problem.ci.audience-required:Enter at least one audience.`;
    case 'pin_claim_not_immutable':
      return $localize`:@@problem.ci.pin-claim-immutable:A pin claim must be an immutable ID of the CI system, such as GitLab's project_id or GitHub's repository_id, never a name or a path.`;
    case 'public_issuer_required':
      return $localize`:@@problem.ci.public-issuer-required:This issuer URL is public by construction, so it cannot be marked as a private issuer.`;
    case 'kind_not_available':
      return $localize`:@@problem.ci.snippet-kind-not-available:This CI snippet is not offered for this issuer: each CI system has its own, and the manual describes the job of another CI system.`;
    case 'issuer_managed_by_configuration':
      return $localize`:@@problem.ci.issuer-managed-by-configuration:This issuer is declared in config.ci.issuers of the Helm configuration and can only be changed there.`;
    case 'unconfirmed_write_unpinned':
      return $localize`:@@problem.ci.unconfirmed-write-unpinned:This CI system does not confirm that a branch is protected. A mapping that can publish, overwrite or delete must pin the repository and the exact branch with equals (and the environment where there is one), or, where the token names no repository, its identity.`;
    case 'every_job_on_public_issuer':
      return $localize`:@@problem.ci.every-job-on-public-issuer:This issuer is public: here “every job” would be every job of every account at this CI service. Give the jobs of one group, organisation or workspace read access with a mapping that pins its ID.`;
    case 'every_job_read_only':
      return $localize`:@@problem.ci.every-job-read-only:Every job of an issuer can only read. Remove the other actions, and any policy or group that grants more than read.`;
    case 'every_job_tier_only':
      return $localize`:@@problem.ci.every-job-tier-only:The condition "every job" belongs to the issuer's own setting for every job and to no other mapping.`;
    case 'pin_required':
      return $localize`:@@problem.ci.pin-required-any:The issuer is public, so the condition must pin a repository or a group: add an equals or in condition on one of the issuer's pin claims.`;
    case 'catch_all_condition':
      return $localize`:@@problem.ci.catch-all-condition:This condition matches every job of the issuer. Narrow it down to a project, a namespace or a ref.`;
    case 'unprotected_write':
      return $localize`:@@problem.ci.unprotected-write-any:A mapping that can publish, overwrite or delete must require protected refs: add the condition that the issuer's protection claim (ref_protected) is true, or allow unprotected refs in the options.`;
    case 'unpinned_write':
      return $localize`:@@problem.ci.unpinned-write-any:A mapping that can publish, overwrite or delete must pin a repository or a group with an equals or in condition.`;
    case 'empty_grant':
      return $localize`:@@problem.ci.empty-grant:The mapping grants nothing. Add a policy, a group or an inline grant.`;
    case 'template_invalid':
      return $localize`:@@problem.ci.template-invalid:The template is not valid. Check the braces, the claim name and the filter names.`;
    case 'template_unanchored':
      return $localize`:@@problem.ci.template-unanchored:A template in a repository pattern needs literal text next to the claim, for example a fixed suffix after it.`;
    case 'condition_invalid':
      return $localize`:@@problem.ci.condition-invalid:The condition is not valid: an empty list, too deep (4\u00a0levels), too many conditions (64), too many values (256), or a pattern that does not compile.`;
    case 'mapping_limit_reached':
      return $localize`:@@problem.ci.mapping-limit-reached:This issuer has the maximum number of mappings. Delete one first.`;
    case 'priority_taken':
      return $localize`:@@problem.ci.priority-taken:Another mapping of this tier has this priority. Priorities are unique within a tier.`;
    case 'unknown_policy':
      return $localize`:@@problem.ci.unknown-policy:A policy of the list does not exist.`;
    case 'unknown_group':
      return $localize`:@@problem.ci.unknown-group:A group of the list does not exist.`;
    case 'groups_not_allowed_in_project':
      return $localize`:@@problem.ci.groups-not-allowed-in-project:A project's mapping cannot carry groups. Groups are global grants; use the project's policies or inline grants.`;
    case 'policy_outside_project':
      return $localize`:@@problem.ci.policy-outside-project:A project's mapping can carry only the project's own policies.`;
    case 'issuer_not_available':
      return $localize`:@@problem.ci.issuer-not-available:This CI system is not available to projects. An administrator of Quader makes it available; until then a project's mapping on it can be deleted, not changed.`;
    case 'egress_denied':
      return $localize`:@@problem.ci.egress-denied:The server may not reach this address.`;
    case 'connect_required':
      return $localize`:@@problem.ci.connect-required:This sign-in has no access to your account at the provider, or the provider no longer accepts it. Connect the account again to go on.`;
    case 'ci_provider_sso_required':
      return $localize`:@@problem.ci.sso-required:GitHub shows this organization only after you authorize the app for its single sign-on. Authorize it at GitHub, then search again.`;
    case 'ci_provider_rate_limited':
      return $localize`:@@problem.ci.provider-rate-limited:The provider limits the requests of your account for now. Search again after the time it names.`;
    case 'pick_not_supported':
      return $localize`:@@problem.ci.pick-not-supported:The tokens of this CI system carry no claim for what was picked, so it cannot become a condition.`;
    case 'browse_provider_invalid':
      return $localize`:@@problem.ci.browse-provider-invalid:Choose a provider connection of this CI system's kind, or none.`;
    case 'outside_delegation':
      return $localize`:@@problem.ci.outside-delegation:This is outside what the delegation allows: its CI repositories, its repositories, its actions and its lifetime.`;
    case 'outside_own_rights':
      return $localize`:@@problem.ci.outside-own-rights:This is beyond your own rights in the project: a Maintainer's mapping grants only what the Maintainer holds itself.`;
    case 'mappings_outside_delegation':
      return $localize`:@@problem.ci.mappings-outside-delegation:The change would leave mappings of the delegation outside it. Change or delete them first.`;
    case 'derived_grant_not_allowed_in_tier':
      return $localize`:@@problem.ci.derived-not-in-tier:Not in this mapping: service accounts and groups from a claim belong to the mappings of the whole issuer, and the bound by the person who started the job to every mapping but the one every job reads with.`;
    case 'unknown_service_account':
      return $localize`:@@problem.ci.unknown-service-account:No service account has this name.`;
    case 'claim_groups_on_public_issuer':
      return $localize`:@@problem.ci.claim-groups-public:This issuer is public: anyone can create a group at its CI service and join it, so a claim proves no membership. Groups from a claim are not offered here.`;
    case 'claim_groups_allowed_unanchored':
      return $localize`:@@problem.ci.claim-groups-unanchored:Each allowed pattern needs a fixed part, such as gitlab-*: a pattern of only * and ? would let the claim name any group.`;
    case 'unknown_login_provider':
      return $localize`:@@problem.ci.unknown-login-provider:This installation has no login provider of this name. Choose one of the list.`;
    case 'login_provider_issuer_mismatch':
      return $localize`:@@problem.ci.login-provider-mismatch:This login provider belongs to another server than the CI system. A person is found only through the login provider of the same server, such as the same GitLab.`;
    case 'invalid_labels':
      return $localize`:@@problem.ci.invalid-labels:A mapping keeps at most 16\u00a0labels of the picker, each of 1 to 256\u00a0characters.`;
    case 'invalid_snippet':
      return $localize`:@@problem.ci.invalid-snippet:No snippet can be made for this mapping and client.`;
    default:
      return null;
  }
}

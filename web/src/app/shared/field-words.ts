import type { FieldProblem } from '../api/problem';
import type { Schema } from '../api/types';
import { formatSize } from '../features/packages/format-size';
import { formatCount } from './format-count';

/** The rule an entry of `invalid_value` names (R-API-009, Q-ARCH-1499): the API's closed list. */
export type FieldReason = Schema<'FieldReason'>;
/** What the bounds of an entry of `out_of_range` count (R-API-009, Q-ARCH-1499): the API's closed list. */
export type FieldUnit = Schema<'FieldUnit'>;

/**
 * What a refused value has to be, in the screen's language, by the reason the server names (R-UI-044, Q-UI-2557). The record is typed
 * over the API's closed list, so a reason without words fails the build; it is made when it is read, so the words are those of the
 * language loaded then. Each sentence says what to do; the server's English detail stands under the technical details only. The
 * checks of a signing identity's material keep the words of R-SIG-055 (`signing.check.*`).
 */
const reasonWordsTable = (): Readonly<Record<FieldReason, string>> => ({
  url: $localize`:@@field.reason.url:Enter a full address that starts with https:// or http://.`,
  url_no_userinfo: $localize`:@@field.reason.url-no-userinfo:Enter the address without a user name, password, query or fragment.`,
  proxy_url: $localize`:@@field.reason.proxy-url:Enter the proxy as scheme, host and port only, such as http://proxy.example:3128.`,
  https_required: $localize`:@@field.reason.https-required:Use https. Plain http is allowed only to this computer (localhost).`,
  duration: $localize`:@@field.reason.duration:Enter a duration such as 15m or 1h30m.`,
  time: $localize`:@@field.reason.time:Enter a date and time such as 2026-12-31T23:59:00Z.`,
  uuid: $localize`:@@field.reason.uuid:Enter an ID in the form of a UUID.`,
  name: $localize`:@@field.reason.name:Use letters, digits, dots, hyphens and underscores, and start with a letter or a digit.`,
  key: $localize`:@@field.reason.key:Use lower-case letters and digits, in groups joined by single hyphens.`,
  plain_text: $localize`:@@field.reason.plain-text:Remove control characters and direction marks from the text.`,
  header_value: $localize`:@@field.reason.header-value:Remove colons, line breaks and NUL characters: the value is sent in an HTTP header.`,
  header_name: $localize`:@@field.reason.header-name:Use letters, digits and !#$%&'*+-.^_\`|~ only, without spaces, such as X-Api-Key.`,
  regexp: $localize`:@@field.reason.regexp:Correct the regular expression: it is not valid.`,
  public_key: $localize`:@@field.reason.public-key:Paste a public key in the form this field asks for.`,
  certificate: $localize`:@@field.reason.certificate:Paste a valid certificate in PEM form.`,
  json_object: $localize`:@@field.reason.json-object:Enter a JSON object.`,
  cron: $localize`:@@field.reason.cron:Enter a schedule of five cron fields, such as 30 2 * * *.`,
  host: $localize`:@@field.reason.host:Enter a host name, such as registry.example.com or *.example.com.`,
  pattern: $localize`:@@field.reason.pattern:Correct the pattern: it does not follow the field's syntax.`,
  principal: $localize`:@@field.reason.principal:Enter a user or a group as user:NAME or group:NAME.`,
  media_type: $localize`:@@field.reason.media-type:Enter a media type such as text/html, in lower case and without parameters.`,
  number: $localize`:@@field.reason.number:Enter a whole number.`,
  path: $localize`:@@field.reason.path:Enter a path without empty, . or .. parts and without a slash at its start or end.`,
  syntax: $localize`:@@field.reason.syntax:Check how this value is written.`,
  unknown: $localize`:@@field.reason.unknown:This does not exist. Choose one that does.`,
  not_for_kind: $localize`:@@field.reason.not-for-kind:This does not apply to your choice. Leave it empty.`,
  needs_other: $localize`:@@field.reason.needs-other:This needs another setting as well. Fill in the related field.`,
  one_of_two: $localize`:@@field.reason.one-of-two:Choose at least one of the two.`,
  weak_key: $localize`:@@field.reason.weak-key:Use a stronger key: this one is too weak to trust, by its type or its length.`,
  own_project: $localize`:@@field.reason.own-project:Choose this project only: a project's choice administers its own project.`,
  fixed_value: $localize`:@@field.reason.fixed-value:This cannot be changed here. Keep the value shown.`,
  well_known: $localize`:@@field.reason.well-known:This address has a choice of its own already. Pick it from the list instead.`,
  credential_host: $localize`:@@field.reason.credential-host:The credentials would go to a host the remote does not trust. Use the address of a trusted host.`,
  credential_pattern: $localize`:@@field.reason.credential-pattern:This pattern would send the credential to hosts of other operators. Enter one host, or a pattern below one domain such as *.example.com.`,
  unreadable: $localize`:@@field.reason.unreadable:You may not change this section.`,
  no_version_in_range: $localize`:@@field.reason.no-version-in-range:The range holds no version. Set the upper bound above the lower one.`,
  country: $localize`:@@field.reason.country:Enter a country as two capital letters, such as DE.`,
  uri: $localize`:@@field.reason.uri:Enter a full URI with a host and without a user name.`,
  email: $localize`:@@field.reason.email:Enter an e-mail address.`,
  https_origin: $localize`:@@field.reason.https-origin:Enter only https:// and a host, with a port if needed.`,
  quader_host: $localize`:@@field.reason.quader-host:Use an address outside Quader's own hosts: a client's credentials would be sent there.`,
  trusted_root: $localize`:@@field.reason.trusted-root:Paste a Sigstore trusted_root.json that names its certificate authorities.`,
  expired: $localize`:@@field.reason.expired:This has expired. Use one that is still valid.`,
  no_worker: $localize`:@@field.reason.no-worker:No worker runs this queue, so there is nothing to set.`,
  unknown_member: $localize`:@@field.reason.unknown-member:This setting does not belong here. Remove it.`,
  sha256: $localize`:@@field.reason.sha256:Enter a SHA-256 checksum: 64\u00a0hexadecimal characters.`,
  reserved: $localize`:@@field.reason.reserved:This name is reserved. Choose another one.`,
  taken: $localize`:@@field.reason.taken:This is taken already. Choose another one.`,
  version: $localize`:@@field.reason.version:Enter a version, not a tag such as latest or a range.`,
  package_name: $localize`:@@field.reason.package-name:Enter a package name as the format writes it.`,
  encrypted_key: $localize`:@@field.reason.encrypted-key:Give the key without its password: an encrypted key cannot be read.`,
  secret_material: $localize`:@@field.reason.secret-material:Remove the private key and paste the public part only.`,
  at_least_one: $localize`:@@field.reason.at-least-one:Fill in at least one of these fields.`,
  value_needed: $localize`:@@field.reason.value-needed:Enter the secret itself: it is not kept when it would be used for more than before, such as another address or a new host, and a reference does not serve here.`,
  no_stored_value: $localize`:@@field.reason.no-stored-value:Enter the value: nothing is stored yet that could be kept.`,
  bastion_not_allowed: $localize`:@@field.reason.bastion-not-allowed:The Bastion does not allow this project; an administrator allows it on the Bastion's card.`,
  managed: $localize`:@@field.reason.managed:Quader manages this setting here. Keep the value shown.`,
  restricted_level: $localize`:@@field.reason.restricted-level:Only an administrator chooses this level. Choose a lower one.`,
  restricted_default: $localize`:@@field.reason.restricted-default:The default level cannot be restricted. Choose another default, or lift the restriction.`,
  not_a_member: $localize`:@@field.reason.not-a-member:Choose a user or a group: only they are members of a project.`,
  auto_join: $localize`:@@field.reason.auto-join:Every user is in this auto-join group, so it would reach everyone. Choose another group or a user.`,
  project_account: $localize`:@@field.reason.project-account:Choose another account: the service account of a project joins no group.`,
  no_anonymous: $localize`:@@field.reason.no-anonymous:Allow anonymous access on the default endpoint first, or switch this off.`,
  virtual: $localize`:@@field.reason.virtual:Choose a local or remote repository: a virtual one has no content of its own.`,
  admin_only: $localize`:@@field.reason.admin-only:Only an administrator of Quader changes this. Keep the value shown.`,
  system_only: $localize`:@@field.reason.system-only:Quader provides the one repository of this format. Choose another format.`,
  unsupported_class: $localize`:@@field.reason.unsupported-class:This format has no repositories of this kind. Choose another kind.`,
  deploy_target: $localize`:@@field.reason.deploy-target:Choose a local repository among the members as the deployment target.`,
  nesting: $localize`:@@field.reason.nesting:Remove this member: virtual repositories would contain themselves or nest too deep.`,
  certificate_host: $localize`:@@field.reason.certificate-host:This client certificate is not presented to this upstream. Choose another certificate or upstream.`,
  network: $localize`:@@field.reason.network:Enter an IP address or a network such as 10.0.0.0/24.`,
  every_address: $localize`:@@field.reason.every-address:A network of every address, such as 0.0.0.0/0, is not allowed. List the addresses that are meant.`,
  host_bits: $localize`:@@field.reason.host-bits:Bits are set beyond the network's prefix. Enter the network itself, as the details name it.`,
  mirror_bound: $localize`:@@field.reason.mirror-bound:Limit the mirror: name the packages it copies, or set the most it may store.`,
  in_use: $localize`:@@field.reason.in-use:This is in use. Keep it while the repository named in the details needs it.`,
  secret: $localize`:@@field.reason.secret:Enter the secret as a value or as a reference to a file, not both.`,
  other_format: $localize`:@@field.reason.other-format:Choose a repository of the right format and kind.`,
  above_project: $localize`:@@field.reason.above-project:A repository cannot be more open than its project. Choose a lower level.`,
  above_artifacts: $localize`:@@field.reason.above-artifacts:The wiki cannot be more open than the artifacts. Choose a lower level.`,
  outside_project: $localize`:@@field.reason.outside-project:This belongs to another project. Choose one that belongs here.`,
  outside_repository: $localize`:@@field.reason.outside-repository:This account belongs to another repository. Choose an account of this repository.`,
  role_not_allowed: $localize`:@@field.reason.role-not-allowed:This account cannot take this role. Choose a user, a group or another account.`,
  action_not_allowed: $localize`:@@field.reason.action-not-allowed:Remove this action: it is not allowed here.`,
  version_range: $localize`:@@field.reason.version-range:Correct the version range: it does not follow the format's syntax.`,
  rule_key: $localize`:@@field.reason.rule-key:Use 3 to 64\u00a0letters, digits, underscores and hyphens.`,
  too_frequent: $localize`:@@field.reason.too-frequent:Space the runs further apart.`,
  order: $localize`:@@field.reason.order:Choose a later time or a higher bound than the one before it.`,
  future: $localize`:@@field.reason.future:Choose a time in the future.`,
  too_far: $localize`:@@field.reason.too-far:Choose a time closer ahead.`,
  bastion_name: $localize`:@@field.reason.bastion-name:Start with a lower-case letter and use up to 20\u00a0lower-case letters, digits and hyphens.`,
  must_include: $localize`:@@field.reason.must-include:Add the entry the list needs: the details name it.`,
  type: $localize`:@@field.reason.type:Enter a value of the expected kind.`,
  exactly_one: $localize`:@@field.reason.exactly-one:Fill in exactly one of these fields.`,
  animated_image: $localize`:@@field.reason.animated-image:Choose a still image: an animated one is not taken.`,
  image_dimensions: $localize`:@@field.reason.image-dimensions:Choose an image of a size that fits the bounds.`,
  image_complex: $localize`:@@field.reason.image-complex:Choose a simpler image: this one takes too long to read.`,
  image_damaged: $localize`:@@field.reason.image-damaged:Choose another image: this one is damaged.`,
  too_broad: $localize`:@@field.reason.too-broad:Narrow this down: it matches more than one request reads.`,
  itself: $localize`:@@field.reason.itself:Choose another one: this is the one you are changing.`,
  refused: $localize`:@@field.reason.refused:This entry was refused.`,
  signing_malformed: $localize`:@@signing.check.malformed:This is not PEM, or a certificate in it does not parse.`,
  signing_chain_bounds: $localize`:@@signing.check.chain_bounds:The chain is too large: it holds at most 8\u00a0certificates of 16\u00a0KiB each.`,
  signing_key_type: $localize`:@@signing.check.key_type:The key is of another type: a signing key is ECDSA P-256 or P-384. Your CA's own key may be RSA.`,
  signing_key_mismatch: $localize`:@@signing.check.key_mismatch:The certificate is not for this key.`,
  signing_leaf_is_ca: $localize`:@@signing.check.leaf_is_ca:The first certificate is a CA certificate. Put Quader's own certificate first, then its intermediates.`,
  signing_key_usage: $localize`:@@signing.check.key_usage:The certificate's key usage lacks digitalSignature.`,
  signing_code_signing: $localize`:@@signing.check.code_signing:The certificate is not for code signing: ask the CA for the extended key usage codeSigning.`,
  signing_alternative_name: $localize`:@@signing.check.alternative_name:The certificate names no URI or e-mail address among its alternative names.`,
  signing_validity: $localize`:@@signing.check.validity:The certificate is not valid now.`,
  signing_remaining_validity: $localize`:@@signing.check.remaining_validity:The certificate ends in less than 24\u00a0hours.`,
  signing_chain_root: $localize`:@@signing.check.chain_root:The chain does not end in a self-signed root. Add the root certificate last, or in the field for the root.`,
  signing_chain_build: $localize`:@@signing.check.chain_build:The chain does not lead from the certificate to its root for code signing.`,
});

/** The words of a reason; null for a reason the screen does not know (one added after it was built). */
export function reasonWords(reason: string | undefined): string | null {
  if (!reason) return null;
  const words = reasonWordsTable();
  return Object.hasOwn(words, reason) ? words[reason as FieldReason] : null;
}

/** Every reason the screen has words for, in the API's order. */
export function knownReasons(): readonly FieldReason[] {
  return Object.keys(reasonWordsTable()) as FieldReason[];
}

/** The most values a sentence of `not_one_of` lists; a longer list is the select's own, which offers them. */
const MOST_LISTED = 6;

/**
 * The sentence of a field problem of a code the server words by its members (R-API-009, Q-UI-2557): `required`, `not_one_of`,
 * `out_of_range`, `duplicate` and `invalid_value`. Null for another code, and for an `invalid_value` whose reason the screen does not
 * know: `fieldMessage` says those.
 */
export function fieldWords(problem: FieldProblem): string | null {
  switch (problem.code) {
    case 'required':
      return $localize`:@@field.required:Fill in this field.`;
    case 'duplicate':
      return $localize`:@@field.duplicate:This value is there already. Remove the second one.`;
    case 'not_one_of':
      return notOneOfWords(problem.allowed ?? []);
    case 'out_of_range':
      // A range without a bound names nothing to enter: the generic sentence of fieldMessage says it.
      return problem.min === undefined && problem.max === undefined ? null : rangeWords(problem.min, problem.max, problem.unit);
    case 'invalid_value':
      return problem.reason === 'expired' && problem.names?.length ? expiredKeysProblem(problem.pointer, problem.names) : reasonWords(problem.reason);
    default:
      return null;
  }
}

/** The refusal of a key file at pointer: a repository's own setting names the way for an archive too, which a well-known registry's address lacks (Q-RPM-14500). */
function expiredKeysProblem(pointer: string, names: readonly string[]): string {
  const words = expiredKeysWords(names);
  return /^\/(deb|rpm)\//.test(pointer) ? `${words} ${acceptExpiredHint()}` : words;
}

/** The way to verify the upstream of an archive with keys that have expired since. */
export function acceptExpiredHint(): string {
  return $localize`:@@field.reason.accept-expired:For an archive that no longer changes, switch on “Accept signatures of expired keys” in the advanced settings.`;
}

/** The way to take the releases of a Debian archive whose Valid-Until has passed (Q-DEB-23060). */
export function acceptExpiredReleasesHint(): string {
  return $localize`:@@field.reason.accept-expired-releases:For an archive that no longer changes, switch on “Accept releases past their Valid-Until” in the advanced settings. The signature is still checked.`;
}

/**
 * The refusal of an upstream's key file no key of which is valid (Q-RPM-1870): the expired keys by their user IDs, and what helps. A
 * connection test says the same of the keys it finds expired (Q-RPM-1873).
 */
export function expiredKeysWords(names: readonly string[]): string {
  const keys = names.join(', ');
  return names.length === 1
    ? $localize`:@@field.reason.expired-key:This key has expired: ${keys}:key:. Paste the distribution's current key: a distribution often publishes the same key again with a later expiry.`
    : $localize`:@@field.reason.expired-keys:These keys have expired: ${keys}:keys:. Paste the distribution's current key: a distribution often publishes the same key again with a later expiry.`;
}

function notOneOfWords(allowed: readonly string[]): string {
  if (allowed.length === 0 || allowed.length > MOST_LISTED) {
    return $localize`:@@field.not-one-of.offered:Choose one of the values offered.`;
  }
  const values = allowed.join(', ');
  return $localize`:@@field.not-one-of:Choose one of these values: ${values}:values:.`;
}

/**
 * The sentence of a figure outside its bounds: "Enter 1 to 64 characters.", "Enter at most 8.0 KiB.", "Enter a number from 1 to 1,000,000."
 * A bound the server left out is no bound of the sentence.
 */
function rangeWords(min: number | undefined, max: number | undefined, unit: string | undefined): string {
  if (unit === 'number' || unit === undefined || !Object.hasOwn(unitTable, unit)) {
    const lo = min === undefined ? '' : formatCount(min);
    const hi = max === undefined ? '' : formatCount(max);
    if (min !== undefined && max !== undefined) return $localize`:@@field.range.number:Enter a number from ${lo}:min: to ${hi}:max:.`;
    if (max !== undefined) return $localize`:@@field.range.number-most:Enter a number of at most ${hi}:max:.`;
    return $localize`:@@field.range.number-least:Enter a number of at least ${lo}:min:.`;
  }
  const u = unit as FieldUnit;
  if (min !== undefined && max !== undefined) {
    // The lower bound carries the unit only where it is a size: "1 to 64 characters", "1.0 MiB to 1.0 TiB".
    const lo = u === 'bytes' ? amount(min, u) : formatCount(min);
    const hi = amount(max, u);
    return $localize`:@@field.range.between:Enter ${lo}:min: to ${hi}:max:.`;
  }
  if (max !== undefined) {
    const hi = amount(max, u);
    return $localize`:@@field.range.most:Enter at most ${hi}:max:.`;
  }
  const lo = amount(min ?? 0, u);
  return $localize`:@@field.range.least:Enter at least ${lo}:min:.`;
}

type CountedUnit = Exclude<FieldUnit, 'number'>;

/** The figure with its unit, in the screen's language: "64 characters", "1 entry", "8.0 KiB", "100 %". */
function amount(n: number, unit: FieldUnit): string {
  if (unit === 'number') return formatCount(n);
  return unitTable[unit](n);
}

/** The words of each unit after its figure, the singular for one (#107b); a size is in binary units, a share in percent. */
const unitTable: Readonly<Record<CountedUnit, (n: number) => string>> = {
  characters: (n) => {
    const c = formatCount(n);
    return n === 1 ? $localize`:@@field.unit.character:${c}:count:\u00a0character` : $localize`:@@field.unit.characters:${c}:count:\u00a0characters`;
  },
  bytes: (n) => formatSize(n),
  entries: (n) => {
    const c = formatCount(n);
    return n === 1 ? $localize`:@@field.unit.entry:${c}:count:\u00a0entry` : $localize`:@@field.unit.entries:${c}:count:\u00a0entries`;
  },
  milliseconds: (n) => `${formatCount(n)}\u00a0ms`,
  seconds: (n) => {
    const c = formatCount(n);
    return n === 1 ? $localize`:@@field.unit.second:${c}:count:\u00a0second` : $localize`:@@field.unit.seconds:${c}:count:\u00a0seconds`;
  },
  hours: (n) => {
    const c = formatCount(n);
    return n === 1 ? $localize`:@@field.unit.hour:${c}:count:\u00a0hour` : $localize`:@@field.unit.hours:${c}:count:\u00a0hours`;
  },
  days: (n) => {
    const c = formatCount(n);
    return n === 1 ? $localize`:@@field.unit.day:${c}:count:\u00a0day` : $localize`:@@field.unit.days:${c}:count:\u00a0days`;
  },
  percent: (n) => `${formatCount(n)}\u00a0%`,
};

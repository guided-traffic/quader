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
  regexp: $localize`:@@field.reason.regexp:Correct the regular expression: it is not valid.`,
  public_key: $localize`:@@field.reason.public-key:Paste a public key in PEM form.`,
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
  weak_key: $localize`:@@field.reason.weak-key:Use a stronger key: an RSA key needs at least 2048\u00a0bits.`,
  own_project: $localize`:@@field.reason.own-project:Choose this project only: a project's choice administers its own project.`,
  fixed_value: $localize`:@@field.reason.fixed-value:This cannot be changed here. Keep the value shown.`,
  well_known: $localize`:@@field.reason.well-known:This address has a choice of its own already. Pick it from the list instead.`,
  credential_host: $localize`:@@field.reason.credential-host:The credentials would go to a host the remote does not trust. Use the address of a trusted host.`,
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
  signing_malformed: $localize`:@@signing.check.malformed:This is not PEM, or a certificate in it does not parse.`,
  signing_chain_bounds: $localize`:@@signing.check.chain_bounds:The chain is too large: it holds at most 8\u00a0certificates of 16\u00a0KiB each.`,
  signing_key_type: $localize`:@@signing.check.key_type:The key is of another type: a signing key is ECDSA P-256 or P-384, or RSA of 2048, 3072 or 4096\u00a0bits.`,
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
      return reasonWords(problem.reason);
    default:
      return null;
  }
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

import { ApiError } from '../../api/problem';
import type { Schema } from '../../api/types';
import { formatSize } from '../../features/packages/format-size';
// >>> M1 ui-b
import { describeAccessProblem } from './problem-messages-access';
// <<< M1 ui-b
// >>> M4 ci
import { describeCiProblem } from './problem-messages-ci';
// <<< M4 ci
// >>> M5b bastion
import { describeMissingForNow } from './missing-for-now';
import { describeBastionProblem } from './problem-messages-bastion';
// <<< M5b bastion
// >>> M4b vulnerabilities
import { describeVulnerabilityProblem } from './problem-messages-vulnerability';
// >>> W-26 limits
import { describeLimitsProblem } from './problem-messages-limits';
// <<< W-26 limits
// >>> malware
import { describeMalwareProblem } from './problem-messages-malware';
// <<< malware
// >>> signatures
import { describeSignatureProblem } from './problem-messages-signatures';
// <<< signatures
// >>> T-24 downloads
import { describeDownloadsProblem } from './problem-messages-downloads';
// <<< T-24 downloads
import { describeAnsibleProblem } from './problem-messages-ansible';
import { describeApkProblem } from './problem-messages-apk';
import { describeCondaProblem } from './problem-messages-conda';
import { describeDebProblem } from './problem-messages-deb';
import { describeVsxProblem } from './problem-messages-vsx';
// <<< M4b vulnerabilities

export interface ProblemText {
  /** The message to show. */
  readonly text: string;
  /**
   * False when the code has no translation: `text` is then the English `detail` of the server
   * and the screen shows the request ID with a copy button (R-UI-042).
   */
  readonly known: boolean;
}

/**
 * A read the page built from its address or its filters, which the server cannot read (`malformed_request`) or refuses a value of
 * (`validation_failed`): what a person can change is the value, which the server's message names (Q-UI-2585).
 */
const refusedRead = (): string =>
  $localize`:@@problem.malformed_request-read:The server does not take a value this page asked with, from its address or a filter; the server's message names it.`;

/**
 * Translates a problem `code` (R-UI-042, R-UI-045). API text stays English; the UI maps the codes
 * it knows to translated sentences and falls back to the server's `detail` for the rest.
 * Resource-specific codes are added by the owning screens' areas as they are built.
 */
export function describeProblem(error: ApiError): ProblemText {
  const known = (text: string): ProblemText => ({ text, known: true });
  switch (error.code) {
    case 'unauthenticated':
      return known($localize`:@@problem.unauthenticated:You are not signed in, or your session has ended.`);
    case 'reauthentication_required':
      return known($localize`:@@problem.reauthentication_required:This action needs a recent sign-in.`);
    case 'forbidden':
      return known($localize`:@@problem.forbidden:You do not have the permission for this.`);
    case 'csrf_failed':
      return known($localize`:@@problem.csrf_failed:The request was refused as a possible forgery. Reload the page and try again.`);
    case 'not_found':
      return known($localize`:@@problem.not_found:This does not exist, or you may not see it.`);
    case 'already_exists':
      return known($localize`:@@problem.already_exists:An object with this key or name already exists.`);
    case 'conflict':
      return known($localize`:@@problem.conflict:The request conflicts with the current state.`);
    case 'idempotency_in_progress':
      return known($localize`:@@problem.idempotency_in_progress:The same request is still being processed. Try again in a moment.`);
    case 'idempotency_key_reused':
      return known($localize`:@@problem.idempotency_key_reused:This form was already submitted with different content. Reopen it and try again.`);
    case 'token_already_issued':
      return known($localize`:@@problem.token_already_issued:A token was already issued for this request.`);
    case 'precondition_failed':
      return known($localize`:@@problem.precondition_failed:Changed by someone else since you opened it.`);
    case 'precondition_required':
      return known($localize`:@@problem.precondition_required:The request did not say which version it changes. Reload the page and try again.`);
    case 'authz_epoch_unknown':
      return known($localize`:@@problem.authz_epoch_unknown:Your last change may not have been saved.`);
    case 'payload_too_large':
      // An upload over a bound of Quader's: the server's own sentence names the bound, and the person can act on it only by knowing it.
      return !error.isRead && error.problem?.detail
        ? known($localize`:@@problem.payload_too_large-write:What you sent is larger than Quader takes. The server's message names the limit.`)
        : known($localize`:@@problem.payload_too_large:The request is too large.`);
    case 'quota_exceeded':
      return known(quotaExceeded(error));
    case 'validation_failed':
      return known(error.isRead ? refusedRead() : $localize`:@@problem.validation_failed:Some entries are not valid.`);
    case 'malformed_request':
      return known(error.isRead ? refusedRead() : $localize`:@@problem.malformed_request:The request could not be understood.`);
    case 'invalid_cursor':
      return known($localize`:@@problem.invalid_cursor:The list changed while you were paging. Start again from the first page.`);
    case 'rate_limited':
      return known(rateLimited(error.retryAfterSeconds));
    case 'cleanup_queue_full':
      // A 429 that is no rate limit: the places of the waiting runs are taken. Its Retry-After is a guess, so no seconds are said.
      return known($localize`:@@problem.cleanup_queue_full:As many cleanup runs are waiting as may wait. Try again once one has ended.`);
    case 'upstream_error':
      return known($localize`:@@problem.upstream_error:An upstream service did not answer correctly.`);
    case 'agent_model_failed':
      // The assistant's language model, not a server in front of Quader; what it was stands in the server's sentence (R-AGENT-013).
      return known($localize`:@@problem.agent_model_failed:The language model the assistant uses did not answer as it should. Ask again; if it fails again, tell an instance administrator.`);
    case 'unavailable':
    case 'authz_stale':
      return known($localize`:@@problem.unavailable:The service is temporarily unavailable.`);
    // The installation's own states: each says what happened, whose it was and what helps, never the sentence of a server that starts (Q-ARCH-48850).
    case 'database_timeout':
      return known($localize`:@@problem.database_timeout:This request did not finish in time: the database was slow, or another change was in its way. Try again in a moment. If it keeps happening, an administrator should look at the database's load.`);
    case 'handler_timeout':
      return known($localize`:@@problem.handler_timeout:The server took too long over this request and stopped it. A change it had begun may have been kept or not: look at the current state before you try again.`);
    case 'database_unavailable':
      return known($localize`:@@problem.database_unavailable:Quader cannot reach its database right now. Try again in a moment. If it stays, an administrator should check the database.`);
    case 'object_store_unavailable':
      return known($localize`:@@problem.object_store_unavailable:Quader cannot reach its file storage right now. Try again in a moment. If it stays, an administrator should check the object store.`);
    case 'server_busy':
      return known($localize`:@@problem.server_busy:The server is handling as many requests as it can right now. Try again in a moment.`);
    case 'shutting_down':
      return known($localize`:@@problem.shutting_down:This server is being restarted. Try again in a moment.`);
    case 'internal':
      return known($localize`:@@problem.internal:Something went wrong on the server.`);
    // >>> M1 ui-a
    case 'repository_not_found':
      return known($localize`:@@problem.repository_not_found:This repository does not exist, or you may not see it.`);
    case 'repository_limit_reached':
      return known($localize`:@@problem.repository_limit_reached:The project holds 1,000\u00a0repositories, the most a project can hold. Delete one first, or use another project.`);
    case 'repository_disabled':
      return known($localize`:@@problem.repository_disabled:This repository is disabled.`);
    case 'repository_enabled':
      return known($localize`:@@problem.repository_enabled:This repository serves again, so its cache is kept: a client would fetch the files anew.`);
    case 'repository_busy':
      // Quader's own order of a save and the writes in the repository, met by a save and by an upload, not the database's failure (Q-ARCH-41250).
      return known($localize`:@@problem.repository_busy:The repository is busy with another change or upload, which did not end in time. Nothing was stored. Try again in a moment.`);
    case 'change_in_progress':
      // The order of two changes; what was being changed stands in the server's sentence, under the technical details (Q-ARCH-48850).
      return known($localize`:@@problem.change_in_progress:Another change was still being saved and did not end in time. Nothing was stored. Try again in a moment.`);
    // Four more answers with the status 503 whose cause is not this server's start: each says what was waited for (R-UI-042).
    case 'not_ready':
      return known($localize`:@@problem.bastion_not_ready:This Bastion has just started and has nothing to show yet. It reads its state from the main installation. Try again in a moment.`);
    case 'upstream_rate_limited':
      return known($localize`:@@problem.upstream_rate_limited:The upstream asked Quader to wait before it sends more requests. Try again later.`);
    case 'fetch_queue_timeout':
      return known($localize`:@@problem.fetch_queue_timeout:Quader is fetching as much from upstreams as it may at the same time, so this request got no turn. Try again in a moment.`);
    case 'shadow_check_unavailable':
      return known($localize`:@@problem.shadow_check_unavailable:Whether a remote repository serves this package name could not be checked, so nothing was stored. Try again later. If it stays so, someone who may manage the repository uploads it or claims the name.`);
    case 'shadows_remote_package':
      return known($localize`:@@problem.shadows_remote_package:A remote repository serves a package of this name to the same clients. A version published here is served to them in front of the remote repository's; that needs someone who manages the repository.`);
    case 'repository_referenced':
      return known($localize`:@@problem.repository_referenced:Other repositories still include this one.`);
    case 'invalid_certificate':
      return known($localize`:@@problem.invalid_certificate:Paste the certificate, then its intermediate certificates, then its private key without a password, all in PEM form.`);
    case 'reserved_name':
      return known($localize`:@@problem.reserved_name:This name is reserved.`);
    case 'invalid_pattern':
      return known($localize`:@@problem.invalid_pattern:This pattern is not valid.`);
    case 'not_applicable':
      return known($localize`:@@problem.not_applicable:This does not apply to a repository of this class or format.`);
    case 'unsupported_class':
      return known($localize`:@@problem.unsupported_class:This format does not support the chosen class.`);
    case 'invalid_path':
      return known(refusedPath(error));
    case 'path_conflict':
      return known($localize`:@@problem.path_conflict:A file and a folder cannot share a path.`);
    case 'not_admitted':
      return known($localize`:@@problem.not_admitted:The include and exclude patterns of this repository do not admit this path.`);
    case 'content_unavailable':
      return known($localize`:@@problem.content_unavailable:The content is temporarily unavailable. Try again later.`);
    case 'blob_unreadable':
      // Quader's own storage holds no readable copy (storage.md Q-STOR-846): whose it is and what helps, since retrying does not (Q-UI-2510).
      return known($localize`:@@problem.blob_unreadable:Every stored copy of this file is damaged in Quader's storage. This is not your fault, and trying again does not help: give the request ID to an administrator, who restores the file or has it uploaded again.`);
    case 'endpoint_not_configured':
      return known($localize`:@@problem.endpoint_not_configured:This endpoint is no longer configured, so its rules cannot be created or replaced.`);
    case 'exposure_rule_limit_reached':
      return known($localize`:@@problem.exposure_rule_limit_reached:This endpoint has reached the maximum number of exposure rules.`);
    case 'invalid_audit_range':
      return known($localize`:@@problem.invalid_audit_range:The export needs a start and an end, at most 400\u00a0days apart.`);
    case 'key_ring_incompatible':
      return known($localize`:@@problem.key_ring_incompatible:The replicas do not hold the same key IDs, so the secrets cannot be re-encrypted yet.`);
    // <<< M1 ui-a
    //
    // >>> M2 ownership
    case 'package_owned_by_other_owner':
      return known($localize`:@@problem.package_owned_by_other_owner:This package name belongs to other owners. Ask one of them, or someone who manages the repository, to add you.`);
    case 'name_reserved':
      return known($localize`:@@problem.name_reserved:This name lies under a reservation of the repository. Ask one of its owners, or someone who manages the repository, to publish it or to add you.`);
    case 'last_owner':
      return known($localize`:@@problem.last_owner:This is the only owner of the package. Add the new owner first, or release the name.`);
    case 'populate_not_permitted':
      return known($localize`:@@problem.populate_not_permitted:This content is not in the cache, and you may not fetch it from the upstream.`);
    // <<< M2 ownership
    default:
      // >>> M1 ui-b
      return accessProblem(error) ?? ciProblem(error) ?? bastionProblem(error) ?? vulnerabilityProblem(error) ?? limitsProblem(error) ?? malwareProblem(error) ?? signatureProblem(error) ?? downloadsProblem(error) ?? ansibleProblem(error) ?? debProblem(error) ?? apkProblem(error) ?? condaProblem(error) ?? vsxProblem(error) ?? fallback(error);
      // <<< M1 ui-b
  }
}

// >>> M1 ui-b
function accessProblem(error: ApiError): ProblemText | null {
  const text = describeAccessProblem(error.code);
  return text === null ? null : { text, known: true };
}
// <<< M1 ui-b

// >>> M4 ci
function ciProblem(error: ApiError): ProblemText | null {
  const text = describeCiProblem(error.code);
  return text === null ? null : { text, known: true };
}
// <<< M4 ci

// >>> M5b bastion
function bastionProblem(error: ApiError): ProblemText | null {
  const text = describeBastionProblem(error.code) ?? describeMissingForNow(error.code);
  return text === null ? null : { text, known: true };
}
// <<< M5b bastion

// >>> M4b vulnerabilities
function vulnerabilityProblem(error: ApiError): ProblemText | null {
  const text = describeVulnerabilityProblem(error.code);
  return text === null ? null : { text, known: true };
}
// <<< M4b vulnerabilities

// >>> W-26 limits
function limitsProblem(error: ApiError): ProblemText | null {
  const text = describeLimitsProblem(error.code);
  return text === null ? null : { text, known: true };
}
// <<< W-26 limits

// >>> malware
function malwareProblem(error: ApiError): ProblemText | null {
  const text = describeMalwareProblem(error.code);
  return text === null ? null : { text, known: true };
}
// <<< malware

// >>> signatures
function signatureProblem(error: ApiError): ProblemText | null {
  const text = describeSignatureProblem(error.code);
  return text === null ? null : { text, known: true };
}
// <<< signatures

// >>> T-24 downloads
function downloadsProblem(error: ApiError): ProblemText | null {
  const text = describeDownloadsProblem(error.code);
  return text === null ? null : { text, known: true };
}
// <<< T-24 downloads

function ansibleProblem(error: ApiError): ProblemText | null {
  const text = describeAnsibleProblem(error.code);
  return text === null ? null : { text, known: true };
}

function debProblem(error: ApiError): ProblemText | null {
  const text = describeDebProblem(error);
  return text === null ? null : { text, known: true };
}

function apkProblem(error: ApiError): ProblemText | null {
  const text = describeApkProblem(error);
  return text === null ? null : { text, known: true };
}

function condaProblem(error: ApiError): ProblemText | null {
  const text = describeCondaProblem(error);
  return text === null ? null : { text, known: true };
}

function vsxProblem(error: ApiError): ProblemText | null {
  const text = describeVsxProblem(error.code);
  return text === null ? null : { text, known: true };
}

/**
 * The sentence of each rule a path can break, by the problem's member `rule` (R-ARCH-005, Q-ARCH-219560), typed over the API's closed
 * list, so that a rule without a sentence does not compile.
 */
const pathRules: Record<Schema<'PathRule'>, () => string> = {
  too_long: () => $localize`:@@problem.invalid_path-too-long:The path is too long: at most 2,048\u00a0bytes.`,
  segment_too_long: () => $localize`:@@problem.invalid_path-segment-too-long:One folder or file name of the path is longer than 255\u00a0bytes.`,
  empty_segment: () => $localize`:@@problem.invalid_path-empty-segment:The path has two slashes in a row, or one at its start or end.`,
  dot_segment: () => $localize`:@@problem.invalid_path-dot-segment:The path has a folder named . or ..`,
  forbidden_character: () => $localize`:@@problem.invalid_path-forbidden-character:The path has a backslash or a control character.`,
  bidirectional_control: () => $localize`:@@problem.invalid_path-bidirectional-control:The path has an invisible character that changes the direction of the text.`,
  encoding: () => $localize`:@@problem.invalid_path-encoding:The path is not valid UTF-8.`,
};

/** What is wrong with a refused path: the rule it breaks where the answer names it, else every rule; a format's own refusal names none. */
function refusedPath(error: ApiError): string {
  const rule = error.problem?.['rule'];
  if (typeof rule === 'string' && Object.hasOwn(pathRules, rule)) return pathRules[rule as Schema<'PathRule'>]();
  return $localize`:@@problem.invalid_path:The path is not valid: it is too long, it has an empty, dot or double-dot segment, a backslash, a control character or an invisible character that changes the direction of the text, it is not valid UTF-8, or the repository's format does not take it.`;
}

/**
 * The sentence of a storage quota that refused an upload (storage.md R-STOR-029), with what the answer names: the repository or the
 * project, its quota and what it holds (the members `quota`, `scope`, `limitBytes`, `usedBytes`), and who can change it. Without the
 * figures the sentence says only that a quota is reached; the members stand under **Technical details** either way (R-UI-216).
 */
function quotaExceeded(error: ApiError): string {
  const p = error.problem;
  const name = typeof p?.['quota'] === 'string' ? p['quota'] : '';
  const limitBytes = typeof p?.['limitBytes'] === 'number' ? p['limitBytes'] : null;
  const usedBytes = typeof p?.['usedBytes'] === 'number' ? p['usedBytes'] : null;
  if (!name || limitBytes === null || usedBytes === null) {
    return $localize`:@@problem.quota_exceeded:A storage quota is reached, so the upload was refused. Delete content, or ask whoever sets the quota to raise it.`;
  }
  const limit = formatSize(limitBytes);
  const used = formatSize(usedBytes);
  // Below the quota the upload itself would have crossed it.
  const crossing = usedBytes < limitBytes;
  if (p?.['scope'] === 'system') {
    return crossing
      ? $localize`:@@problem.quota_exceeded_system_crossing:The upload would take the installation's storage to the level at which uploads are refused: it holds ${used}:used:, and uploads are refused from ${limit}:limit:. Delete content, or ask an administrator to raise the level or the capacity.`
      : $localize`:@@problem.quota_exceeded_system:The installation's storage is full: it holds ${used}:used:, and uploads and new downloads into a cache are refused from ${limit}:limit:. Delete content, or ask an administrator to raise the level or the capacity.`;
  }
  if (p?.['scope'] === 'project') {
    return crossing
      ? $localize`:@@problem.quota_exceeded_project_crossing:The upload would take the project ${name}:name: above its storage quota: it holds ${used}:used: of ${limit}:limit:. Delete content, or ask an administrator to raise the quota.`
      : $localize`:@@problem.quota_exceeded_project:The storage quota of the project ${name}:name: is reached: it holds ${used}:used: of ${limit}:limit:, so the upload was refused. Delete content, or ask an administrator to raise the quota.`;
  }
  return crossing
    ? $localize`:@@problem.quota_exceeded_repository_crossing:The upload would take the repository ${name}:name: above its storage quota: it holds ${used}:used: of ${limit}:limit:. Delete content, or ask whoever configures the repository to raise the quota.`
    : $localize`:@@problem.quota_exceeded_repository:The storage quota of the repository ${name}:name: is reached: it holds ${used}:used: of ${limit}:limit:, so the upload was refused. Delete content, or ask whoever configures the repository to raise the quota.`;
}

/** The sentence of a rate limit, with its wait where the answer named one; one second is singular (Q-UI-1198). */
function rateLimited(seconds: number | null): string {
  if (seconds === null) return $localize`:@@problem.rate_limited:Too many requests. Wait a moment and try again.`;
  if (seconds === 1) return $localize`:@@problem.rate_limited_wait_one:Too many requests. Try again in 1\u00a0second.`;
  return $localize`:@@problem.rate_limited_wait:Too many requests. Try again in ${seconds}:seconds:\u00a0seconds.`;
}

/**
 * The sentence of a failure whose code the screen does not know, or that has no code (R-UI-216, Q-UI-1181): said from what failed,
 * in the reader's language, never the server's text and never a bare "HTTP 502". The server's own sentence is a fact of the notice.
 * `known` stays false, so that a field's problem still shows the server's sentence for a code it has none for (`fieldMessage`).
 */
function fallback(error: ApiError): ProblemText {
  const unknown = (text: string): ProblemText => ({ text, known: false });
  if (error.answer.fault !== null && !error.answer.unreadable) {
    return unknown($localize`:@@problem.fault:Something went wrong in this page. Try again; if it fails again, report it with the details below.`);
  }
  if (error.answer.unreadable) {
    return unknown($localize`:@@problem.unreadable:The server answered, but its answer could not be read.`);
  }
  const s = error.status;
  if (s === 0) {
    return { text: $localize`:@@problem.network:The server could not be reached. Check your connection and try again.`, known: true };
  }
  // A status that names its case says it, with a problem document of an unknown code or without one; the rest by its class.
  switch (s) {
    case 401:
      return unknown($localize`:@@problem.unauthenticated:You are not signed in, or your session has ended.`);
    case 403:
      return unknown($localize`:@@problem.forbidden:You do not have the permission for this.`);
    case 404:
      return unknown($localize`:@@problem.not_found:This does not exist, or you may not see it.`);
    case 408:
      return unknown($localize`:@@problem.request_timeout:The server waited too long for the request.`);
    case 413:
      return unknown($localize`:@@problem.payload_too_large:The request is too large.`);
    case 429:
      return unknown(rateLimited(error.retryAfterSeconds));
  }
  if (s === 502 || s === 504) {
    return unknown($localize`:@@problem.gateway:The server did not answer through the gateway in front of it. It may be restarting or overloaded.`);
  }
  if (s === 503) {
    return unknown($localize`:@@problem.not_ready:The server is not ready to answer. It may be starting or in maintenance.`);
  }
  if (s >= 500) return unknown($localize`:@@problem.server_failed:The server failed to answer this request.`);
  if (s >= 400) return unknown($localize`:@@problem.refused:The server refused this request.`);
  return unknown($localize`:@@problem.unexpected:The server gave an answer this page did not expect.`);
}

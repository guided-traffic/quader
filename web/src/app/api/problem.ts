import { signal } from '@angular/core';
import type { Schema } from './types';

/**
 * One field-level problem; `pointer` is an RFC 6901 pointer into the request body (R-API-009). The codes `required`, `not_one_of`,
 * `out_of_range`, `duplicate` and `invalid_value` carry what the screen words them from (Q-ARCH-1499, `fieldWords`); `detail` is the
 * server's English sentence, for the technical details only.
 */
export interface FieldProblem {
  readonly pointer: string;
  /** One of the API's five `FieldCode`s; no other code reaches a field (Q-ARCH-1499), so a screen cannot test for one. */
  readonly code: Schema<'FieldCode'>;
  readonly detail?: string;
  /** On a refused path pattern of a repository whose packages have no path (Q-AUTHZ-343): that repository. */
  readonly repository?: string;
  /** On `not_one_of`: the values the member takes. */
  readonly allowed?: readonly string[];
  /** On `out_of_range`: the bounds, either may be absent, counted in `unit`. */
  readonly min?: number;
  readonly max?: number;
  readonly unit?: Schema<'FieldUnit'>;
  /** On `invalid_value`: the rule the value breaks, a key of the API's `FieldReason`. */
  readonly reason?: Schema<'FieldReason'>;
  /** On `invalid_value` with the reason `refused`: the problem code the member was refused with as a whole, worded as that problem. */
  readonly problem?: string;
  /** On `invalid_value` with the reason `expired`, for a key file whose every key has expired: the keys' user IDs (Q-RPM-1870). */
  readonly names?: readonly string[];
}

/**
 * The rule a field problem names, for the technical details (R-UI-216): the problem code of a member refused as a whole, the reason of
 * any other `invalid_value`, else the code; the same word the server's `FieldError.Rule` gives in its own logs.
 */
export function fieldRule(f: FieldProblem): string {
  if (f.code !== 'invalid_value') return f.code;
  if (f.reason === 'refused' && f.problem) return f.problem;
  return f.reason ?? f.code;
}

/**
 * The `application/problem+json` body of every management API error (RFC 9457, R-API-009).
 * Resource-specific extensions are reachable through the index signature.
 */
export interface Problem {
  readonly type?: string;
  readonly title?: string;
  readonly status?: number;
  readonly detail?: string;
  readonly instance?: string;
  readonly code: string;
  readonly requestId?: string;
  readonly errors?: readonly FieldProblem[];
  readonly currentEtag?: string;
  readonly [extension: string]: unknown;
}

/** True for an object that carries the mandatory `code` member of a Quader problem. */
export function isProblem(value: unknown): value is Problem {
  return (
    typeof value === 'object' &&
    value !== null &&
    typeof (value as { code?: unknown }).code === 'string'
  );
}

/** The call a failure belongs to: its method and its path with the query, a credential's value left out (R-UI-216). */
export interface FailedCall {
  readonly method: string;
  readonly path: string;
}

/**
 * What the browser knows of a failed answer beyond the problem document (R-UI-216, Q-UI-1180): each member is there only where the
 * answer carried it. Built by `apiErrorOf` (core/http/failure.ts) for every call through the interceptors and the upload's own
 * client.
 */
export interface FailedAnswer {
  /** The call; null for a failure of the page itself (`fault`) and for an error a screen made up. */
  readonly call: FailedCall | null;
  /** When the failure was seen. */
  readonly at: Date;
  /** The `Content-Type` of the answer. */
  readonly contentType: string | null;
  /**
   * The body of an answer that is no problem document, as text, at most `BODY_LIMIT` characters (a proxy's error page, a text a
   * gateway wrote). Never the body of a successful answer that could not be read: that may carry a secret (R-UI-043, Q-UI-1186).
   */
  readonly body: string | null;
  /** The body's whole length in characters where `body` was cut; null where it is whole. */
  readonly bodyLength: number | null;
  /** The headers of the answer that a script may read, in the order the browser lists them (Q-UI-1186). */
  readonly headers: readonly (readonly [string, string])[];
  /** A successful status whose body could not be read as the call expected. */
  readonly unreadable: boolean;
  /** A failure of the page's own code, not of an answer: its name and message ("TypeError: …"). */
  readonly fault: string | null;
  /** The failures of this call in a row, this one included: 1 for a first failure (`CallFailures` of core/http/failure.ts). */
  readonly inRow: number;
}

/** The longest body of a failed answer a notice keeps: enough for a proxy's error page, and a bound for a large one (R-UI-216). */
export const BODY_LIMIT = 4_000;

const NO_ANSWER: Omit<FailedAnswer, 'at'> = {
  call: null,
  contentType: null,
  body: null,
  bodyLength: null,
  headers: [],
  unreadable: false,
  fault: null,
  inRow: 1,
};

/**
 * Failure of an API call after the interceptors have run. `problem` is null when the answer was
 * not a problem document (a proxy error page, a network failure with `status` 0). `answer` holds what else is known of it: the
 * call, the time, the body and the headers of an answer that is no problem document (R-UI-216).
 */
export class ApiError extends Error {
  /**
   * The request was sent twice (R-UI-042). A 412 on a retried PUT or PATCH may mean that the
   * first attempt did commit: compare the stored resource with the draft before opening the
   * conflict dialog.
   */
  afterRetry = false;
  readonly answer: FailedAnswer;
  /**
   * The lists of text the refused request's body held, by pointer (`/includePatterns` → its entries), for the clearing of a refused
   * member of a list (Q-UI-2558); empty where the call sent none or the error was made up. Held in memory only, never shown or reported,
   * and no single value of the body (Q-UI-1186).
   */
  sentLists: ReadonlyMap<string, readonly string[]> = new Map();
  /** What the person did since this answer, in order: a value changed (`settle`), a row of a list removed (`removeRow`). */
  private readonly corrections = signal<readonly Correction[]>([]);

  constructor(
    readonly status: number,
    readonly problem: Problem | null,
    readonly requestId: string | null,
    /** `Retry-After` in whole seconds, when the answer carried one. */
    readonly retryAfterSeconds: number | null = null,
    answer: Partial<FailedAnswer> = {},
  ) {
    super(problem?.detail ?? problem?.title ?? statusLine(status));
    this.name = 'ApiError';
    this.answer = { ...NO_ANSWER, at: new Date(), ...answer };
  }

  /** A read: a GET or a HEAD, which may be sent again at any time (R-UI-216). */
  get isRead(): boolean {
    const m = this.answer.call?.method;
    return m === 'GET' || m === 'HEAD';
  }

  /** The stable error code, or null without a problem document. */
  get code(): string | null {
    return this.problem?.code ?? null;
  }

  /**
   * The answer says the caller is signed out (R-UI-004): a 401 of a session that ended (`session_expired`) or of a request without one,
   * as every read after that end meets: `unauthenticated` where the endpoint admits requests without a credential, `credentials_required`
   * where it admits none. During use it ends the session in the tab, and no notice shows it while it is ended; a 401 of another code
   * (`reauthentication_required`, a token's) is not about the session and is shown as every failure is.
   */
  get signedOut(): boolean {
    return this.status === 401 && ['session_expired', 'unauthenticated', 'credentials_required'].includes(this.code ?? '');
  }

  /** The `ETag` the server holds now, from a 412 (R-API-012). */
  get currentEtag(): string | null {
    return this.problem?.currentEtag ?? null;
  }

  /**
   * The field problems that still stand, by JSON pointer; the first problem of a pointer wins. A problem the person corrected the
   * field of since the answer (`settle`) is gone from it, so every error at a control and every line of the summary built from it
   * leaves at once (R-UI-044, Q-UI-2558). The problem of a row below a removed one stands at the row's new place (`removeRow`,
   * Q-UI-142890). It reads a signal: a computed or a template that reads it follows the corrections.
   */
  get fieldErrors(): ReadonlyMap<string, FieldProblem> {
    const corrections = this.corrections();
    const map = new Map<string, FieldProblem>();
    for (const [pointer, e] of this.refusedFields) {
      const now = corrections.reduce<string | null>((at, c) => at && corrected(at, c), pointer);
      if (now !== null) map.set(now, now === pointer ? e : { ...e, pointer: now });
    }
    return map;
  }

  /**
   * Every field problem of the answer, by JSON pointer, corrected or not: what decides that the answer was a refusal of fields (no
   * notice of its own) and stays so while the person corrects them.
   */
  get refusedFields(): ReadonlyMap<string, FieldProblem> {
    const map = new Map<string, FieldProblem>();
    for (const e of this.problem?.errors ?? []) {
      if (!map.has(e.pointer)) map.set(e.pointer, e);
    }
    return map;
  }

  /** The person changed the value at `pointer`: its problem and every problem below it leave (Q-UI-2558). */
  settle(pointer: string): void {
    if (!this.settled(pointer)) this.corrections.update((list) => [...list, { settled: pointer }]);
  }

  /**
   * The person removed the row `index` of the list at `list` (`/remote/extraHosts`), as the form shows it now: its problems leave, as
   * does one of the list as a whole (too many entries), and those of the rows below move up with their rows (Q-UI-142890).
   */
  removeRow(list: string, index: number): void {
    this.corrections.update((c) => [...c, { list, index }]);
  }

  /** Whether the problem at `pointer`, the place the form shows now, was corrected: it or a member above it was settled. */
  settled(pointer: string): boolean {
    let at = pointer;
    for (const c of [...this.corrections()].reverse()) {
      if ('settled' in c) {
        if (under(at, c.settled)) return true;
      } else {
        if (at === c.list) return true;
        const row = rowOf(at, c.list);
        if (row && row.index >= c.index) at = `${c.list}/${row.index + 1}${row.rest}`;
      }
    }
    return false;
  }
}

/** One act of the person on a refused form: the value at a pointer changed, or a row of a list removed. */
type Correction = { readonly settled: string } | { readonly list: string; readonly index: number };

/** Where the problem at `pointer` stands after the correction; null where it is gone. */
function corrected(pointer: string, c: Correction): string | null {
  if ('settled' in c) return under(pointer, c.settled) ? null : pointer;
  if (pointer === c.list) return null;
  const row = rowOf(pointer, c.list);
  if (!row || row.index < c.index) return pointer;
  return row.index === c.index ? null : `${c.list}/${row.index - 1}${row.rest}`;
}

/** The row of `list` that `pointer` names or lies below (`/remote/headers/2/name`: 2 and `/name`); null for any other pointer. */
function rowOf(pointer: string, list: string): { readonly index: number; readonly rest: string } | null {
  const m = pointer.startsWith(`${list}/`) ? /^(\d+)(\/.*)?$/.exec(pointer.slice(list.length + 1)) : null;
  return m ? { index: Number(m[1]), rest: m[2] ?? '' } : null;
}

/** Whether `pointer` is `parent` or a member below it (`/includePatterns/3` is below `/includePatterns`). */
function under(pointer: string, parent: string): boolean {
  return pointer === parent || pointer.startsWith(`${parent}/`);
}

export function isApiError(value: unknown): value is ApiError {
  return value instanceof ApiError;
}

/** "HTTP 502 Bad Gateway": the status as a line of a log, for `Error.message`. */
function statusLine(status: number): string {
  const reason = reasonPhrase(status);
  return reason ? `HTTP ${status} ${reason}` : `HTTP ${status}`;
}

/**
 * The reason phrase of a status (RFC 9110 section 15, and the statuses a gateway answers): "Bad Gateway" for 502. HTTP/2 carries
 * none, so the browser's `statusText` is empty there, and the notice names the status with this (R-UI-216). Empty for a status it
 * does not know.
 */
export function reasonPhrase(status: number): string {
  return REASONS[status] ?? '';
}

const REASONS: Readonly<Record<number, string>> = {
  200: 'OK',
  201: 'Created',
  202: 'Accepted',
  204: 'No Content',
  301: 'Moved Permanently',
  302: 'Found',
  303: 'See Other',
  304: 'Not Modified',
  307: 'Temporary Redirect',
  308: 'Permanent Redirect',
  400: 'Bad Request',
  401: 'Unauthorized',
  403: 'Forbidden',
  404: 'Not Found',
  405: 'Method Not Allowed',
  406: 'Not Acceptable',
  408: 'Request Timeout',
  409: 'Conflict',
  410: 'Gone',
  411: 'Length Required',
  412: 'Precondition Failed',
  413: 'Content Too Large',
  414: 'URI Too Long',
  415: 'Unsupported Media Type',
  416: 'Range Not Satisfiable',
  421: 'Misdirected Request',
  422: 'Unprocessable Content',
  425: 'Too Early',
  428: 'Precondition Required',
  429: 'Too Many Requests',
  431: 'Request Header Fields Too Large',
  451: 'Unavailable For Legal Reasons',
  500: 'Internal Server Error',
  501: 'Not Implemented',
  502: 'Bad Gateway',
  503: 'Service Unavailable',
  504: 'Gateway Timeout',
  505: 'HTTP Version Not Supported',
  507: 'Insufficient Storage',
};

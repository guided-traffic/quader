import type { APIResponse, Route } from '@playwright/test';
import type { components } from '../../src/app/api/generated/schema';

/**
 * The answers a walk gives in the browser, checked against the API's types (Q-ARCH-1108). A walk that shows a state the seed cannot
 * produce answers a call of the API with a body of its own; that body is written against the schema the API names for the answer
 * (`api/openapi.yaml`, generated into `src/app/api/generated/schema.d.ts`), so a member the API made required, a renamed one or a value
 * of the wrong type fails `npm run lint` (its `tsc -p e2e/tsconfig.json`) naming the member, where it used to fail one leg of the
 * layout checks with a TypeError of the page (`failure-ci-claim-tester`, CI run 48408451589, 2026-12-09).
 *
 * Every JSON answer of a render goes through `answer`, `amend` or `problem`, or `answerAs` and `amendAs` for a read the API's document
 * does not describe; `npm run lint` fails a `route.fulfill` with a body anywhere else under `e2e/renders/`
 * (scripts/render-answers-rule.mjs). The schema is named, never inferred: `answer(route, body)` without it does not compile, because
 * a body inferred from itself checks nothing.
 */

/** The schemas of the API by name. */
export type Schemas = components['schemas'];

/** One schema of the API by name: the type of a body a walk builds before it answers with it. */
export type Schema<K extends keyof Schemas> = Schemas[K];

/**
 * A problem document (R-API-008): the schema's members, and the extension members RFC 9457 allows, which the server writes for some
 * codes without the schema naming them (`mappings` of `mappings_outside_delegation`, `limit`, `retryAfterSeconds`) and the screens
 * read by name.
 */
export type Problem = Schema<'Problem'> & { readonly [extension: string]: unknown };

/** How an answer is sent beside its body. */
export interface AnswerInit {
  /** 200 unless named, or the status of `response`. */
  readonly status?: number;
  /** Headers beside the content type (an `ETag`, `Retry-After`, `X-Request-Id`). */
  readonly headers?: Readonly<Record<string, string>>;
  /** The server's own answer this one stands in for: its status and headers stay, unless named here. */
  readonly response?: APIResponse;
}

/**
 * Answers the call with `body`, a value of the API's schema `K`: `answer<'CiEvaluateResult'>(route, { … })`. A status of 400 or more
 * is sent as `application/problem+json`.
 */
export function answer<K extends keyof Schemas = never>(route: Route, body: NoInfer<Schemas[K]>, init: AnswerInit = {}): Promise<void> {
  return send(route, body, init);
}

/**
 * Answers a read that `api/openapi.yaml` does not describe (the Bastion's `/ui/data/v1/state`, `projects`, `repositories`) with
 * `body`, a value of the type the application reads it as (`src/bastion/data/answers.ts`): `answerAs<BastionState>(route, { … })`.
 */
export function answerAs<T = never>(route: Route, body: NoInfer<T>, init: AnswerInit = {}): Promise<void> {
  return send(route, body, init);
}

/**
 * The change of a server's answer of the type `T`: the members to set (`{ internal: false }`), or a function from the server's body
 * to the answer. A member the type does not have is refused in the first form only, since TypeScript checks no excess member in what
 * a function returns.
 */
export type ChangeOf<T> = Partial<T> | ((body: T) => T | Promise<T>);

/** The change of a server's answer of the schema `K`. */
export type Change<K extends keyof Schemas> = ChangeOf<Schemas[K]>;

/**
 * Answers the call with the server's own answer to it, changed by `change`: a walk that adds a row or sets a member keeps every
 * other member as the server wrote it (`amend<'Repository'>(route, { internal: false })`). A failed answer is passed on unchanged.
 */
export function amend<K extends keyof Schemas = never>(route: Route, change: Change<NoInfer<K>>, init: Omit<AnswerInit, 'response'> = {}): Promise<void> {
  return amendAs<Schemas[K]>(route, change, init);
}

/** `amend` for a read that `api/openapi.yaml` does not describe, typed as the application reads it (`answerAs`). */
export async function amendAs<T = never>(route: Route, change: ChangeOf<NoInfer<T>>, init: Omit<AnswerInit, 'response'> = {}): Promise<void> {
  const response = await route.fetch();
  if (!response.ok()) return route.fulfill({ response });
  const body: T = await response.json();
  return send(route, typeof change === 'function' ? await change(body) : Object.assign({}, body, change), { ...init, response });
}

/** The server's answer to the call, read as the schema `K`: for a walk that answers from it in a way of its own. */
export async function read<K extends keyof Schemas = never>(response: APIResponse): Promise<Schemas[K]> {
  return response.json();
}

/** Answers the call with a problem document (R-API-008) as the server writes one, sent with its `status`. */
export function problem(route: Route, body: Problem, init: Omit<AnswerInit, 'status'> = {}): Promise<void> {
  return send(route, body, { ...init, status: body.status });
}

function send(route: Route, body: unknown, { status, headers, response }: AnswerInit): Promise<void> {
  const json = JSON.stringify(body);
  if (response) return route.fulfill({ response, body: json, ...(status !== undefined && { status }), ...(headers && { headers: { ...response.headers(), ...headers } }) });
  const code = status ?? 200;
  return route.fulfill({ status: code, contentType: code >= 400 ? 'application/problem+json' : 'application/json', headers: { ...headers }, body: json });
}

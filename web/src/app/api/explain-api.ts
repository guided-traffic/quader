import { Injectable, forwardRef, inject } from '@angular/core';
import { ApiClient } from './client';
import { Schema } from './types';

/** The question of an explanation (R-AUTHZ-024): who (a principal, a token, or neither: the caller), where, which actions. */
export type ExplainRequest = Schema<'PermissionExplainRequest'>;
/** The decision and the evaluator's trace (Q-AUTHZ-400). */
export type PermissionExplanation = Schema<'PermissionExplanation'>;
export type ExplanationStep = Schema<'ExplanationStep'>;
export type ExplanationSource = Schema<'ExplanationSource'>;
export type ExplanationSubject = Schema<'ExplanationSubject'>;
export type ExplanationOwnership = Schema<'ExplanationOwnership'>;
/** An action an explanation asks about (R-AUTHZ-006). */
export type ExplainAction = ExplainRequest['actions'][number];

/** The actions in the order of R-AUTHZ-006, the order a question offers them. */
export const EXPLAIN_ACTIONS: readonly ExplainAction[] = ['read', 'annotate', 'deploy', 'overwrite', 'delete', 'manage'];

/**
 * `POST /api/v1/authz/explain` (R-AUTHZ-024, Q-AUTHZ-401): every signed-in caller about itself and its own tokens; another principal
 * with `policies:read` and `identities:read`, another's token with `tokens:read` as well. A refusal of the asked action is an answer
 * (`decision: deny`), not an error; an error is a refusal of the question itself.
 */
@Injectable({ providedIn: 'root', useClass: forwardRef(() => HttpExplainApi) })
export abstract class ExplainApi {
  abstract explain(question: ExplainRequest): Promise<PermissionExplanation>;
}

@Injectable()
export class HttpExplainApi extends ExplainApi {
  private readonly client = inject(ApiClient);

  override async explain(question: ExplainRequest): Promise<PermissionExplanation> {
    return (await this.client.post<PermissionExplanation>('/api/v1/authz/explain', question)).body;
  }
}

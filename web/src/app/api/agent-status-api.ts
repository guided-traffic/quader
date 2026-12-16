import { Injectable, forwardRef, inject } from '@angular/core';
import { ApiClient } from './client';

/**
 * Whether the assistant is on (`GET /api/v1/agent`, agent.md R-AGENT-001): part of the first page, for the top bar's button. The turns
 * are `AgentApi`'s, loaded with the panel.
 */
@Injectable({ providedIn: 'root', useClass: forwardRef(() => HttpAgentStatusApi) })
export abstract class AgentStatusApi {
  /** Whether an administrator set a model endpoint and a model. */
  abstract available(): Promise<boolean>;
}

@Injectable()
export class HttpAgentStatusApi extends AgentStatusApi {
  private readonly client = inject(ApiClient);

  async available(): Promise<boolean> {
    return (await this.client.get('/api/v1/agent')).body.available === true;
  }
}

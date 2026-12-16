import { Injectable, forwardRef, inject } from '@angular/core';
import { ApiClient } from './client';
import { Schema } from './types';

/** Whether the assistant is on, whether the caller may use it, and where its questions go (agent.md R-AGENT-001, R-AGENT-013). */
export type AgentStatusOf = Schema<'AgentStatus'>;

/**
 * Whether the assistant is on for the caller (`GET /api/v1/agent`, agent.md R-AGENT-001): part of the first page, for the top bar's
 * button, asked by a signed-in user and by a visitor alike. The turns are `AgentApi`'s, loaded with the panel.
 */
@Injectable({ providedIn: 'root', useClass: forwardRef(() => HttpAgentStatusApi) })
export abstract class AgentStatusApi {
  abstract status(): Promise<AgentStatusOf>;
}

@Injectable()
export class HttpAgentStatusApi extends AgentStatusApi {
  private readonly client = inject(ApiClient);

  async status(): Promise<AgentStatusOf> {
    return (await this.client.get('/api/v1/agent')).body;
  }
}
